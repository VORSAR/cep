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
	case i < receivers(w.rc, x) && len(w.rc.info.Selections[ast.Unparen(x.Fun).(*ast.SelectorExpr)].Index()) > 1:
		w.use.refuses("calls " + types.ExprString(x.Fun) + ", a method of an embedded type")
	case isTuple(w.rc.info.TypeOf(e)):
		w.use.refuses("hands the results of " + types.ExprString(e) + " to " + types.ExprString(x.Fun))
	case tv.IsType():
		return w.converted(e, x, tv.Type)
	case tv.IsBuiltin():
		return w.builtin(e, i, x)
	case fn == nil:
		w.give(e, x.Fun)
	case w.r.inModule(fn):
		w.pass(fn, e, i-receivers(w.rc, x), w.argument(fn, i-receivers(w.rc, x), x))
	default:
		return w.library(fn, e, i-receivers(w.rc, x), x)
	}
	return nil
}

// converted follows e to the conversion x of it to the type t: that of a slice to an array copies its elements.
func (w *useWalk) converted(e ast.Expr, x *ast.CallExpr, t types.Type) ast.Expr {
	if isArray(t) && !isArray(w.rc.info.TypeOf(e)) {
		w.deref()
		w.part = ""
	}
	return x
}

// argument is how the value lies in the parameter that gets it as the argument i of x, a call of fn: in a slice of its
// own when it is one of a variable number.
func (w *useWalk) argument(fn *types.Func, i int, x *ast.CallExpr) held {
	if !fn.Signature().Variadic() || i < fn.Signature().Params().Len()-1 || x.Ellipsis.IsValid() {
		return w.held
	}
	return held{depth: w.behind().depth, funcs: w.funcs}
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
	if id := rootIdent(w.rc.info, e); w.funcs == runOnce || id != nil && w.r.isOnce(w.rc.info.ObjectOf(id)) {
		w.held = w.anywhere()
		return x
	}
	w.use.runs = true
	return nil
}

// builtin follows the argument i of a call of a built-in function: append, copy and new put it in other memory.
func (w *useWalk) builtin(e ast.Expr, i int, x *ast.CallExpr) ast.Expr {
	switch name := types.ExprString(x.Fun); {
	case name == "append" && (i > 0 || w.depth > 0):
		return w.appended(e, i, x)
	case name == "copy" && i > 0:
		w.copiedTo(e, x)
	case name == "new":
		w.held = w.behind()
		return x
	case !w.isKeptBy(name, i):
		w.use.writes("calls " + name + " on " + types.ExprString(e))
	}
	return nil
}

// isKeptBy reports that the built-in function name leaves the value as it is in its argument i: len, cap and print
// read it, as delete does a key, and what the others change is the argument's own memory, which the code may have made.
func (w *useWalk) isKeptBy(name string, i int) bool {
	return slices.Contains([]string{"len", "cap", "print", "println"}, name) || name == "delete" && i > 0 ||
		w.depth > 0 && slices.Contains([]string{"clear", "copy", "delete"}, name)
}

// appended follows the argument i of x, a call of append, to what that gives: the list e, longer, or one whose elements
// e is of, or whose elements are e's unless these hold no reference. It may be put in the first argument's memory too,
// past the end of that, which only a list cut to an end of its own shows.
func (w *useWalk) appended(e ast.Expr, i int, x *ast.CallExpr) ast.Expr {
	switch isSpread := i > 0 && x.Ellipsis.IsValid(); {
	case isSpread && w.isFlat(e):
		return nil
	case isSpread:
		w.held = w.copied()
	case i > 0:
		w.held = held{depth: w.behind().depth, funcs: w.funcs}
	}
	if i > 0 && w.r.isCut(w.rc.info.TypeOf(x)) {
		w.put(w.held, e, x.Args[0], x.Args[0])
	}
	return x
}

// isCut reports that the module's code cuts a list or an array with elements as t's has to an end it names (x[:n]).
func (r *runReader) isCut(t types.Type) bool {
	if r.cut == nil {
		r.cut = map[string]bool{}
		for name, f := range r.c.files {
			info := r.c.typeInfoOfFile(name)
			ast.Inspect(f, func(n ast.Node) bool {
				if x, isSlice := n.(*ast.SliceExpr); isSlice && x.High != nil && info != nil {
					r.cut[elementName(info.TypeOf(x.X))] = true
				}
				return true
			})
		}
	}
	return r.cut[elementName(t)]
}

// elementName is the name of the type of the elements of t, a list or an array or a pointer to one, by its package's
// path; "" for a string's.
func elementName(t types.Type) string {
	if p, isPointer := t.Underlying().(*types.Pointer); isPointer {
		t = p.Elem()
	}
	if elems := elementTypes(t); len(elems) == 1 {
		return types.TypeString(elems[0], nil)
	}
	return ""
}

// copiedTo follows e, whose elements the call x of copy or maps.Copy puts in its first argument.
func (w *useWalk) copiedTo(e ast.Expr, x *ast.CallExpr) {
	if !w.isFlat(e) {
		w.put(w.copied(), e, x.Args[0], x.Args[0])
	}
}

// isFlat reports that the elements of e hold no reference, so a copy of them shares nothing with e.
func (w *useWalk) isFlat(e ast.Expr) bool {
	return !slices.ContainsFunc(elementTypes(w.rc.info.TypeOf(e)), w.in)
}

// pass follows e to the parameter i of the module function fn, -1 for its receiver, or of each method that a call of an
// interface's may run, where the value lies as in says.
func (w *useWalk) pass(fn *types.Func, e ast.Expr, i int, in held) {
	run := w.r.runBy(fn)
	for _, m := range run {
		rc, param := w.r.codeOf(w.r.k.key(m)), paramOf(m, i)
		if rc == nil {
			run = nil
		} else if param != nil {
			h := holder{rc: rc, at: param.Pos(), held: in}
			if isInterfaceMethod(fn) && i < 0 {
				h.held = in.received(param)
			}
			w.use.to = append(w.use.to, h)
		}
	}
	if len(run) == 0 {
		w.use.refuses("calls " + fn.FullName() + " on " + types.ExprString(e))
	}
}

// received is h in the receiver param of a method that runs for an interface's: one that is no pointer may be a copy of
// what the pointer in the interface leads to.
func (h held) received(param *types.Var) held {
	if !isPointer(param.Type()) {
		h.depth = max(h.depth-1, 0)
	}
	return h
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

// method follows e, a method of which, for a value of type t, the selector p names. A method of a value gets a copy of
// it, one of a pointer its address.
func (w *useWalk) method(e ast.Expr, p *ast.SelectorExpr, t types.Type) ast.Expr {
	fn := w.rc.info.Uses[p.Sel].(*types.Func)
	recv := fn.Signature().Recv().Type()
	byAddress := isPointer(recv) && !isPointer(t)
	if w.copy || !byAddress && !w.in(t) {
		return nil
	}
	x := w.callOf(p)
	switch {
	case x == nil:
		w.use.refuses("gives the method " + types.ExprString(p) + " as a value")
		return nil
	case byAddress:
		w.address()
	case isPointer(t) && !isPointer(recv):
		w.deref()
	}
	return w.methodCall(fn, e, x, t)
}

// methodCall follows e, of type t, to the receiver of the method fn that x calls.
func (w *useWalk) methodCall(fn *types.Func, e ast.Expr, x *ast.CallExpr, t types.Type) ast.Expr {
	if w.r.inModule(fn) {
		w.pass(fn, e, -1, w.held)
		return nil
	}
	if isInterfaceMethod(fn) && slices.Contains(calledMethods, fn.Name()) {
		w.runMethods(t)
		w.held = w.anywhere()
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
			recv := m.Signature().Recv()
			w.use.to = append(w.use.to, holder{rc: rc, at: recv.Pos(), held: w.received(recv)})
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
	ofElements := slices.Contains([]string{"maps", "slices"}, fn.Pkg().Path()) // it changes a list's or a map's alone
	if libraryWritesTo(fn, i) && !(ofElements && w.depth > 0) {
		w.use.writes("calls " + fn.FullName() + " on " + types.ExprString(e))
		return nil
	}
	if !ofElements {
		w.runMethods(w.rc.info.TypeOf(e))
	}
	was := w.held
	w.held = w.anywhere()
	for _, arg := range x.Args {
		if arg != e {
			w.give(e, arg)
		}
	}
	w.held = was
	return w.libraryResult(fn, e, x)
}

// libraryResult follows e from the call x of fn, which only reads it, to the call's result or to what fn puts it in.
func (w *useWalk) libraryResult(fn *types.Func, e ast.Expr, x *ast.CallExpr) ast.Expr {
	name, was := fn.FullName(), w.held
	w.held = held{} // a function it gives may hold the value
	switch {
	case name == "errors.As":
		w.storeBehind(e, x.Args[1])
	case name == "maps.Copy" && e == x.Args[1]:
		w.held = was
		w.copiedTo(e, x)
	case slices.Contains(copyingFuncs, name) && w.isFlat(e), onlyTells(fn, w.rc.info.TypeOf(x)):
	case slices.Contains(copyingFuncs, name):
		w.held = was.copied()
		return x
	default:
		return x
	}
	return nil
}

// onlyTells reports that the result of type t of the library's function fn tells of what that is given, and holds none
// of it: an encoding, the end of a context, or an error but for one that wraps another.
func onlyTells(fn *types.Func, t types.Type) bool {
	path := fn.Pkg().Path()
	return slices.Contains(encodingFuncs, fn.FullName()) || fn.FullName() == "(context.Context).Done" ||
		isErrorType(t) && path != "errors" && path != "fmt"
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
				w.use.to = append(w.use.to, holder{rc: rc, at: m.Signature().Recv().Pos(), held: w.anywhere()})
			}
			for param := range m.Signature().Params().Variables() {
				if holdsMemory(param.Type()) && types.AssignableTo(t, param.Type()) {
					w.use.to = append(w.use.to, holder{rc: rc, at: param.Pos(), held: w.anywhere()})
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
			w.pass(fn, e, i, w.held)
		}
	}
}

// giveValue is give for a value f that names no function.
func (w *useWalk) giveValue(e, f ast.Expr) {
	switch f := f.(type) {
	case *ast.FuncLit:
		for _, param := range fieldObjects(w.rc.info, f.Type.Params) {
			w.use.to = append(w.use.to, holder{rc: w.rc, at: param.Pos(), held: w.held})
		}
		return
	case *ast.CallExpr:
		if w.rc.info.Types[ast.Unparen(f.Fun)].IsType() {
			w.give(e, f.Args[0])
			return
		}
	case *ast.Ident:
		if obj := w.rc.info.ObjectOf(f); isLocalVar(obj) {
			w.use.to = append(w.use.to, holder{rc: w.rc, at: obj.Pos(), kind: heldByFunc, held: w.held})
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
