package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// aliases are the package-level variables whose memory each local, parameter and result of one test's test-file code
// may hold, by the place that declares it, a function's results by the function's: one set for the whole code, so an
// argument is held by the parameter in every call, and what is stored behind a reference by what else holds it.
type aliases struct {
	r       *runReader
	code    []*runCode
	held    map[string]map[string]bool
	cut     map[string]bool // the variables the code slices short of their end, where an append may write
	changed bool
	written map[string]string     // the variables written, each with the first way
	passed  map[types.Object]bool // the test-file functions the code names as values, which any call of a value may run
	values  []*types.Func         // the functions outside the test files it names so
	outside []outsideValue        // the values whose methods code outside the test files may call
	handed  []handedValue         // what that code may put of one argument in what another refers to
}

// solve follows the code's stores, calls and returns until nothing changes, then judges its writes.
func (a *aliases) solve() {
	a.findValues()
	a.outside = a.outsideValues()
	for _, rc := range a.code {
		for _, x := range rc.calls {
			a.handed = append(a.handed, a.handedBy(rc, x)...)
		}
	}
	for a.changed = true; a.changed; {
		a.changed = false
		a.flowAll()
	}
	for _, rc := range a.code {
		a.judge(rc)
	}
}

// flowAll records once what all the code makes its objects hold.
func (a *aliases) flowAll() {
	for _, rc := range a.code {
		a.flow(rc)
	}
	for _, v := range a.outside {
		a.pass(v.rc, v.method.Signature().Recv(), v.value)
	}
	for _, h := range a.handed {
		a.hold(h.to, a.mentioned(h.rc, h.value))
	}
}

// judge records what rc writes: its assignments, its calls, and the methods it gives as values.
func (a *aliases) judge(rc *runCode) {
	for _, target := range rc.targets {
		a.assigned(rc, target)
	}
	for _, x := range rc.calls {
		a.called(rc, x)
	}
	for _, sel := range rc.methodValues {
		a.given(rc, rc.info.Uses[sel.Sel].(*types.Func), -1, sel.X)
	}
}

// place names an object by where it is declared, which a type switch's clauses share.
func (a *aliases) place(obj types.Object) string { return a.r.c.fset.Position(obj.Pos()).String() }

// hold records that obj, a variable or a function for its results, may hold the memory of vars.
func (a *aliases) hold(obj types.Object, vars map[string]bool) {
	if obj == nil || len(vars) == 0 || !holdsMemory(obj.Type()) {
		return
	}
	at := a.place(obj)
	if a.held[at] == nil {
		a.held[at] = map[string]bool{}
	}
	n := len(a.held[at])
	maps.Copy(a.held[at], vars)
	a.changed = a.changed || len(a.held[at]) > n
}

// flow records what the stores, returns, type switches and calls of rc make its objects hold.
func (a *aliases) flow(rc *runCode) {
	for _, s := range rc.stores {
		a.put(rc, rc.root(s.target), s.value)
	}
	for _, e := range rc.returns {
		a.put(rc, rc.obj, e)
	}
	for _, x := range rc.slices {
		if x.High != nil && x.Max == nil {
			maps.Copy(a.cut, a.mentioned(rc, &ast.UnaryExpr{Op: token.AND, X: x.X}))
		}
	}
	for _, x := range rc.switches {
		a.flowSwitch(rc, x)
	}
	for _, x := range rc.calls {
		a.bind(rc, x)
	}
	for _, sel := range rc.methodValues {
		if fn := rc.info.Uses[sel.Sel].(*types.Func); a.passed[fn.Origin()] {
			a.pass(rc, fn.Origin().Signature().Recv(), &ast.UnaryExpr{Op: token.AND, X: sel.X})
		}
	}
}

// flowSwitch records that each clause's symbol of a type switch holds what the value switched on does.
func (a *aliases) flowSwitch(rc *runCode, x *ast.TypeSwitchStmt) {
	if assign, ok := x.Assign.(*ast.AssignStmt); ok {
		for _, clause := range x.Body.List {
			a.put(rc, rc.info.Implicits[clause], assign.Rhs[0])
		}
	}
}

// put records that obj holds what value does, and that each local the value names holds what is stored behind obj.
func (a *aliases) put(rc *runCode, obj types.Object, value ast.Expr) {
	if obj == nil {
		return
	}
	a.hold(obj, a.mentioned(rc, value))
	if root := rc.root(value); isLocalVar(root) {
		a.hold(root, a.held[a.place(obj)])
	}
}

// mentioned are the package-level variables whose memory a value of e may hold: those it names through a type that
// holds memory, the address of any, and those the locals and the functions it names may hold. An error it names is
// compared and printed, and no memory unless the code asserts its type.
func (a *aliases) mentioned(rc *runCode, e ast.Expr) map[string]bool {
	vars := map[string]bool{}
	ast.Inspect(e, func(n ast.Node) bool {
		x, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if t := rc.info.TypeOf(x); t != nil && !holdsMemory(t) {
			return false
		}
		switch x := x.(type) {
		case *ast.Ident:
			if obj := rc.info.ObjectOf(x); !isPackageVar(obj) || !isErrorType(obj.Type()) {
				a.named(obj, vars)
			}
		case *ast.UnaryExpr:
			a.named(rc.root(x.X), vars)
		case *ast.TypeAssertExpr:
			a.named(rc.root(x.X), vars)
		case *ast.CallExpr:
			a.result(rc, x, vars)
			return false
		}
		return true
	})
	return vars
}

// named adds to vars what the variable obj may hold, itself for a module's.
func (a *aliases) named(obj types.Object, vars map[string]bool) {
	switch {
	case isPackageVar(obj) && a.r.inModule(obj):
		vars[varName(obj)] = true
		maps.Copy(vars, a.held[a.place(obj)])
	case isLocalVar(obj):
		maps.Copy(vars, a.held[a.place(obj)])
	}
}

// behindPackageVar are the package-level variables whose memory may lie behind the package-level variable obj: itself,
// those its initialiser names, and what the code puts in it.
func (a *aliases) behindPackageVar(obj types.Object) map[string]bool {
	vars := a.r.holding(varName(obj))
	maps.Copy(vars, a.held[a.place(obj)])
	return vars
}

// result adds to vars what a call's result may hold: what a module function it names returns, or anything another is
// given.
func (a *aliases) result(rc *runCode, x *ast.CallExpr, vars map[string]bool) {
	fn := callee(rc.info, x)
	if fn == nil || !a.r.inModule(fn) || isInterfaceMethod(fn) {
		if assertsError(fn) {
			a.named(rc.root(x.Args[0]), vars)
		}
		for i, arg := range x.Args {
			if !copiesElements(rc.info, fn, x, i) {
				maps.Copy(vars, a.mentioned(rc, arg))
			}
		}
		maps.Copy(vars, a.mentioned(rc, x.Fun))
		return
	}
	maps.Copy(vars, a.held[a.place(fn.Origin())])
	for _, obj := range a.r.returned(fn.Origin()) {
		if isPackageVar(obj) {
			maps.Copy(vars, a.behindPackageVar(obj))
		} else if arg := argumentOf(rc.info, x, fn.Origin(), obj); arg != nil {
			maps.Copy(vars, a.mentioned(rc, arg))
		}
	}
}

// argumentOf is what the call x of fn passes to fn's parameter obj, or the address of its operand to fn's receiver;
// nil for another variable of fn.
func argumentOf(info *types.Info, x *ast.CallExpr, fn *types.Func, obj types.Object) ast.Expr {
	for i, arg := range x.Args {
		if paramOf(fn, i).Pos() == obj.Pos() {
			return arg
		}
	}
	recv := fn.Signature().Recv()
	sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr)
	if ok && recv != nil && recv.Pos() == obj.Pos() && info.Selections[sel] != nil {
		return &ast.UnaryExpr{Op: token.AND, X: sel.X}
	}
	return nil
}

// bind passes a call's receiver and arguments to the parameters that may receive them: a test-file function's, or
// those of each method an interface's may run; and, for a call that may call a function it is given or is one's value,
// those of the code's function literals (bindLiterals).
func (a *aliases) bind(rc *runCode, x *ast.CallExpr) {
	fn, tv := callee(rc.info, x), rc.info.Types[ast.Unparen(x.Fun)]
	switch {
	case tv.IsType() || tv.IsBuiltin():
		return
	case fn == nil:
		a.bindLiterals(rc, x)
		return
	case !isTestFileObject(a.r.c, fn):
		a.bindLiterals(rc, x)
		a.bindMethods(rc, x)
	}
	for _, to := range a.code {
		if target := calledBy(fn, to.obj); target != nil {
			a.bindFunction(rc, x, target)
		}
	}
}

// bindFunction passes a call's receiver and arguments to the function target's.
func (a *aliases) bindFunction(rc *runCode, x *ast.CallExpr, target *types.Func) {
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && target.Signature().Recv() != nil {
		a.pass(rc, target.Signature().Recv(), &ast.UnaryExpr{Op: token.AND, X: sel.X})
	}
	for i, arg := range x.Args {
		a.pass(rc, paramOf(target, i), arg)
	}
}

// calledBy is obj when a call of fn may run it: fn itself, or, for an interface's, a method of a type that may
// implement it; else nil.
func calledBy(fn *types.Func, obj types.Object) *types.Func {
	to, ok := obj.(*types.Func)
	if !ok || to != fn.Origin() && (!isInterfaceMethod(fn) || !mayImplement(to, fn)) {
		return nil
	}
	return to
}

// bindLiterals passes a call's arguments to each parameter, of a type an argument, or its elements, has, of a function
// literal or of a test-file function the code names as a value.
func (a *aliases) bindLiterals(rc *runCode, x *ast.CallExpr) {
	for _, arg := range x.Args {
		vars := a.mentioned(rc, arg)
		for _, to := range a.code {
			for _, param := range a.valueParams(to) {
				if len(vars)+len(a.held[a.place(param)]) > 0 && passesTo(rc.info.TypeOf(arg), param.Type()) {
					a.pass(rc, param.(*types.Var), arg)
				}
			}
		}
	}
}

// valueParams are the parameters of the functions of to a call of a value may run: its literals', and its own when the
// code names it as a value.
func (a *aliases) valueParams(to *runCode) []types.Object {
	fn, isFunc := to.obj.(*types.Func)
	if !isFunc || !a.passed[fn] {
		return to.lits
	}
	params := slices.Clone(to.lits)
	if recv := fn.Signature().Recv(); recv != nil {
		params = append(params, recv)
	}
	for param := range fn.Signature().Params().Variables() {
		params = append(params, param)
	}
	return params
}

// findValues gathers the functions the code names as values.
func (a *aliases) findValues() {
	a.passed = map[types.Object]bool{}
	for _, rc := range a.code {
		for _, id := range uncalled(rc.info, rc.body) {
			if fn := rc.info.Uses[id].(*types.Func).Origin(); isTestFileObject(a.r.c, fn) {
				a.passed[fn] = true
			} else if !slices.Contains(a.values, fn) {
				a.values = append(a.values, fn)
			}
		}
	}
}

// pass puts an argument in a parameter the function can read that holds memory.
func (a *aliases) pass(rc *runCode, param *types.Var, arg ast.Expr) {
	if param != nil && param.Name() != "" && param.Name() != "_" && holdsMemory(param.Type()) {
		a.put(rc, param, arg)
	}
}

// assigned judges an assignment's target: a package-level variable, with those its initialiser names when the target
// lies behind it; or what the reference it lies behind may hold, unless the code made that memory.
func (a *aliases) assigned(rc *runCode, target ast.Expr) {
	behind, root := reference(rc.info, target), rc.root(target)
	switch {
	case isPackageVar(root) && behind == nil:
		a.wrote("writes "+varName(root), map[string]bool{varName(root): true})
	case isPackageVar(root):
		a.wroteBehind("writes "+varName(root), rc.info.TypeOf(behind), a.behindPackageVar(root))
	case behind == nil || isOwn(rc.info, behind, rc.own):
	case root != nil:
		a.wroteBehind("writes through "+types.ExprString(behind), rc.info.TypeOf(behind), a.held[a.place(root)])
	default:
		a.wroteBehind("writes through "+types.ExprString(behind), rc.info.TypeOf(behind), a.mentioned(rc, behind))
	}
}

// wroteBehind records a write of the memory a reference of type t refers to, which one of vars may hold.
func (a *aliases) wroteBehind(how string, t types.Type, vars map[string]bool) {
	a.wrote(how, a.r.changed(vars, regionsBehind(t), false))
}

// wrote records a write of each of vars.
func (a *aliases) wrote(how string, vars map[string]bool) {
	for v := range vars {
		if a.written[v] == "" || how < a.written[v] {
			a.written[v] = how
		}
	}
}

// called judges what one call writes of what it is given: append, copy, clear and delete, and a function outside the
// test files.
func (a *aliases) called(rc *runCode, x *ast.CallExpr) {
	if rc.writesBuiltin(x) {
		vars := a.mentioned(rc, x.Args[0])
		if isBuiltinCall(rc.info, x, "append") {
			maps.DeleteFunc(vars, func(v string, _ bool) bool { return !a.cut[v] })
		}
		a.wroteBehind("calls "+types.ExprString(x.Fun)+" on "+types.ExprString(x.Args[0]), rc.info.TypeOf(x.Args[0]), vars)
		return
	}
	fn := callee(rc.info, x)
	a.runsGiven(rc, x, fn)
	if fn == nil {
		return
	}
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && rc.info.Selections[sel] != nil {
		a.given(rc, fn, -1, sel.X)
	}
	for i, arg := range x.Args {
		a.given(rc, fn, i, arg)
	}
}

// given records what the function fn, declared outside the test files, may write behind arg, its argument i or, for
// -1, its receiver, whose address a method may take.
func (a *aliases) given(rc *runCode, fn *types.Func, i int, arg ast.Expr) {
	t, value := rc.info.TypeOf(arg), arg
	if i < 0 && !isPointer(t) {
		t, value = types.NewPointer(t), &ast.UnaryExpr{Op: token.AND, X: arg}
	}
	if isTestFileObject(a.r.c, fn) || isHandle(t) || i >= 0 && rc.keepsFromCallee(arg) {
		return
	}
	regions, anything := a.r.givenRegions(fn, i, t)
	if len(regions) > 0 || anything {
		a.wrote("calls "+fn.FullName()+" on "+types.ExprString(arg), a.r.changed(a.mentioned(rc, value), regions, anything))
	}
}

// givenRegions are the types of the memory fn may write behind its parameter i, given a value of type t: what a module
// function writes there, or, for one outside the module, any memory t reaches unless libraryWrites says otherwise.
func (r *runReader) givenRegions(fn *types.Func, i int, t types.Type) (regions []types.Type, anything bool) {
	if fn.Pkg() != nil && r.inModule(fn) {
		return r.writesBehind(fn, i), false
	}
	if fn.Pkg() == nil {
		return nil, false
	}
	if writes := libraryWrite(fn); writes != everything && writes != i {
		return nil, false
	}
	if assertsError(fn) && isPointer(t) { // it sets the variable its target points to, and nothing behind that
		return regionsBehind(t), false
	}
	reach := reachOf(t)
	return reach.regions, reach.anything
}

// writesBuiltin reports a call of append, copy, clear or delete on memory the code did not make.
func (rc *runCode) writesBuiltin(x *ast.CallExpr) bool {
	return isBuiltinCall(rc.info, x, "append", "copy", "clear", "delete") && !isOwn(rc.info, x.Args[0], rc.own)
}

// keepsFromCallee reports an argument through which no variable's memory can be written: a function, or memory the
// code made whose elements refer to nothing.
func (rc *runCode) keepsFromCallee(arg ast.Expr) bool {
	t := rc.info.TypeOf(arg)
	switch t.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Struct:
		return !holdsMemory(t)
	}
	return isOwn(rc.info, arg, rc.own) && !slices.ContainsFunc(elementTypes(t), holdsMemory)
}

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

// passesTo reports an argument of type arg whose memory a parameter of type param of a function called with it may
// hold: the types, or the argument's elements' and the parameter's, are the same.
func passesTo(arg, param types.Type) bool {
	return holdsMemory(param) && (types.AssignableTo(arg, param) || slices.ContainsFunc(elementTypes(arg),
		func(t types.Type) bool { return types.AssignableTo(t, param) }))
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

// copiesElements reports an argument of a call whose result holds copies of its elements, which hold no memory.
func copiesElements(info *types.Info, fn *types.Func, x *ast.CallExpr, i int) bool {
	copies := fn != nil && slices.Contains([]string{"slices.Clone", "maps.Clone", "bytes.Clone"}, fn.FullName()) ||
		isBuiltinCall(info, x, "append") && x.Ellipsis.IsValid() && i == len(x.Args)-1
	return copies && !slices.ContainsFunc(elementTypes(info.TypeOf(x.Args[i])), sharesMemory)
}

// holdsMemory reports a type whose values may hold a variable's memory: not the handles every test passes on. An error
// may hold some, which only code that asserts its type reaches (mentioned).
func holdsMemory(t types.Type) bool { return holdsReferences(t) && !isHandle(t) }

// sharesMemory is holdsMemory without an error.
func sharesMemory(t types.Type) bool { return holdsMemory(t) && !isErrorType(t) }

// isHandle reports a type of a package tests hand on to every helper beside any variable, or a pointer to one, or
// reflect's Type, which describes a type and holds no value: no code outside that package writes what it holds.
func isHandle(t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	path := named.Obj().Pkg().Path()
	return path == "context" || path == "regexp" || path == "testing" ||
		path == "reflect" && named.Obj().Name() == "Type" ||
		strings.HasPrefix(path, "github.com/alecthomas/participle/")
}
