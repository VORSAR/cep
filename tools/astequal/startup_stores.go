package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

// store is one value a statement puts in a target: the target (its elements, for copy), and the value's reach.
type store struct {
	target ast.Expr
	elems  bool
	value  ast.Expr
	reach  reach
}

// stores are the values a node puts in targets: an assignment's or a var spec's, each target paired with its value
// or with the one value of a tuple; a range's key and value from its operand's elements (rangeStores); copy's
// destination's elements from its source's (copyStores).
func (w *startupWalk) stores(n ast.Node) []store {
	switch x := n.(type) {
	case *ast.AssignStmt:
		return w.pairStores(x.Lhs, x.Rhs)
	case *ast.ValueSpec:
		lhs := make([]ast.Expr, 0, len(x.Names))
		for _, id := range x.Names {
			lhs = append(lhs, id)
		}
		return w.pairStores(lhs, x.Values)
	case *ast.RangeStmt:
		return w.rangeStores(x)
	case *ast.CallExpr:
		return w.copyStores(x)
	}
	return nil
}

// pairStores pairs each target with its value, or every target with the one value of a tuple.
func (w *startupWalk) pairStores(lhs, rhs []ast.Expr) []store {
	var out []store
	for i, l := range lhs {
		switch {
		case len(rhs) == len(lhs):
			out = append(out, store{target: l, value: rhs[i], reach: w.valueReach(rhs[i])})
		case len(rhs) == 1:
			out = append(out, store{target: l, value: rhs[0], reach: w.valueReach(rhs[0])})
		}
	}
	return out
}

// rangeStores are a range's key and value, each set from an element of its operand (elementReach).
func (w *startupWalk) rangeStores(x *ast.RangeStmt) []store {
	var out []store
	r := w.elementReach(x.X)
	for _, l := range []ast.Expr{x.Key, x.Value} {
		if l != nil {
			out = append(out, store{target: l, value: x.X, reach: r})
		}
	}
	return out
}

// copyStores is copy's store of its source's elements in its destination's, when the elements hold a reference.
func (w *startupWalk) copyStores(call *ast.CallExpr) []store {
	b, ok := w.info.Uses[calleeIdent(ast.Unparen(call.Fun))].(*types.Builtin)
	if !ok || b.Name() != "copy" || len(call.Args) != 2 || !holdsReferences(sliceElem(w.info.TypeOf(call.Args[0]))) {
		return nil
	}
	return []store{{target: call.Args[0], elems: true, value: call.Args[1],
		reach: w.valueReach(call.Args[1]).nearer(1)}}
}

// elementReach is the reach of the elements a range over e yields: an array's are its own parts, a slice's, a map's
// and an array pointer's one indirection on; a function's and a channel's are values the walk does not see.
func (w *startupWalk) elementReach(e ast.Expr) reach {
	t := w.info.TypeOf(e)
	if t == nil {
		return sharedFrom1
	}
	switch t.Underlying().(type) {
	case *types.Signature, *types.Chan:
		return sharedFrom1
	case *types.Array:
		return w.valueReach(e)
	}
	return w.valueReach(e).nearer(1)
}

// markShared judges one store whose target holds a reference in a root local: a value that may reach shared memory
// shares the root from the target's indirections plus the value's depth; a value stored while the root is shared
// makes each local it names an alias of the root's memory (linkValue). It reports whether it marked a local or
// lowered a mark. A store in a package-level variable or through a call's result is an effect write judges.
func (w *startupWalk) markShared(s store) bool {
	obj := w.storeRoot(s)
	if obj == nil {
		return false
	}
	marked := false
	if s.reach.shared {
		marked = w.share(obj, w.storeIndirections(s, false)+s.reach.depth)
	}
	if d, rootShared := w.sharedDepth(obj); rootShared && w.linkValue(s, d) {
		marked = true
	}
	return marked
}

// storeRoot is the local a store's target starts from, when the target holds a reference; nil for another store.
func (w *startupWalk) storeRoot(s store) types.Object {
	t := w.info.TypeOf(s.target)
	if s.elems {
		t = sliceElem(t)
	}
	if t == nil || !holdsReferences(t) {
		return nil
	}
	root := rootIdent(w.info, s.target)
	if root == nil {
		return nil
	}
	if obj := w.objectOf(root); obj != nil && isLocalVar(obj) {
		return obj
	}
	return nil
}

// storeIndirections are the indirections from a store's root to what it sets, at most (upper) or at least.
func (w *startupWalk) storeIndirections(s store, upper bool) int {
	k := w.indirections(s.target, upper)
	if s.elems {
		k++
	}
	return k
}

// linkValue shares each local a store's value names from the root's depth d less the target's indirections and the
// value's shift (p := &st, then p.s = shared: st is shared from 1), from one when the shift is unbounded, and reports
// whether it marked one or lowered a mark.
func (w *startupWalk) linkValue(s store, d int) bool {
	depth := 1
	if shift, bounded := w.valueShift(s.value); bounded {
		depth = max(1, d-w.storeIndirections(s, true)-max(shift, 0))
	}
	marked := false
	ast.Inspect(s.value, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if v := w.info.Uses[id]; v != nil && isLocalVar(v) && w.share(v, depth) {
				marked = true
			}
		}
		return true
	})
	return marked
}

// share marks obj as shared from depth indirections, keeping a lower mark, and reports whether the mark changed.
func (w *startupWalk) share(obj types.Object, depth int) bool {
	if d, ok := w.shared[obj]; ok && d <= depth {
		return false
	}
	w.shared[obj] = depth
	return true
}

// sharedDepth is the number of indirections from which a local may reach memory others hold, and whether it may: its
// mark, or 1 for a local the walk does not see declared.
func (w *startupWalk) sharedDepth(obj types.Object) (int, bool) {
	if d, ok := w.shared[obj]; ok {
		return d, true
	}
	if isLocalVar(obj) && !w.local[obj] {
		return 1, true
	}
	return 0, false
}

// isShared reports a local that may reach memory others hold.
func (w *startupWalk) isShared(obj types.Object) bool {
	_, shared := w.sharedDepth(obj)
	return shared
}

// valueShift bounds from above the indirections between a value and the memory of a local it names (&st holds st's
// memory one indirection on), -1 when it names none, and reports whether it is bounded: a call other than a
// conversion or an append may return a local's memory at any depth, as may an expression of a kind not followed.
func (w *startupWalk) valueShift(e ast.Expr) (int, bool) {
	e = ast.Unparen(e)
	if operand, step, ok := w.shiftOperand(e); ok {
		shift, bounded := w.valueShift(operand)
		if shift >= 0 {
			shift += step
		}
		return shift, bounded
	}
	switch x := e.(type) {
	case *ast.Ident:
		if v := w.info.Uses[x]; v != nil && isLocalVar(v) {
			return 0, true
		}
		return -1, true
	case *ast.BasicLit:
		return -1, true
	case *ast.SelectorExpr: // a qualified identifier
		return -1, true
	case *ast.CompositeLit:
		return w.partsShift(x)
	case *ast.CallExpr:
		return w.callShift(x)
	}
	return 0, false
}

// shiftOperand is the operand a value's shift follows and the indirections it adds: an address adds one, as does a
// slice of an array; a dereference, a field, an element and a type assertion add none (at most).
func (w *startupWalk) shiftOperand(e ast.Expr) (ast.Expr, int, bool) {
	switch x := e.(type) {
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return x.X, 1, true
		}
		return x.X, 0, true
	case *ast.StarExpr:
		return x.X, 0, true
	case *ast.SelectorExpr:
		return x.X, 0, w.info.Selections[x] != nil
	case *ast.IndexExpr:
		return x.X, 0, true
	case *ast.TypeAssertExpr:
		return x.X, 0, true
	case *ast.SliceExpr:
		if w.isArray(x.X) {
			return x.X, 1, true
		}
		return x.X, 0, true
	}
	return nil, 0, false
}

// partsShift is valueShift of a composite literal: its parts' and keys' greatest, farther by what the literal adds.
func (w *startupWalk) partsShift(lit *ast.CompositeLit) (int, bool) {
	most := -1
	for _, elt := range lit.Elts {
		parts := []ast.Expr{elt}
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			parts = []ast.Expr{kv.Key, kv.Value}
		}
		for _, part := range parts {
			shift, bounded := w.valueShift(part)
			if !bounded {
				return 0, false
			}
			most = max(most, shift)
		}
	}
	if most < 0 {
		return -1, true
	}
	if t := w.info.TypeOf(lit); t != nil {
		most += literalIndirections(t)
	}
	return most, true
}

// callShift is valueShift of a call: a conversion's operand's, an append's operand's and elements' greatest (elements
// one farther), unbounded for another call.
func (w *startupWalk) callShift(call *ast.CallExpr) (int, bool) {
	fun := ast.Unparen(call.Fun)
	if tv, ok := w.info.Types[fun]; ok && tv.IsType() && len(call.Args) == 1 {
		return w.valueShift(call.Args[0])
	}
	if b, ok := w.info.Uses[calleeIdent(fun)].(*types.Builtin); !ok || b.Name() != "append" {
		return 0, false
	}
	most := -1
	for i, arg := range call.Args {
		shift, bounded := w.valueShift(arg)
		if !bounded {
			return 0, false
		}
		most = max(most, appendedShift(call, i, shift))
	}
	return most, true
}

// appendedShift is the shift of append's argument i in its result: an added element's one farther, the operand's and a
// spread slice's as they are.
func appendedShift(call *ast.CallExpr, i, shift int) int {
	if shift >= 0 && i > 0 && !isSpread(call, i) {
		return shift + 1
	}
	return shift
}

// isSpread reports the argument i of call spread with ...
func isSpread(call *ast.CallExpr, i int) bool {
	return call.Ellipsis.IsValid() && i == len(call.Args)-1
}
