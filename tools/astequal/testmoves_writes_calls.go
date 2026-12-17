package main

import (
	"go/ast"
	"go/types"
	"slices"
)

// called follows the argument e, or the function value e, of the call x.
func (w *useWalk) called(e ast.Expr, x *ast.CallExpr) ast.Expr {
	fn, tv := callee(w.rc.info, x), w.rc.info.Types[ast.Unparen(x.Fun)]
	i := slices.Index(x.Args, e)
	switch {
	case i < 0:
		return w.runs(e, x)
	case isTuple(w.rc.info.TypeOf(e)):
		w.use.refuses("hands the results of " + types.ExprString(e) + " to " + types.ExprString(x.Fun))
	case tv.IsType():
		return x
	case tv.IsBuiltin():
		return w.builtin(e, i, x)
	case fn == nil:
		w.give(e, x.Fun)
	case w.r.inModule(fn):
		w.pass(fn, e, i-receivers(w.rc, x))
	default:
		return w.library(fn, e, i-receivers(w.rc, x), x)
	}
	return nil
}

// receivers are the arguments of rc's call x before the parameters of what it calls: the receiver of a method named by
// its type.
func receivers(rc *runCode, x *ast.CallExpr) int {
	sel, isSel := ast.Unparen(x.Fun).(*ast.SelectorExpr)
	if isSel && rc.info.Selections[sel] != nil && rc.info.Selections[sel].Kind() == types.MethodExpr {
		return 1
	}
	return 0
}

// isTuple reports the type of a call of several results.
func isTuple(t types.Type) bool {
	_, ok := t.(*types.Tuple)
	return ok
}

// runs follows the function e, which x calls. What one of sync's Once functions made gives every caller the same
// result.
func (w *useWalk) runs(e ast.Expr, x *ast.CallExpr) ast.Expr {
	if id := rootIdent(w.rc.info, e); id != nil && w.r.isOnce(w.rc.info.ObjectOf(id)) {
		return x
	}
	w.use.runs = true
	return nil
}

// builtin follows the argument i of a call of a built-in function: len, cap and print read it, as delete does a key,
// and append and copy what they take a copy of.
func (w *useWalk) builtin(e ast.Expr, i int, x *ast.CallExpr) ast.Expr {
	switch name := types.ExprString(x.Fun); {
	case slices.Contains([]string{"len", "cap", "print", "println"}, name), name == "delete" && i > 0:
	case name == "append" && (i > 0 || w.made):
		return w.appended(e, i, x)
	case name == "copy" && i > 0:
		w.copied(e, x)
	default:
		w.use.writes("calls " + name + " on " + types.ExprString(e))
	}
	return nil
}

// appended follows the argument i of x, a call of append, to what that gives: memory of its own, unless e's elements
// are copied and hold no reference.
func (w *useWalk) appended(e ast.Expr, i int, x *ast.CallExpr) ast.Expr {
	if i > 0 && x.Ellipsis.IsValid() && w.isFlat(e) {
		return nil
	}
	w.made, w.part = true, ""
	return x
}

// copied follows e, whose elements the call x of copy or maps.Copy puts in its first argument.
func (w *useWalk) copied(e ast.Expr, x *ast.CallExpr) {
	if !w.isFlat(e) {
		w.use.refuses("puts " + types.ExprString(e) + " in " + types.ExprString(x.Args[0]))
	}
}

// isFlat reports that the elements of e hold no reference, so a copy of them shares nothing with e.
func (w *useWalk) isFlat(e ast.Expr) bool {
	return !slices.ContainsFunc(elementTypes(w.rc.info.TypeOf(e)), holdsMemory)
}

// pass follows e to the parameter i of the module function fn, -1 for its receiver, or of each method that a call of an
// interface's may run.
func (w *useWalk) pass(fn *types.Func, e ast.Expr, i int) {
	run := w.r.runBy(fn)
	for _, fn := range run {
		rc, param := w.r.codeOf(w.r.k.key(fn)), paramOf(fn, i)
		if rc == nil {
			run = nil
		} else if param != nil {
			w.use.to = append(w.use.to, holder{rc: rc, at: param.Pos(), part: w.part})
		}
	}
	if len(run) == 0 {
		w.use.refuses("calls " + fn.FullName() + " on " + types.ExprString(e))
	}
}

// runBy are the module functions a call of the module function fn may run: fn, or for an interface's method each that
// may be it; none when a type outside the module may be what the interface holds.
func (r *runReader) runBy(fn *types.Func) []*types.Func {
	if !isInterfaceMethod(fn) {
		return []*types.Func{fn.Origin()}
	}
	if r.mayBeLibrarys(fn) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(r.named[fn.Name()]), func(m *types.Func) bool { return !mayImplement(m, fn) })
}

// mayBeLibrarys reports whether an exported type outside the module has every method of fn's interface, by name.
func (r *runReader) mayBeLibrarys(fn *types.Func) bool {
	if r.library == nil {
		r.library = r.libraryMethods()
	}
	wanted := methodNames(fn.Signature().Recv().Type())
	return slices.ContainsFunc(r.library, func(has map[string]bool) bool {
		for want := range wanted {
			if !has[want] {
				return false
			}
		}
		return true
	})
}

// libraryMethods are the names of the methods of each exported type of the packages outside the module that the
// module's files import, or that these do.
func (r *runReader) libraryMethods() []map[string]bool {
	var methods []map[string]bool
	seen := map[string]bool{}
	for queue := r.imported; len(queue) > 0; queue = queue[1:] {
		pkg := queue[0]
		if seen[pkg.Path()] {
			continue
		}
		seen[pkg.Path()] = true
		queue = append(slices.Clip(queue), pkg.Imports()...)
		for _, name := range pkg.Scope().Names() {
			tn, isType := pkg.Scope().Lookup(name).(*types.TypeName)
			if isType && tn.Exported() && !r.inModule(tn) {
				methods = append(methods, methodNames(tn.Type()))
			}
		}
	}
	return methods
}

// method follows e, a method of which the selector p names. A method of a value gets a copy of it, one of a pointer its
// address.
func (w *useWalk) method(e ast.Expr, p *ast.SelectorExpr) ast.Expr {
	fn, t := w.rc.info.Uses[p.Sel].(*types.Func), w.rc.info.TypeOf(e)
	byAddress := isPointer(fn.Signature().Recv().Type()) && !isPointer(t)
	if w.copy || !byAddress && !holdsMemory(t) {
		return nil
	}
	x := w.callOf(p)
	switch {
	case x == nil:
		w.use.refuses("gives the method " + types.ExprString(p) + " as a value")
		return nil
	case fn.Pkg() != nil && w.r.inModule(fn):
		w.pass(fn, e, -1)
		return nil
	case isInterfaceMethod(fn) && slices.Contains(calledMethods, fn.Name()):
		w.runMethods(t)
		return x
	}
	w.runOwn(fn)
	return w.library(fn, e, -1, x)
}

// runOwn follows a value to the receiver of each of the module's methods that a call of its method fn, a library's
// interface's, may run; to none for another method.
func (w *useWalk) runOwn(fn *types.Func) {
	if !isInterfaceMethod(fn) {
		return
	}
	for _, m := range w.r.named[fn.Name()] {
		if rc := w.r.codeOf(w.r.k.key(m)); rc != nil && mayImplement(m, fn) {
			w.use.to = append(w.use.to, holder{rc: rc, at: m.Signature().Recv().Pos(), part: w.part})
		}
	}
}

// callOf is the call whose function p is; nil when p gives it as a value.
func (w *useWalk) callOf(p ast.Expr) *ast.CallExpr {
	for {
		switch parent := w.rc.parents[p].(type) {
		case *ast.ParenExpr:
			p = parent
		case *ast.CallExpr:
			if !slices.Contains(parent.Args, p) {
				return parent
			}
			return nil
		default:
			return nil
		}
	}
}

// library follows e, the argument i or for -1 the receiver of the call x of a function outside the module: to the
// call's result, the functions it is given beside e, and the methods it may run, unless it writes e (libraryWrite).
func (w *useWalk) library(fn *types.Func, e ast.Expr, i int, x *ast.CallExpr) ast.Expr {
	if sig, isFunc := w.rc.info.TypeOf(e).Underlying().(*types.Signature); isFunc && i >= 0 {
		w.use.runs = true
		if !isIterator(sig) {
			return nil
		}
	}
	if writes := libraryWrite(fn); writes == everything || writes == i {
		w.use.writes("calls " + fn.FullName() + " on " + types.ExprString(e))
		return nil
	}
	if !slices.Contains([]string{"maps", "slices"}, fn.Pkg().Path()) {
		w.runMethods(w.rc.info.TypeOf(e))
	}
	for _, arg := range x.Args {
		if arg != e {
			w.give(e, arg)
		}
	}
	return w.libraryResult(fn, e, x)
}

// libraryResult follows e from the call x of fn, which only reads it, to the call's result or to what fn puts it in.
func (w *useWalk) libraryResult(fn *types.Func, e ast.Expr, x *ast.CallExpr) ast.Expr {
	w.part = ""
	name, path := fn.FullName(), fn.Pkg().Path()
	switch {
	case name == "errors.As":
		w.storeBehind(e, x.Args[1])
	case name == "maps.Copy":
		w.copied(e, x)
	case name == "(context.Context).Done": // a channel that only tells the context is over
	case slices.Contains(copyingFuncs, name) && w.isFlat(e), slices.Contains(encodingFuncs, name):
	case isErrorType(w.rc.info.TypeOf(x)) && path != "errors" && path != "fmt": // it tells of e in text
	default:
		return x
	}
	return nil
}

// isIterator reports a function that hands what it goes through to the function it is given.
func isIterator(sig *types.Signature) bool {
	if sig.Params().Len() != 1 {
		return false
	}
	_, isFunc := sig.Params().At(0).Type().Underlying().(*types.Signature)
	return isFunc
}

// storeBehind follows e to the variable whose address to is.
func (w *useWalk) storeBehind(e, to ast.Expr) {
	if addr, ok := ast.Unparen(to).(*ast.UnaryExpr); ok {
		w.store(e, addr.X)
		return
	}
	w.use.refuses("puts " + types.ExprString(e) + " in " + types.ExprString(to))
}

// runMethods follows a value of type t that a library prints, encodes or compares to the module's methods it may run
// (calledMethods): to the receiver of those of the types it may hold, and to the parameters that take it.
func (w *useWalk) runMethods(t types.Type) {
	held := heldTypes(t)
	for _, name := range calledMethods {
		for _, m := range w.r.named[name] {
			rc := w.r.codeOf(w.r.k.key(m))
			if rc == nil {
				continue
			}
			if held[anyType] || held[varName(receiverTypeName(m))] {
				w.use.to = append(w.use.to, holder{rc: rc, at: m.Signature().Recv().Pos()})
			}
			for param := range m.Signature().Params().Variables() {
				if holdsMemory(param.Type()) && types.AssignableTo(t, param.Type()) {
					w.use.to = append(w.use.to, holder{rc: rc, at: param.Pos()})
				}
			}
		}
	}
}

// give follows e to the parameters of the functions the value f may be. What holds f is followed test by test
// (heldByFunc).
func (w *useWalk) give(e, f ast.Expr) {
	f = ast.Unparen(f)
	fn := w.namedFunc(f)
	switch {
	case !takesMemory(w.rc.info.TypeOf(f)):
	case fn == nil:
		w.giveValue(e, f)
	case !w.r.inModule(fn):
		w.use.refuses("hands " + given(e, f) + " to the function " + fn.FullName())
	default:
		for i := range fn.Signature().Params().Len() {
			w.pass(fn, e, i)
		}
	}
}

// giveValue is give for a value f that names no function.
func (w *useWalk) giveValue(e, f ast.Expr) {
	switch f := f.(type) {
	case *ast.FuncLit:
		for _, param := range fieldObjects(w.rc.info, f.Type.Params) {
			w.use.to = append(w.use.to, holder{rc: w.rc, at: param.Pos()})
		}
		return
	case *ast.CallExpr:
		if w.rc.info.Types[ast.Unparen(f.Fun)].IsType() {
			w.give(e, f.Args[0])
			return
		}
	case *ast.Ident:
		if obj := w.rc.info.ObjectOf(f); isLocalVar(obj) {
			w.use.to = append(w.use.to, holder{rc: w.rc, at: obj.Pos(), kind: heldByFunc})
			return
		}
	}
	w.use.refuses("hands " + given(e, f) + " to the function " + types.ExprString(f))
}

// given is how a refusal names e, given to the function f; "it" when what holds f is followed and e is not at hand.
func given(e, f ast.Expr) string {
	if ast.Unparen(e) == f {
		return "it"
	}
	return types.ExprString(e)
}

// namedFunc is the function f names; nil for another value, a method's among them.
func (w *useWalk) namedFunc(f ast.Expr) *types.Func {
	var id *ast.Ident
	switch f := calledExpr(f).(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		if w.rc.info.Selections[f] == nil {
			id = f.Sel
		}
	}
	fn, _ := w.rc.info.Uses[id].(*types.Func)
	return fn
}

// takesMemory reports a function type one of whose parameters may hold a reference.
func takesMemory(t types.Type) bool {
	sig, isFunc := t.Underlying().(*types.Signature)
	if !isFunc {
		return false
	}
	for param := range sig.Params().Variables() {
		if holdsMemory(param.Type()) {
			return true
		}
	}
	return false
}
