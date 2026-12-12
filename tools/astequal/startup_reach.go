package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

// reach is how far a value is from memory others may hold: shared when it may reach such memory, from depth
// indirections on (a slice read from a package-level variable reaches it from 1: the slice header is a copy, its
// elements are not). A value whose type holds no reference, nil, and memory the walk made are not shared.
type reach struct {
	depth  int
	shared bool
}

// unshared and sharedFrom1 are the reach of fresh memory and of a value no walk can follow (a call's result, a
// package-level variable).
var unshared, sharedFrom1 = reach{}, reach{depth: 1, shared: true}

// nearer is r with each part n indirections nearer the value, never nearer than one (a copied value's own memory is
// the copy's).
func (r reach) nearer(n int) reach {
	if r.shared {
		r.depth = max(1, r.depth-n)
	}
	return r
}

// farther is r n indirections farther from the value.
func (r reach) farther(n int) reach {
	if r.shared {
		r.depth += n
	}
	return r
}

// or is the nearer of two reaches: what either part of a value may reach.
func (r reach) or(o reach) reach {
	switch {
	case !o.shared:
		return r
	case !r.shared:
		return o
	}
	return reach{depth: min(r.depth, o.depth), shared: true}
}

// fresh reports a value that reaches no memory others may hold (valueReach).
func (w *startupWalk) fresh(e ast.Expr) bool { return !w.valueReach(e).shared }

// valueReach is the reach of a value: none for a value whose type holds no reference (a copy) and for nil; a local's
// mark; a composite literal's parts' (partsReach); the address of a place (addressReach); a dereference, a field or
// an element nearer by its indirections (partReach); a call's (callReach). A package-level variable and any other
// expression reach shared memory from one indirection.
func (w *startupWalk) valueReach(e ast.Expr) reach {
	e = ast.Unparen(e)
	if t := w.info.TypeOf(e); t != nil && !holdsReferences(t) {
		return unshared
	}
	if r, ok := w.partReach(e); ok {
		return r
	}
	switch x := e.(type) {
	case *ast.Ident:
		return w.identReach(x)
	case *ast.CompositeLit:
		return w.partsReach(x)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return w.addressReach(x.X)
		}
	case *ast.CallExpr:
		return w.callReach(x)
	}
	return sharedFrom1
}

// identReach is the reach of a named value: none for nil, a local's mark, from one for another variable.
func (w *startupWalk) identReach(id *ast.Ident) reach {
	switch obj := w.info.Uses[id].(type) {
	case *types.Nil:
		return unshared
	case *types.Var:
		if isLocalVar(obj) {
			d, shared := w.sharedDepth(obj)
			return reach{depth: d, shared: shared}
		}
	}
	return sharedFrom1
}

// partReach is the reach of a part of a value: a dereference's one nearer, a field's nearer by the pointers its
// selection passes, a slice's or a map's element one nearer, an array's element and a type assertion's as the
// operand's, a slice of an array as the array's address; false for another expression.
func (w *startupWalk) partReach(e ast.Expr) (reach, bool) {
	switch x := e.(type) {
	case *ast.StarExpr:
		return w.valueReach(x.X).nearer(1), true
	case *ast.SelectorExpr:
		if sel := w.info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal {
			return w.valueReach(x.X).nearer(selectionDerefs(sel)), true
		}
	case *ast.IndexExpr:
		if w.isArray(x.X) {
			return w.valueReach(x.X), true
		}
		return w.valueReach(x.X).nearer(1), true
	case *ast.SliceExpr:
		if w.isArray(x.X) {
			return w.addressReach(x.X), true
		}
		return w.valueReach(x.X), true
	case *ast.TypeAssertExpr:
		return w.valueReach(x.X), true
	}
	return reach{}, false
}

// addressReach is the reach of a pointer to the place e: a composite literal's parts' one indirection farther; a place
// k indirections from a local shared from depth d reaches shared memory from d-k+1 (k counted at most); any other
// place from one.
func (w *startupWalk) addressReach(e ast.Expr) reach {
	if lit, ok := ast.Unparen(e).(*ast.CompositeLit); ok {
		return w.partsReach(lit).farther(1)
	}
	root := rootIdent(w.info, e)
	if root == nil {
		return sharedFrom1
	}
	obj := w.objectOf(root)
	if obj == nil || !isLocalVar(obj) {
		return sharedFrom1
	}
	d, shared := w.sharedDepth(obj)
	return reach{depth: d + 1, shared: shared}.nearer(w.indirections(e, true))
}

// partsReach is the reach of a composite literal: its elements' (a map's keys' too), farther by the indirections the
// literal adds (literalIndirections).
func (w *startupWalk) partsReach(lit *ast.CompositeLit) reach {
	extra, isMap := 0, false
	if t := w.info.TypeOf(lit); t != nil {
		extra = literalIndirections(t)
		_, isMap = derefLiteral(t).Underlying().(*types.Map)
	}
	r := unshared
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if isMap {
				r = r.or(w.valueReach(kv.Key))
			}
			elt = kv.Value
		}
		r = r.or(w.valueReach(elt))
	}
	return r.farther(extra)
}

// derefLiteral is a composite literal's type, its pointer's element for an elided &T{...}.
func derefLiteral(t types.Type) types.Type {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// literalIndirections are the indirections between a composite literal of type t and its parts: one for an elided
// pointer, one for a slice's or a map's own memory.
func literalIndirections(t types.Type) int {
	n := 0
	if derefLiteral(t) != t {
		n++
	}
	switch derefLiteral(t).Underlying().(type) {
	case *types.Slice, *types.Map:
		n++
	}
	return n
}

// callReach is the reach of a call's result: a conversion's operand's, none for a make or a new, an append's
// (appendReach), and any other call's from one.
func (w *startupWalk) callReach(call *ast.CallExpr) reach {
	fun := ast.Unparen(call.Fun)
	if tv, ok := w.info.Types[fun]; ok && tv.IsType() {
		if len(call.Args) != 1 {
			return sharedFrom1
		}
		return w.valueReach(call.Args[0])
	}
	b, isBuiltin := w.info.Uses[calleeIdent(fun)].(*types.Builtin)
	switch {
	case !isBuiltin:
		return sharedFrom1
	case b.Name() == "make" || b.Name() == "new":
		return unshared
	case b.Name() == "append" && len(call.Args) > 0:
		return w.appendReach(call)
	}
	return sharedFrom1
}

// appendReach is the reach of an append's result: its operand's and its elements' (one indirection farther, or, spread,
// the spread slice's when its elements hold a reference).
func (w *startupWalk) appendReach(call *ast.CallExpr) reach {
	r := w.valueReach(call.Args[0])
	for i := 1; i < len(call.Args); i++ {
		arg := call.Args[i]
		switch {
		case !isSpread(call, i):
			r = r.or(w.valueReach(arg).farther(1))
		case holdsReferences(sliceElem(w.info.TypeOf(arg))):
			r = r.or(w.valueReach(arg))
		}
	}
	return r
}

// holdsReferences reports a type whose values may hold memory others hold: a pointer, a slice, a map, a channel, an
// interface, or an array, a struct or a tuple holding one. A function value holds none a write can reach: calling it
// is judged as a call.
func holdsReferences(t types.Type) bool {
	if t == nil {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	case *types.Signature:
		return false
	case *types.Array:
		return holdsReferences(u.Elem())
	case *types.Struct:
		for f := range u.Fields() {
			if holdsReferences(f.Type()) {
				return true
			}
		}
		return false
	case *types.Tuple:
		return tupleHoldsReferences(u)
	}
	return true
}

// tupleHoldsReferences reports a tuple holding a value of a type that holds a reference.
func tupleHoldsReferences(t *types.Tuple) bool {
	for v := range t.Variables() {
		if holdsReferences(v.Type()) {
			return true
		}
	}
	return false
}

// sliceElem is the element type of a slice, or byte for a string; t itself for another type.
func sliceElem(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	switch u := t.Underlying().(type) {
	case *types.Slice:
		return u.Elem()
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			return types.Typ[types.Byte]
		}
	}
	return t
}

// indirections counts the pointer, slice and map steps a target takes from its root: a dereference, an index of a
// slice, a map or a pointer to an array, and each pointer a field selection passes. Slicing an array reaches the
// array's own memory, one step less than the slice's index counts: upper counts it as none (a write judged reaches at
// most as deep), else as minus one (a store judged shares at least as deep).
func (w *startupWalk) indirections(target ast.Expr, upper bool) int {
	n := 0
	for {
		step, operand, ok := w.indirection(ast.Unparen(target), upper)
		if !ok {
			return n
		}
		n += step
		target = operand
	}
}

// indirection is one step of indirections: what it adds and the operand it continues from; false at the root.
func (w *startupWalk) indirection(e ast.Expr, upper bool) (int, ast.Expr, bool) {
	switch x := e.(type) {
	case *ast.StarExpr:
		return 1, x.X, true
	case *ast.SelectorExpr:
		if sel := w.info.Selections[x]; sel != nil {
			return selectionDerefs(sel), x.X, true
		}
	case *ast.IndexExpr:
		if w.isArray(x.X) {
			return 0, x.X, true
		}
		return 1, x.X, true
	case *ast.SliceExpr:
		if w.isArray(x.X) && !upper {
			return -1, x.X, true
		}
		return 0, x.X, true
	}
	return 0, nil, false
}

// isArray reports an expression of array type.
func (w *startupWalk) isArray(e ast.Expr) bool {
	t := w.info.TypeOf(e)
	if t == nil {
		return false
	}
	_, isArray := t.Underlying().(*types.Array)
	return isArray
}

// selectionDerefs counts the pointers a field or method selection dereferences, implicitly through embedded fields
// included.
func selectionDerefs(sel *types.Selection) int {
	n := 0
	t := sel.Recv()
	for _, i := range sel.Index() {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			n++
			t = p.Elem()
		}
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			break
		}
		t = st.Field(i).Type()
	}
	return n
}

// usesUnsafe reports a node naming package unsafe or one of its members, or an expression of a type whose underlying
// type is unsafe.Pointer: a pointer that passes through uintptr or unsafe.Pointer loses the reach the walk tracks, so
// memory others hold may be written through it.
func (w *startupWalk) usesUnsafe(n ast.Node) bool {
	e, ok := n.(ast.Expr)
	if !ok {
		return false
	}
	if id, isIdent := e.(*ast.Ident); isIdent && isUnsafeObject(w.info.Uses[id]) {
		return true
	}
	t := w.info.TypeOf(e)
	if t == nil {
		return false
	}
	b, isBasic := t.Underlying().(*types.Basic)
	return isBasic && b.Kind() == types.UnsafePointer
}

// isUnsafeObject reports package unsafe's name or one of its members (unsafe.Pointer, unsafe.Add, unsafe.Slice).
func isUnsafeObject(obj types.Object) bool {
	if pkg, isPkg := obj.(*types.PkgName); isPkg {
		return pkg.Imported().Path() == "unsafe"
	}
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "unsafe"
}
