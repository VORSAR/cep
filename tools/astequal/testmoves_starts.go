package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
)

// The start of a path decides which file it names: one that starts at the root, or in a temporary directory, names the
// same file from every package, and any other names a file of the package whose test runs. So what a path starts with
// is followed back, through the variables, fields, lists and functions of the code the moved declarations run, to the
// texts it may be. A start this check cannot follow to one is not known, which refuses the move: it is never passed
// over.

// textSource is a value whose texts are followed back: those of expr, or the empty text of a variable left without a
// value when expr is nil.
type textSource struct {
	code   reachedCode
	expr   ast.Expr
	result int  // which of the results of the call expr is, when the code takes one of several; anyResult otherwise
	keys   bool // the keys of the map expr is, not its values
	yields bool // what the function expr is gives a range loop, the variable result of it
	first  bool // the first text of the list expr is, where the code joins all of them
	joined bool // more of the path follows the text
	given  types.Object
	at     ast.Node // what leaves given empty
}

// anyResult is the result of a textSource that is its expression's one value.
const anyResult = -1

// as is the source with another expression of the same code, whose value holds the texts.
func (s textSource) as(e ast.Expr) []textSource {
	s.expr, s.result, s.yields = e, anyResult, false
	return []textSource{s}
}

// startKey is a source already judged for the path opens.
type startKey struct {
	opens, expr                 ast.Expr
	at                          ast.Node
	result                      int
	keys, joined, yields, first bool
}

// start judges what the path opens, which the code at opens, starts with: s and all it may come from.
func (r *placeReader) start(at reachedCode, opens ast.Expr, s textSource) {
	key := startKey{opens, s.expr, s.at, s.result, s.keys, s.joined, s.yields, s.first}
	if r.starts[key] {
		return
	}
	r.starts[key] = true
	if s.expr == nil {
		r.startText(at, opens, s, "")
		return
	}
	if text, isConst := constantText(s.code.info, s.expr); isConst {
		r.startText(at, opens, s, text)
		return
	}
	next, known := r.sources(s)
	if !known && s.code.moved {
		next = append(next, givenTexts(s)...)
	} else if !known {
		r.sayStart(at, opens, s, unknownStart(s))
	}
	for _, n := range next {
		r.start(at, opens, n)
	}
}

// unknownStart says how code opens a path that starts with s, which this check cannot follow.
func unknownStart(s textSource) string {
	if call, isCall := ast.Unparen(s.expr).(*ast.CallExpr); isCall {
		if fn := callee(s.code.info, call); fn != nil && variableReaders[fn.FullName()] {
			return "starts a path with a variable of the environment"
		}
	}
	return "opens a path whose start is not known to be the same from every package"
}

// sayStart records how the code at opens a path that starts with s, which production code gives.
func (r *placeReader) sayStart(at reachedCode, opens ast.Expr, s textSource, how string) {
	if at.moved {
		r.uses[at.by][how+", which production code gives it ("+positionOf(r.run.c, s.place().Pos())+")"] = true
		return
	}
	r.say(at, how, opens)
}

// startText is start for the text itself. A relative one names a file of the code's own directory, and so does an empty
// one before another part. The moved code's own text is compared by its shape (pathForm), but for an empty one.
func (r *placeReader) startText(at reachedCode, opens ast.Expr, s textSource, text string) {
	switch {
	case path.IsAbs(text), text == "" && !s.joined:
	case s.code.moved && text != "":
	case s.code.moved && s.given != nil:
		r.uses[s.code.by]["leaves "+s.given.Name()+" empty, with which production code starts a path ("+
			positionOf(r.run.c, s.place().Pos())+")"] = true
	case !s.code.moved:
		r.sayStart(at, opens, s, "opens a relative name")
	}
}

// place is the node that gives the source's text.
func (s textSource) place() ast.Node {
	if s.expr == nil {
		return s.at
	}
	return s.expr
}

// givenTexts are the arguments of the call s is: what a function this check does not know makes a text of.
func givenTexts(s textSource) []textSource {
	var next []textSource
	s.given = nil
	if call, isCall := ast.Unparen(s.expr).(*ast.CallExpr); isCall {
		for _, arg := range call.Args {
			next = append(next, s.as(arg)...)
		}
		if sel, isSel := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSel && s.code.info.Selections[sel] != nil {
			next = append(next, s.as(sel.X)...)
		}
	}
	return next
}

// sources are the values that the texts of s may come from, in one step; known is false when they may come from
// elsewhere too.
func (r *placeReader) sources(s textSource) (next []textSource, known bool) {
	if s.yields {
		return r.yieldSources(s)
	}
	switch x := ast.Unparen(s.expr).(type) {
	case *ast.Ident, *ast.SelectorExpr:
		return r.variableSources(s)
	case *ast.BinaryExpr:
		return sumSources(s, x)
	case *ast.CompositeLit:
		return elementSources(s, x), true
	case *ast.CallExpr:
		return r.callSources(s, x)
	case *ast.FuncLit:
		return nil, true
	}
	return partSources(s)
}

// partSources are the sources of a part of a value, or of what it refers to: the value's.
func partSources(s textSource) (next []textSource, known bool) {
	switch x := ast.Unparen(s.expr).(type) {
	case *ast.IndexExpr:
		return elementOf(s, x), true
	case *ast.SliceExpr:
		return s.as(x.X), x.Low == nil || isZero(s.code.info, x.Low) || isListOfTexts(s.code.info.TypeOf(x.X))
	case *ast.StarExpr:
		return s.as(x.X), true
	case *ast.TypeAssertExpr:
		return s.as(x.X), true
	case *ast.UnaryExpr:
		return s.as(x.X), true
	}
	return nil, false
}

// elementOf are the sources of an element of a list or a map. A key the map lacks gives an empty text, and only
// v, ok := m[k] says so.
func elementOf(s textSource, x *ast.IndexExpr) []textSource {
	next := s.as(x.X)
	if _, isMap := s.code.info.TypeOf(x.X).Underlying().(*types.Map); isMap && s.result == anyResult {
		missing := s.as(nil)[0]
		missing.at = x
		next = append(next, missing)
	}
	return next
}

// isZero reports the constant 0.
func isZero(info *types.Info, e ast.Expr) bool {
	v := info.Types[e].Value
	return v != nil && v.ExactString() == "0"
}

// sumSources are the sources of the start of the sum x: its left, or its right when the left is empty.
func sumSources(s textSource, x *ast.BinaryExpr) (next []textSource, known bool) {
	if text, isConst := constantText(s.code.info, x.X); isConst && text == "" {
		return s.as(x.Y), true
	}
	s.joined = true
	return s.as(x.X), x.Op == token.ADD
}

// elementSources are the elements of a list or a map the literal makes, or the map's keys. A struct's are its fields'.
func elementSources(s textSource, lit *ast.CompositeLit) []textSource {
	var next []textSource
	for i, e := range lit.Elts {
		if s.first && i > 0 {
			break
		}
		if kv, isPair := e.(*ast.KeyValueExpr); isPair {
			e = kv.Value
			if s.keys {
				e = kv.Key
			}
		}
		next = append(next, s.as(e)...)
	}
	return next
}

// variableSources are what the code gives the variable or field s names. A text it is given only where it is empty, as
// a default is, is none of them when it never is.
func (r *placeReader) variableSources(s textSource) (next []textSource, known bool) {
	if s.code.info.Types[s.expr].IsNil() {
		return nil, true
	}
	obj := namedVar(s.code.info, s.expr)
	if obj == nil {
		_, isFunc := s.code.info.ObjectOf(typeIdent(s.expr)).(*types.Func)
		return nil, isFunc
	}
	gives := r.gives.of(obj)
	for _, g := range gives {
		if g.isAsked(s) && (!g.added || r.leavesEmpty(gives)) && r.mayRunAt(g.code, g.at) {
			next = append(next, g.source(s, obj, r.gives.extended[obj.Pos()]))
		}
	}
	return next, r.knowsAll(obj, len(gives))
}

// isAsked reports a value that s asks for: none of the keys when it asks for the values, and the first of a list alone
// when it asks for that.
func (g givenSource) isAsked(s textSource) bool {
	return (!g.isKey || s.keys) && (!g.later || !s.first)
}

// source is the value as a source of s, which names the variable obj; more text may follow what an extended one holds.
func (g givenSource) source(s textSource, obj types.Object, extended bool) textSource {
	n := g.textSource
	n.keys = n.keys || s.keys && !g.isKey
	n.first, n.joined, n.given = s.first, s.joined || extended, s.given
	if g.named {
		n.given = obj
	}
	return n
}

// knowsAll reports whether the values this check found, as many as given, are all that obj may hold. The parameters
// of a function that no code calls hold none.
func (r *placeReader) knowsAll(obj types.Object, given int) bool {
	data := r.gives.data[obj.Pos()]
	if r.gives.anything[obj.Pos()] || len(data) > 0 && !r.arePrinted(data) {
		return false
	}
	return given > 0 || len(data) > 0 || r.params[obj.Pos()]
}

// callSources are the sources of the result of a call: what a function of the module returns, and the text that a
// function of a library makes its own start with.
func (r *placeReader) callSources(s textSource, call *ast.CallExpr) (next []textSource, known bool) {
	info := s.code.info
	fun := info.Types[ast.Unparen(call.Fun)]
	switch {
	case fun.IsType():
		return s.as(call.Args[0]), holdsText(info.TypeOf(call.Args[0]))
	case isBuiltinCall(info, call, "append") && s.first:
		return r.firstOfList(s, call), true
	case isBuiltinCall(info, call, "append", "min", "max"):
		for _, arg := range call.Args {
			next = append(next, s.as(arg)...)
		}
		return next, true
	case fun.IsBuiltin():
		return nil, true
	}
	known = true
	funcs, all := r.functionsOf(s.code, call.Fun)
	for _, fn := range funcs {
		results, ok := r.resultSources(s, call, fn)
		next, known = append(next, results...), known && ok
	}
	return next, known && all
}

// resultSources are the sources of what the call gives when it runs fn.
func (r *placeReader) resultSources(s textSource, call *ast.CallExpr, fn functionValue) (
	next []textSource, known bool) {
	switch {
	case fn.lit != nil:
		return r.returnSources(s, fn.code, fn.lit.Type, fn.lit.Body), true
	case !r.run.inModule(fn.fn):
		return r.librarySources(s, call, fn.fn)
	}
	known = true
	for _, m := range r.run.mayRun(fn.fn) {
		fd, isDecl := declNodeOf(r.run.c, m).(*ast.FuncDecl)
		if !isDecl || fd.Body == nil {
			known = false
			continue
		}
		next = append(next, r.returnSources(s, r.codeAt(fd, s.code), fd.Type, fd.Body)...)
		known = known && r.run.codeOf(r.run.k.key(m)) != nil
	}
	return next, known && len(r.run.mayRun(fn.fn)) > 0
}

// returnSources are what the function code holds, of the type and body given, returns as the result s asks for.
func (r *placeReader) returnSources(s textSource, code reachedCode, ft *ast.FuncType,
	body *ast.BlockStmt) []textSource {
	s.code = code
	i, names := max(s.result, 0), resultNames(ft)
	var next []textSource
	if i < len(names) {
		next = s.as(names[i])
	}
	inspectOutsideLiterals(body, func(n ast.Node) {
		ret, isReturn := n.(*ast.ReturnStmt)
		switch {
		case !isReturn || len(ret.Results) == 0 || !r.mayRunAt(code, ret):
		case i >= len(ret.Results): // return f()
			one := s.as(ret.Results[0])
			one[0].result = i
			next = append(next, one...)
		case !isFailure(code.info, ret, i):
			next = append(next, s.as(ret.Results[i])...)
		}
	})
	return next
}

// isFailure reports a return of no text beside an error or a false: its caller has no path to open.
func isFailure(info *types.Info, ret *ast.ReturnStmt, i int) bool {
	text, isConst := constantText(info, ret.Results[i])
	return isConst && text == "" && besideFailure(info, ret)
}

// besideFailure reports a return of an error or a false.
func besideFailure(info *types.Info, ret *ast.ReturnStmt) bool {
	return slices.ContainsFunc(ret.Results, func(e ast.Expr) bool {
		tv := info.Types[e]
		return tv.Value != nil && tv.Value.ExactString() == "false" ||
			!tv.IsNil() && types.AssignableTo(tv.Type, types.Universe.Lookup("error").Type())
	})
}
