package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// testCode is the code a test may run when it does, through which the variables' values are followed.
type testCode struct {
	r      *runReader
	code   []*runCode
	has    map[*runCode]bool
	valued map[string]bool          // the functions the code names other than to call them, by key
	uses   map[string]*following    // how it uses each variable it names, once asked for
	behind map[string][]string      // a variable → those the code names that may refer to its memory, itself among them
	calls  map[token.Pos][]calledAt // a function, by where it is declared → the calls of it, once asked for
	byName map[string][]calledAt    // a method's name → the calls of an interface's method of that name
}

func newTestCode(r *runReader, test string) *testCode {
	tc := &testCode{r: r, code: r.reached(test), has: map[*runCode]bool{}, valued: map[string]bool{},
		uses: map[string]*following{}, behind: map[string][]string{}}
	for _, rc := range tc.code {
		tc.has[rc] = true
		for name := range rc.vars {
			tc.names(name)
		}
		for _, key := range rc.valued {
			tc.valued[key] = true
		}
	}
	return tc
}

// names records that the code names the variable v.
func (tc *testCode) names(v string) {
	if slices.Contains(tc.behind[v], v) {
		return
	}
	for held := range tc.r.holding(v) {
		tc.behind[held] = append(tc.behind[held], v)
	}
}

// written is how the code writes the variable v, itself or through a variable that may refer to its memory; "" when it
// does not.
func (tc *testCode) written(v string) string {
	how := ""
	for _, name := range tc.behind[v] {
		how = first(how, tc.follow(name).writing(v))
	}
	return how
}

// first is the first of two ways in order, "" for none.
func first(a, b string) string {
	if a == "" || b != "" && b < a {
		return b
	}
	return a
}

// follow follows every value of the variable v the code names. Of a variable outside the module, which a test passes on
// as its package means it to be (time.UTC, os.Stdout), only an assignment counts, of it or of memory behind it.
func (tc *testCode) follow(v string) *following {
	if f := tc.uses[v]; f != nil {
		return f
	}
	f := &following{tc: tc, v: v, funcs: tc.r.functionsOf(v), seen: map[holder]bool{}}
	tc.uses[v] = f
	for _, rc := range tc.code {
		for _, id := range rc.vars[v] {
			f.use(rc, tc.r.useOf(rc, id, held{funcs: f.funcs}))
		}
	}
	for len(f.queue) > 0 {
		h := f.queue[0]
		f.queue = f.queue[1:]
		f.hold(h)
	}
	return f
}

// following is one variable's value on its way through the code.
type following struct {
	tc     *testCode
	v      string
	funcs  functionKind // the functions it holds
	seen   map[holder]bool
	queue  []holder
	writes []*valueUse
}

// use takes in one use of the value in rc.
func (f *following) use(rc *runCode, use *valueUse) {
	if f.tc.r.varTypes[f.v] == nil {
		f.useOutside(rc, use)
		return
	}
	if use.runs && f.funcs == keepState {
		f.wrote(rc, &valueUse{how: "runs a function that a call made"})
	}
	if use.how != "" {
		f.wrote(rc, use)
	}
	for _, h := range use.to {
		f.comesTo(h)
	}
}

// useOutside is use for a variable outside the module, of which an assignment counts alone, of it or of what it refers
// to: where rc names it, as a test hands one on only to be used.
func (f *following) useOutside(rc *runCode, use *valueUse) {
	if use.how != "" && use.assigns {
		f.wrote(rc, use)
	}
	for _, h := range use.to {
		if h.rc == rc && h.kind == heldValue {
			f.comesTo(h)
		}
	}
}

// comesTo has the value followed on from next, once, when the test may run the code there.
func (f *following) comesTo(next holder) {
	if !f.seen[next] && f.tc.has[next.rc] {
		f.seen[next] = true
		f.queue = append(f.queue, next)
	}
}

// wrote records a write in rc's code, or a use there that may be one.
func (f *following) wrote(rc *runCode, use *valueUse) {
	wrote := *use
	wrote.how = told(rc, use.how)
	f.writes = append(f.writes, &wrote)
}

// writing is the first way the uses of f's variable write v, which is that variable or one it may refer to; "" for
// none.
func (f *following) writing(v string) string {
	how := ""
	for _, use := range f.writes {
		if !use.whole || v == f.v {
			how = first(how, use.how)
		}
	}
	return how
}

// hold follows the value from the holder h to each use of it.
func (f *following) hold(h holder) {
	again := func(rc *runCode, e ast.Expr) { f.use(rc, f.tc.r.useOf(rc, e, h.held)) }
	switch h.kind {
	case heldValue:
		for _, id := range h.rc.locals[h.at] {
			again(h.rc, id)
		}
		f.returned(h)
	case heldResults:
		f.calls(h, func(rc *runCode, x *ast.CallExpr) { again(rc, x) })
	case heldByFunc:
		f.given(h)
	case heldBehind:
		f.behind(h)
	case heldByArgs:
		f.behindArgs(h)
	}
}

// returned follows the value from the local h when it is one of the named results of its function, or of a function
// literal, whose calls are not known.
func (f *following) returned(h holder) {
	switch isLit, isResult := h.rc.results[h.at]; {
	case isLit:
		f.unsure(h, "returns it from a function literal")
	case isResult:
		f.comesTo(holder{rc: h.rc, kind: heldResults, held: h.held})
	}
}

// calls does do for each call in the code that may run h's function. One it gives as a value may be called anywhere,
// and so may a method that a library calls.
func (f *following) calls(h holder, do func(*runCode, *ast.CallExpr)) {
	fn := h.rc.obj.(*types.Func)
	isValue, how := f.tc.valued[f.tc.r.k.key(fn)], ""
	switch {
	case isValue:
		how = "gives the function " + codeName(fn) + ", which returns it, as a value"
	case fn.Signature().Recv() != nil && slices.Contains(calledMethods, fn.Name()):
		how = "has the method " + codeName(fn) + ", which a library may call"
	}
	if how != "" && h.by != nil {
		f.lost(h)
	} else if how != "" {
		f.unsure(h, how)
	}
	if isValue {
		return
	}
	for _, call := range f.tc.callsOf(fn) {
		do(call.rc, call.x)
	}
}

// callsOf are the calls in the code that may run the module function fn.
func (tc *testCode) callsOf(fn *types.Func) []calledAt {
	if tc.calls == nil {
		tc.calls, tc.byName = map[token.Pos][]calledAt{}, map[string][]calledAt{}
		for _, rc := range tc.code {
			for _, call := range rc.named {
				if isInterfaceMethod(call.fn) {
					tc.byName[call.fn.Name()] = append(tc.byName[call.fn.Name()], call)
				} else {
					tc.calls[call.fn.Origin().Pos()] = append(tc.calls[call.fn.Origin().Pos()], call)
				}
			}
		}
	}
	calls := tc.calls[fn.Pos()]
	for _, call := range tc.byName[fn.Name()] {
		if mayImplement(fn, call.fn) {
			calls = append(slices.Clip(calls), call)
		}
	}
	return calls
}

// unsure records a use in h's code that this check does not understand.
func (f *following) unsure(h holder, how string) { f.use(h.rc, &valueUse{how: how}) }

// given follows the value to the functions the local or the parameter h holds: those the code gives it, and those each
// call of its function does.
func (f *following) given(h holder) {
	giveTo := func(rc *runCode, fn ast.Expr) {
		w := &useWalk{r: f.tc.r, rc: rc, use: &valueUse{}, held: h.held, own: true}
		w.give(fn, fn)
		f.use(rc, w.use)
	}
	f.args(h, func(rc *runCode, fn ast.Expr, _ bool) { giveTo(rc, fn) }, giveTo)
	values, all := h.rc.sources(h.at)
	if !all {
		f.unsure(h, "hands it to the function "+h.rc.locals[h.at][0].Name+", which may be any")
	}
	for _, value := range values {
		giveTo(h.rc, value)
	}
}

// args does do for each argument the calls in the code give h, when it is a parameter of its function, packed when in a
// slice the call makes; or doRecv for what they call the method of, when h is its receiver.
func (f *following) args(h holder, do func(rc *runCode, arg ast.Expr, packed bool), doRecv func(*runCode, ast.Expr)) {
	fn, isFunc := h.rc.obj.(*types.Func)
	if !isFunc || !h.rc.params[h.at] {
		return
	}
	if recv := fn.Signature().Recv(); recv != nil && recv.Pos() == h.at {
		f.calls(h, func(rc *runCode, x *ast.CallExpr) { f.receiver(h, rc, x, do, doRecv) })
		return
	}
	i, isMany := paramAt(fn, h.at)
	f.calls(h, func(rc *runCode, x *ast.CallExpr) {
		args := x.Args[receivers(rc, x):]
		if len(args) == 1 && isTuple(rc.info.TypeOf(args[0])) {
			f.unsure(h, "gives "+codeName(fn)+" the results of "+types.ExprString(args[0]))
			return
		}
		if !isMany {
			args = args[:i+1]
		}
		for _, arg := range args[i:] {
			do(rc, arg, isMany && !x.Ellipsis.IsValid())
		}
	})
}

// paramAt is the index of fn's parameter declared at at, which isMany when it gets a variable number of arguments.
func paramAt(fn *types.Func, at token.Pos) (i int, isMany bool) {
	params := fn.Signature().Params()
	i = slices.IndexFunc(slices.Collect(params.Variables()), func(p *types.Var) bool { return p.Pos() == at })
	return i, fn.Signature().Variadic() && i == params.Len()-1
}

// receiver does do for the receiver that rc's call x gives h's method as its own type is, or doRecv for the value whose
// address it gives.
func (f *following) receiver(h holder, rc *runCode, x *ast.CallExpr, do func(*runCode, ast.Expr, bool),
	doRecv func(*runCode, ast.Expr)) {
	sel, _ := ast.Unparen(x.Fun).(*ast.SelectorExpr)
	recv := h.rc.obj.(*types.Func).Signature().Recv().Type()
	switch {
	case sel == nil || rc.info.Selections[sel] == nil || len(rc.info.Selections[sel].Index()) > 1:
		f.unsure(h, "calls "+types.ExprString(x.Fun)+", a method of an embedded type")
	case rc.info.Selections[sel].Kind() == types.MethodExpr:
		do(rc, x.Args[0], false)
	case isPointer(recv) == isPointer(rc.info.TypeOf(sel.X)), types.IsInterface(rc.info.TypeOf(sel.X)):
		do(rc, sel.X, false)
	case isPointer(recv):
		doRecv(rc, sel.X)
	default:
		f.unsure(h, "calls "+types.ExprString(x.Fun)+" on what a pointer leads to")
	}
}

// sources are the values the code gives its local or parameter declared at at, beside what the calls of the function
// give a parameter; all is false when it may hold another: what code this check does not read gives it, or what the
// calls of a function literal do.
func (rc *runCode) sources(at token.Pos) (values []ast.Expr, all bool) {
	local := rc.info.ObjectOf(rc.locals[at][0])
	byCalls, isParam := rc.params[at]
	isSet := slices.ContainsFunc(rc.locals[at], func(id *ast.Ident) bool { return isAssigned(rc.parents[id], id) })
	if isParam && !isSet && !slices.Contains(addressed(rc.info, rc.body), local) {
		return nil, byCalls
	}
	values, all = givenValues(rc.info, rc.body, local)
	values = slices.DeleteFunc(values, func(v ast.Expr) bool { return rc.info.TypeOf(v) == nil }) // declared with none
	return values, all && (byCalls || !isParam)
}

// holding are the variables whose memory the variable v may refer to: itself, and those its initialiser gives it
// (initial), or the functions that calls (givenByCalls).
func (r *runReader) holding(v string) map[string]bool {
	if held := r.held[v]; held != nil {
		return held
	}
	held := map[string]bool{}
	for queue := []string{v}; len(queue) > 0; queue = queue[1:] {
		if at := queue[0]; !held[at] {
			held[at] = true
			queue = slices.Concat(queue, r.initial[at], r.givenByCalls(at))
		}
	}
	for at := range held {
		if at != v && r.isFixedVar(at) {
			delete(held, at)
		}
	}
	r.held[v] = held
	return held
}

// givenByCalls are the variables the functions that v's initialiser calls read, whose memory v may refer to.
func (r *runReader) givenByCalls(v string) []string {
	var given []string
	for _, fn := range r.makes[v] {
		for _, rc := range r.reached(fn) {
			given = append(given, slices.DeleteFunc(slices.Clone(rc.reads), func(u string) bool {
				return r.varTypes[u] == nil || !holdsMemory(r.varTypes[u]) || !holdsMemory(r.varTypes[v])
			})...)
		}
	}
	return given
}

// allHolding are the variables that of gives of each rc of code, with those whose memory they may refer to (holding).
func (r *runReader) allHolding(code []*runCode, of func(*runCode) []string) map[string]bool {
	all := map[string]bool{}
	for _, rc := range code {
		for _, v := range of(rc) {
			maps.Copy(all, r.holding(v))
		}
	}
	return all
}
