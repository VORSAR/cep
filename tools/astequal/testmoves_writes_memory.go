package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// The memory rules of a test's run are the start-up judge's (startupfx): a local whose every assignment is memory the
// function made itself may be written behind, as no other code holds that memory; any other reference may name a
// package-level variable's.

// memoryStore is a value put in a target: an assignment's or a declaration's, a part of value for a range (part), or
// what a copy or a send puts in what the target refers to (into).
type memoryStore struct {
	target, value ast.Expr
	part, into    bool
}

// storesOf are the stores the node n makes: each target with its value, or every target with the one value of several
// results.
func storesOf(info *types.Info, n ast.Node) []memoryStore {
	switch x := n.(type) {
	case *ast.AssignStmt:
		return pairStores(x.Lhs, x.Rhs)
	case *ast.ValueSpec:
		var targets []ast.Expr
		for _, name := range x.Names {
			targets = append(targets, name)
		}
		return pairStores(targets, x.Values)
	case *ast.RangeStmt:
		var stores []memoryStore
		for _, t := range []ast.Expr{x.Key, x.Value} {
			if t != nil {
				stores = append(stores, memoryStore{target: t, value: x.X, part: true})
			}
		}
		return stores
	case *ast.SendStmt:
		return []memoryStore{{target: x.Chan, value: x.Value, into: true}}
	case *ast.CallExpr:
		if isBuiltinCall(info, x, "copy") {
			return []memoryStore{{target: x.Args[0], value: x.Args[1], into: true}}
		}
		return handedOn(info, x)
	}
	return nil
}

// pairStores pairs each target with its value, or every target with the one value of several results.
func pairStores(targets, values []ast.Expr) []memoryStore {
	var stores []memoryStore
	for i, t := range targets {
		if len(values) > 0 {
			stores = append(stores, memoryStore{target: t, value: values[min(i, len(values)-1)]})
		}
	}
	return stores
}

// assignedTargets are the targets a statement assigns: an = or op= assignment's left side, ++ and --, a range with =;
// none for := or another node.
func assignedTargets(n ast.Node) []ast.Expr {
	switch x := n.(type) {
	case *ast.AssignStmt:
		if x.Tok != token.DEFINE {
			return x.Lhs
		}
	case *ast.IncDecStmt:
		return []ast.Expr{x.X}
	case *ast.RangeStmt:
		if x.Tok == token.ASSIGN {
			return slices.DeleteFunc([]ast.Expr{x.Key, x.Value}, func(e ast.Expr) bool { return e == nil })
		}
	}
	return nil
}

// rootIdent is the variable a place, or a part of a value, starts from (x in x.f[i], *x, &x and pkg.x); nil when it
// starts from a call or another expression.
func rootIdent(info *types.Info, e ast.Expr) *ast.Ident {
	for {
		e = ast.Unparen(e)
		switch x := e.(type) {
		case *ast.Ident:
			return x
		case *ast.SelectorExpr:
			if info.Selections[x] == nil {
				return x.Sel
			}
		}
		if e = operandOf(e); e == nil {
			return nil
		}
	}
}

// operandOf is the value e is a part or the address of; nil for an expression of another kind.
func operandOf(e ast.Expr) ast.Expr {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		return x.X
	case *ast.IndexExpr:
		return x.X
	case *ast.SliceExpr:
		return x.X
	case *ast.StarExpr:
		return x.X
	case *ast.TypeAssertExpr:
		return x.X
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return x.X
		}
	}
	return nil
}

// reference is the pointer, slice, map or call result through which a place is reached; nil for a place in the memory
// of the variable it starts from.
func reference(info *types.Info, place ast.Expr) ast.Expr {
	for {
		switch x := ast.Unparen(place).(type) {
		case *ast.Ident:
			return nil
		case *ast.SelectorExpr:
			sel := info.Selections[x]
			if sel == nil {
				return nil
			}
			if isPointer(info.TypeOf(x.X)) || passesPointer(sel) {
				return x.X
			}
			place = x.X
		case *ast.IndexExpr:
			if _, isArray := info.TypeOf(x.X).Underlying().(*types.Array); !isArray {
				return x.X
			}
			place = x.X
		case *ast.StarExpr:
			return x.X
		default:
			return x
		}
	}
}

// isPointer reports a pointer type.
func isPointer(t types.Type) bool {
	_, ok := t.Underlying().(*types.Pointer)
	return ok
}

// passesPointer reports a selection of a field or method promoted through an embedded pointer.
func passesPointer(sel *types.Selection) bool {
	t := sel.Recv()
	for _, i := range sel.Index()[:len(sel.Index())-1] {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		if t = t.Underlying().(*types.Struct).Field(i).Type(); isPointer(t) {
			return true
		}
	}
	return false
}

// ownLocals are the locals of a function whose every assignment is memory the function made (isOwn) and whose address
// nothing takes, so no other code can have put another reference in them. given are the parameters.
func ownLocals(info *types.Info, body ast.Node, stores []memoryStore, given []types.Object) map[types.Object]bool {
	own := map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && isLocalVar(info.Defs[id]) {
			own[info.Defs[id]] = true
		}
		return true
	})
	for _, obj := range append(addressed(info, body), given...) {
		delete(own, obj)
	}
	for n := len(own) + 1; len(own) < n; {
		n = len(own)
		for _, s := range stores {
			if id, ok := ast.Unparen(s.target).(*ast.Ident); ok && !s.into && (s.part || !isOwn(info, s.value, own)) {
				delete(own, info.ObjectOf(id))
			}
		}
	}
	return own
}

// addressed are the locals whose address the body takes, with & or by calling a method of their pointer.
func addressed(info *types.Info, body ast.Node) []types.Object {
	var objs []types.Object
	ast.Inspect(body, func(n ast.Node) bool {
		var operand ast.Expr
		switch x := n.(type) {
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				operand = x.X
			}
		case *ast.SelectorExpr:
			if sel := info.Selections[x]; sel != nil && sel.Kind() == types.MethodVal && !isPointer(sel.Recv()) {
				operand = x.X
			}
		}
		if operand != nil {
			if id := rootIdent(info, operand); id != nil && reference(info, operand) == nil {
				objs = append(objs, info.ObjectOf(id))
			}
		}
		return true
	})
	return objs
}

// isOwn reports a value whose own memory the function made: nil, a composite literal or its address, make, new, a
// string's bytes, an append to or a slice of such a value, or a local of own.
func isOwn(info *types.Info, e ast.Expr, own map[types.Object]bool) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		_, isNil := info.Uses[x].(*types.Nil)
		return isNil || own[info.ObjectOf(x)]
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		_, isLit := ast.Unparen(x.X).(*ast.CompositeLit)
		return x.Op == token.AND && isLit
	case *ast.SliceExpr:
		return isOwn(info, x.X, own)
	case *ast.CallExpr:
		return isOwnResult(info, x, own)
	}
	return false
}

// isOwnResult is isOwn of a call: make, new, a conversion of, or an append to, such a value.
func isOwnResult(info *types.Info, x *ast.CallExpr, own map[types.Object]bool) bool {
	switch {
	case info.Types[ast.Unparen(x.Fun)].IsType():
		return !holdsReferences(info.TypeOf(x.Args[0])) || isOwn(info, x.Args[0], own)
	case appends(info, x):
		return isOwn(info, x.Args[0], own)
	}
	return isBuiltinCall(info, x, "make", "new")
}

// appends reports a call whose result is its first argument's memory, or new memory, with more elements: append, or one
// of fmt's and strconv's Append functions.
func appends(info *types.Info, x *ast.CallExpr) bool {
	fn := callee(info, x)
	return isBuiltinCall(info, x, "append") || fn != nil && fn.Pkg() != nil && strings.HasPrefix(fn.Name(), "Append") &&
		(fn.Pkg().Path() == "fmt" || fn.Pkg().Path() == "strconv")
}

// isBuiltinCall reports a call of one of the named built-in functions.
func isBuiltinCall(info *types.Info, x *ast.CallExpr, names ...string) bool {
	id, ok := ast.Unparen(x.Fun).(*ast.Ident)
	return ok && info.Types[id].IsBuiltin() && slices.Contains(names, id.Name)
}

// isLocalVar reports a variable declared in a function: not package-level and not a field.
func isLocalVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && !v.IsField() && !isPackageVar(v)
}

// holdsReferences reports a type whose values may name memory others hold: a pointer, a slice, a map, a channel, an
// interface, a function, or an array, a struct or a tuple holding one.
func holdsReferences(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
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
		for v := range u.Variables() {
			if holdsReferences(v.Type()) {
				return true
			}
		}
		return false
	}
	return true
}
