package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// What a value of a type may refer to, and what a place starts from.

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

// isLocalVar reports a variable declared in a function: not package-level and not a field.
func isLocalVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && !v.IsField() && !isPackageVar(v)
}

// holdsReferences reports a type whose values may name memory others hold: a pointer, a slice, a map, a channel, an
// interface, a function when funcs is set, or an array, a struct or a tuple holding one.
func holdsReferences(t types.Type, funcs bool) bool {
	switch u := t.Underlying().(type) {
	case *types.Signature:
		return funcs
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	case *types.Array:
		return holdsReferences(u.Elem(), funcs)
	case *types.Struct:
		for f := range u.Fields() {
			if holdsReferences(f.Type(), funcs) {
				return true
			}
		}
		return false
	case *types.Tuple:
		for v := range u.Variables() {
			if holdsReferences(v.Type(), funcs) {
				return true
			}
		}
		return false
	}
	return true
}

// holdsMemory reports a type whose values may hold a variable's memory: not the handles every test passes on. An error
// may hold some, which only code that asserts its type reaches (mentioned).
func holdsMemory(t types.Type) bool { return held{}.in(t) }

// isHandle reports a type whose values tests hand on to every helper beside any variable, as no code changes what one
// holds: a time, the files built in, a type, and what package testing and the parser's library make, behind a pointer
// too. A pointer to a time, to the files or to an interface is what puts another value in their place.
func isHandle(t types.Type) bool {
	p, isBehind := types.Unalias(t).(*types.Pointer)
	if isBehind {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || isBehind && types.IsInterface(named) {
		return false
	}
	switch path := named.Obj().Pkg().Path(); path {
	case "testing":
		return true
	case "embed", "reflect", "time":
		return !isBehind && slices.Contains([]string{"FS", "Time", "Type"}, named.Obj().Name())
	default:
		return strings.HasPrefix(path, "github.com/alecthomas/participle/")
	}
}

// elementTypes are the types of what a value of t refers to: a pointer's, a slice's, an array's and a channel's
// element, a map's key and element.
func elementTypes(t types.Type) []types.Type {
	switch u := t.Underlying().(type) {
	case *types.Map:
		return []types.Type{u.Key(), u.Elem()}
	case interface{ Elem() types.Type }:
		return []types.Type{u.Elem()}
	}
	return nil
}

// isErrorType reports the type error.
func isErrorType(t types.Type) bool { return types.Identical(t, types.Universe.Lookup("error").Type()) }

// callee is the function or method a call names; nil for a call of a value or a conversion.
func callee(info *types.Info, x *ast.CallExpr) *types.Func {
	return calledFunc(info, &ast.CallExpr{Fun: calledExpr(ast.Unparen(x.Fun))})
}

// paramOf is fn's parameter that receives the argument i, or for -1 its receiver; nil for none.
func paramOf(fn *types.Func, i int) *types.Var {
	params := fn.Signature().Params()
	if i < 0 || params.Len() == 0 {
		return fn.Signature().Recv()
	}
	return params.At(min(i, params.Len()-1))
}

// inModule reports an object a module file declares.
func (r *runReader) inModule(obj types.Object) bool {
	return r.c.files[r.c.fset.Position(obj.Pos()).Filename] != nil
}

// mayImplement reports a method m that a call of the interface method fn may run: its type has every method of fn's
// interface, by name, as the copies of a package its test variants make share no type.
func mayImplement(m, fn *types.Func) bool {
	recv := m.Signature().Recv()
	if recv == nil || m.Name() != fn.Name() {
		return false
	}
	t := recv.Type()
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	has := methodNames(t)
	for want := range methodNames(fn.Signature().Recv().Type()) {
		if !has[want] {
			return false
		}
	}
	return true
}

// methodNames are the names of the methods of t, or of a pointer to it when it is no interface.
func methodNames(t types.Type) map[string]bool {
	if !types.IsInterface(t) {
		t = types.NewPointer(t)
	}
	names := map[string]bool{}
	for sel := range types.NewMethodSet(t).Methods() {
		names[sel.Obj().Name()] = true
	}
	return names
}

// isFixedVar reports a variable of an interface type whose value no code can change behind it: what errors.New makes,
// or fmt.Errorf of such errors and of values that hold no reference, or a copy of a value that holds none.
func (r *runReader) isFixedVar(v string) bool {
	fixed, judged := r.fixed[v]
	if t := r.varTypes[v]; !judged && t != nil {
		value, declared := r.values[v]
		fixed = types.IsInterface(t) && declared && r.isFixedValue(value)
		r.fixed[v] = fixed
	}
	return fixed
}

// isFixedValue is isFixedVar of an expression.
func (r *runReader) isFixedValue(v typedValue) bool {
	e := ast.Unparen(v.expr)
	if t := v.info.TypeOf(e); !holdsMemory(t) && !isHandle(t) {
		return true
	}
	if call, isCall := e.(*ast.CallExpr); isCall {
		fn := callee(v.info, call)
		return fn != nil && (fn.FullName() == "errors.New" || fn.FullName() == "fmt.Errorf") &&
			!slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return !r.isFixedValue(typedValue{v.info, arg}) })
	}
	id := rootIdent(v.info, e)
	return id != nil && id.End() == e.End() && isPackageVar(v.info.ObjectOf(id)) &&
		r.isFixedVar(varName(v.info.ObjectOf(id)))
}

// isOnce reports a package-level variable whose value sync.OnceFunc, OnceValue or OnceValues makes.
func (r *runReader) isOnce(obj types.Object) bool {
	if !isPackageVar(obj) {
		return false
	}
	value := r.values[varName(obj)]
	call, isCall := ast.Unparen(value.expr).(*ast.CallExpr)
	return isCall && isOnceCall(value.info, call)
}

// isOnceCall reports a call of sync.OnceFunc, OnceValue or OnceValues.
func isOnceCall(info *types.Info, call *ast.CallExpr) bool {
	fn := callee(info, call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "sync" && strings.HasPrefix(fn.Name(), "Once")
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
			if byPointer(info.Selections[x]) {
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
