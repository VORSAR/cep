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
	valued map[string]bool       // the functions the code names other than to call them, by key
	uses   map[string]*following // how it uses each variable it names, once asked for
	behind map[string][]string   // a variable → those the code names that may refer to its memory, itself among them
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
	f := &following{tc: tc, v: v, seen: map[step]bool{}}
	tc.uses[v] = f
	for _, rc := range tc.code {
		for _, id := range rc.vars[v] {
			f.use(rc, tc.r.useOf(rc, id, ""), false)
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
	seen   map[step]bool
	queue  []step
	writes []*valueUse
}

// step is a holder the value comes to; byTest, through the code of a test file.
type step struct {
	holder
	byTest bool
}

// use takes in one use of the value in rc, to which it came byTest or not. A use that is not understood is left to
// production code when the value never was in a test's hands: what that code is seen to write is all that counts.
func (f *following) use(rc *runCode, use *valueUse, byTest bool) {
	if f.tc.r.varTypes[f.v] == nil {
		f.useOutside(rc, use)
		return
	}
	byTest = byTest || rc.isTest
	if use.runs && byTest && f.tc.r.madeByCall[f.v] {
		f.wrote(rc, &valueUse{how: "runs a function that a call made"})
	}
	if use.how != "" && (byTest || !use.unsure) {
		f.wrote(rc, use)
	}
	for _, h := range use.to {
		f.comesTo(step{h, byTest})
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
			f.comesTo(step{holder: h})
		}
	}
}

// comesTo has the value followed on from next, once, when the test may run the code there.
func (f *following) comesTo(next step) {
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
func (f *following) hold(h step) {
	again := func(rc *runCode, e ast.Expr) { f.use(rc, f.tc.r.useOf(rc, e, h.part), h.byTest) }
	switch h.kind {
	case heldValue:
		for _, id := range h.rc.locals[h.at] {
			again(h.rc, id)
		}
	case heldResults:
		f.calls(h, func(rc *runCode, x *ast.CallExpr) { again(rc, x) })
	case heldByFunc:
		f.given(h)
	}
}

// calls does do for each call in the code that may run h's function. One it gives as a value may be called anywhere.
func (f *following) calls(h step, do func(*runCode, *ast.CallExpr)) {
	fn := h.rc.obj.(*types.Func)
	if f.tc.valued[f.tc.r.k.key(fn)] {
		f.unsure(h, "gives the function "+codeName(fn)+", which returns it, as a value")
		return
	}
	for _, from := range f.tc.code {
		for _, x := range from.calls {
			if called := callee(from.info, x); called != nil && (called.Origin().Pos() == fn.Pos() ||
				isInterfaceMethod(called) && mayImplement(fn, called)) {
				do(from, x)
			}
		}
	}
}

// unsure is use of a use that is not understood.
func (f *following) unsure(h step, how string) {
	f.use(h.rc, &valueUse{how: how, unsure: true}, h.byTest)
}

// given follows the value to the functions the local or the parameter h holds: those the code gives it, and those each
// call of its function does.
func (f *following) given(h step) {
	giveTo := func(rc *runCode, fn ast.Expr) {
		w := &useWalk{r: f.tc.r, rc: rc, use: &valueUse{}}
		w.give(fn, fn)
		f.use(rc, w.use, h.byTest)
	}
	f.args(h, giveTo)
	values, all := h.rc.sources(h.at)
	if !all {
		f.unsure(h, "hands it to the function "+h.rc.locals[h.at][0].Name+", which may be any")
	}
	for _, value := range values {
		giveTo(h.rc, value)
	}
}

// args does do for each argument the calls in the code give h, when it is a parameter of its function.
func (f *following) args(h step, do func(*runCode, ast.Expr)) {
	fn, isFunc := h.rc.obj.(*types.Func)
	if !isFunc {
		return
	}
	params := fn.Signature().Params()
	for i := range params.Len() {
		if params.At(i).Pos() != h.at {
			continue
		}
		f.calls(h, func(rc *runCode, x *ast.CallExpr) {
			args := x.Args[receivers(rc, x):]
			if len(args) == 1 && isTuple(rc.info.TypeOf(args[0])) {
				f.unsure(h, "gives "+codeName(fn)+" the results of "+types.ExprString(args[0]))
			}
			for j := i; j < len(args) && (j == i || fn.Signature().Variadic() && i == params.Len()-1); j++ {
				do(rc, args[j])
			}
		})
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
