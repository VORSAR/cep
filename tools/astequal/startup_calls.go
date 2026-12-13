package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// call judges one call: a conversion is none; a built-in by builtin; a test-file function or method by its body; a
// function literal called directly, or through the test-file variable it initialises and no code rebinds
// (testFileLiteral), by its body; a function on pureFuncs is none; any other call, an interface method or a function
// value, is an effect naming it.
func (w *startupWalk) call(call *ast.CallExpr) {
	fun := ast.Unparen(call.Fun)
	if tv, ok := w.info.Types[fun]; ok && tv.IsType() {
		return
	}
	if lit, ok := fun.(*ast.FuncLit); ok {
		w.literal(lit)
		return
	}
	fun = uninstantiated(fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok && w.info.Selections[sel] != nil {
		w.selection(w.info.Selections[sel], call)
		return
	}
	w.named(calleeIdent(fun), call)
}

// uninstantiated is a called operand without its type arguments.
func uninstantiated(fun ast.Expr) ast.Expr {
	switch f := fun.(type) {
	case *ast.IndexExpr:
		return ast.Unparen(f.X)
	case *ast.IndexListExpr:
		return ast.Unparen(f.X)
	}
	return fun
}

// calleeIdent is the identifier a called operand names: the name, or a qualified name's selector; nil for another
// operand.
func calleeIdent(fun ast.Expr) *ast.Ident {
	switch f := fun.(type) {
	case *ast.Ident:
		return f
	case *ast.SelectorExpr:
		return f.Sel
	}
	return nil
}

// named judges a call of what id names: a built-in, a function, or a variable holding a function.
func (w *startupWalk) named(id *ast.Ident, call *ast.CallExpr) {
	var obj types.Object
	if id != nil {
		obj = w.info.Uses[id]
	}
	switch o := obj.(type) {
	case *types.Builtin:
		w.builtin(o.Name(), call)
	case *types.Func:
		w.function(o, call)
	case *types.Var:
		if lit := w.testFileLiteral(o); lit != nil {
			w.literal(lit)
			return
		}
		w.unfollowed("calls the function value " + varName(o))
	default:
		w.unfollowed("calls a function value")
	}
}

// selection judges a call through a selector: a method of a concrete type as a function, an interface method or a
// function-valued field as an effect.
func (w *startupWalk) selection(sel *types.Selection, call *ast.CallExpr) {
	fn, isFunc := sel.Obj().(*types.Func)
	switch {
	case !isFunc:
		w.unfollowed("calls the function value " + sel.Obj().Name())
	case sel.Kind() == types.MethodVal && types.IsInterface(sel.Recv()):
		w.unfollowed("calls " + fn.FullName() + " through an interface")
	default:
		w.function(fn, call)
	}
}

// function judges a call of fn: a test-file function, or for a sourced judge any function the side declares, by its
// body (the judge adds its start-up); one on pureFuncs as none (fmt's by its arguments, time's by the zone it uses);
// any other as an effect.
func (w *startupWalk) function(fn *types.Func, call *ast.CallExpr) {
	fn = fn.Origin()
	switch {
	case isTestFileObject(w.j.c, fn) || w.j.sourced && w.j.c.files[w.j.c.fset.Position(fn.Pos()).Filename] != nil:
		w.calls[fn] = true
	case !pureFuncs[fn.FullName()]:
		w.unfollowed("calls " + fn.FullName())
	case fn.Pkg().Path() == "fmt":
		w.fmtArguments(fn, call)
	case w.loadsLocalZone(fn, call):
		w.effects["loads the process time zone through "+fn.FullName()] = true
	}
}

// loadsLocalZone reports a call of time.Date or (time.Time).Format that may use time.Local, which loads the process
// time zone on its first use: a Date whose location is not time.UTC, a Format of a time not made in UTC (utcTime).
func (w *startupWalk) loadsLocalZone(fn *types.Func, call *ast.CallExpr) bool {
	switch fn.FullName() {
	case "time.Date":
		return len(call.Args) == 0 || !w.isTimeUTC(call.Args[len(call.Args)-1])
	case "(time.Time).Format":
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		return !ok || !w.utcTime(sel.X)
	}
	return false
}

// utcTime reports a time made in UTC: a call of (time.Time).UTC, or a time.Date in time.UTC.
func (w *startupWalk) utcTime(e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(w.info, &ast.CallExpr{Fun: ast.Unparen(call.Fun)})
	switch {
	case fn == nil:
		return false
	case fn.FullName() == "(time.Time).UTC":
		return true
	case fn.FullName() == "time.Date":
		return len(call.Args) > 0 && w.isTimeUTC(call.Args[len(call.Args)-1])
	}
	return false
}

// isTimeUTC reports the expression time.UTC.
func (w *startupWalk) isTimeUTC(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, ok := w.info.Uses[sel.Sel].(*types.Var)
	return ok && isPackageVar(v) && v.Pkg().Path() == "time" && v.Name() == "UTC"
}

// fmtArguments judges a fmt call's arguments: fmt formats a value through its String, Error, Format or GoString
// method, so a spread argument list or an argument whose type may hold a method is an effect.
func (w *startupWalk) fmtArguments(fn *types.Func, call *ast.CallExpr) {
	if call.Ellipsis.IsValid() {
		w.unfollowed("calls " + fn.FullName() + " on a spread argument list, whose methods fmt may call")
	}
	for _, arg := range call.Args {
		if t := w.info.TypeOf(arg); t != nil && hasMethods(t) {
			w.unfollowed("calls " + fn.FullName() + " on a " + t.String() + ", whose methods fmt may call")
		}
	}
}

// unfollowed records a call whose body the walk does not follow: an effect, and a dynamic start-up.
func (w *startupWalk) unfollowed(effect string) {
	w.effects[effect] = true
	w.dynamic = true
}

// hasMethods reports a type through which fmt may call a method: an interface, a type with a method on T or *T, or a
// composite holding one (fmt prints a pointer's, a slice's, an array's, a map's and a struct's parts by their own
// methods).
func hasMethods(t types.Type) bool {
	return methodsWithin(t, map[types.Type]bool{})
}

// methodsWithin is hasMethods over the types not yet seen.
func methodsWithin(t types.Type, seen map[types.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	if types.IsInterface(t) || types.NewMethodSet(t).Len() > 0 || types.NewMethodSet(types.NewPointer(t)).Len() > 0 {
		return true
	}
	return slices.ContainsFunc(partTypes(t), func(p types.Type) bool { return methodsWithin(p, seen) })
}

// partTypes are the types of the values a value of t holds: a pointer's, a slice's, an array's and a channel's
// element, a map's key and element, a struct's fields.
func partTypes(t types.Type) []types.Type {
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return []types.Type{u.Elem()}
	case *types.Slice:
		return []types.Type{u.Elem()}
	case *types.Array:
		return []types.Type{u.Elem()}
	case *types.Chan:
		return []types.Type{u.Elem()}
	case *types.Map:
		return []types.Type{u.Key(), u.Elem()}
	case *types.Struct:
		var parts []types.Type
		for f := range u.Fields() {
			parts = append(parts, f.Type())
		}
		return parts
	}
	return nil
}

// literal reads a called function literal's body, its parameters shared, once per walk.
func (w *startupWalk) literal(lit *ast.FuncLit) {
	if w.lits[lit] {
		return
	}
	w.lits[lit] = true
	w.shareFields(lit.Type.Params)
	w.declareFields(lit.Type.Results)
	w.taint(lit.Body)
	w.walk(lit.Body)
}

// testFileLiteral is the function literal a package-level test-file variable is initialised with; nil for another
// variable or initialiser, and for a variable some file rebinds (reboundVars): a call through it may run another
// function than that literal.
func (w *startupWalk) testFileLiteral(v *types.Var) *ast.FuncLit {
	if !isPackageVar(v) || !isTestFileObject(w.j.c, v) || w.j.reboundVars()[w.j.c.objectID(v)] {
		return nil
	}
	spec, ok := declNodeOf(w.j.c, v).(*ast.ValueSpec)
	if !ok || len(spec.Values) != len(spec.Names) {
		return nil
	}
	for i, n := range spec.Names {
		if n.Pos() == v.Pos() {
			lit, _ := ast.Unparen(spec.Values[i]).(*ast.FuncLit)
			return lit
		}
	}
	return nil
}

// reboundVars are the package-level variables some file of the side assigns (=, op=, ++, --, a range with =) or takes
// the address of, by objectID: what such a variable holds when a start-up reads it may not be its initial value.
func (j *startupJudge) reboundVars() map[string]bool {
	if j.bound != nil {
		return j.bound
	}
	j.bound = map[string]bool{}
	for name, f := range j.c.files {
		info := j.c.typeInfoOfFile(name)
		if info == nil {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			targets := assignedTargets(n)
			if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
				targets = []ast.Expr{u.X}
			}
			for _, t := range targets {
				if root := rootIdent(info, t); root != nil && isPackageVar(info.Uses[root]) {
					j.bound[j.c.objectID(info.Uses[root])] = true
				}
			}
			return true
		})
	}
	return j.bound
}

// builtin judges a call of a built-in: append, copy, clear and delete write the memory their first argument refers
// to, an effect unless that memory is fresh or a local's own (a call's result and a package-level variable are not),
// named by the variable it mentions or else by its text; close and print are effects.
func (w *startupWalk) builtin(name string, call *ast.CallExpr) {
	switch {
	case slices.Contains(pureBuiltins, name):
	case name == "append" || name == "copy" || name == "clear" || name == "delete":
		if len(call.Args) > 0 && !w.fresh(call.Args[0]) && w.writesShared(call.Args[0]) {
			held := w.sharedIn(call.Args[0])
			if held == "" {
				held = types.ExprString(call.Args[0])
			}
			w.effects["calls "+name+" on "+held] = true
		}
	default:
		w.effects["calls "+name] = true
	}
}

// writesShared reports a built-in's operand whose elements may be memory others hold: one reached from a call's result
// or a package-level variable, or from a local past the indirections it may share from.
func (w *startupWalk) writesShared(operand ast.Expr) bool {
	root := rootIdent(w.info, operand)
	if root == nil {
		return true
	}
	obj := w.objectOf(root)
	if obj == nil || isPackageVar(obj) {
		return true
	}
	d, shared := w.sharedDepth(obj)
	return shared && w.indirections(operand, true)+1 >= d
}
