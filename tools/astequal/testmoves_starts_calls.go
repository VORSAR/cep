package main

import (
	"go/ast"
	"go/types"
	"slices"
)

// Code runs some functions by a value: a literal given to a walk, a hook in a field, a library's function in a
// variable. So the functions a value may be are followed back as texts are, and each call of one gives its parameters
// what it is called with.

// placedCall is a call with the code that makes it.
type placedCall struct {
	code reachedCode
	call *ast.CallExpr
}

// functionValue is a function that a value may be: a literal, with the code that holds it, or a declared one.
type functionValue struct {
	code reachedCode
	lit  *ast.FuncLit
	fn   *types.Func
}

// linkedCall is a call of a value, with a function it runs.
type linkedCall struct {
	call *ast.CallExpr
	lit  *ast.FuncLit
	fn   *types.Func
}

// functionsOf are the functions the expression fun of the code may be; all is false when it may be another.
func (r *placeReader) functionsOf(rc reachedCode, fun ast.Expr) (funcs []functionValue, all bool) {
	all = true
	seen := map[startKey]bool{}
	first := textSource{code: rc, expr: calledExpr(ast.Unparen(fun)), result: anyResult}
	for queue := []textSource{first}; len(queue) > 0; queue = queue[1:] {
		s := queue[0]
		if s.expr == nil || seen[emptyKey(s)] {
			continue
		}
		seen[emptyKey(s)] = true
		if lit, isLit := ast.Unparen(s.expr).(*ast.FuncLit); isLit {
			funcs = append(funcs, functionValue{code: s.code, lit: lit})
			continue
		}
		if fn := callee(s.code.info, &ast.CallExpr{Fun: s.expr}); fn != nil {
			funcs = append(funcs, functionValue{fn: fn})
			continue
		}
		next, known := r.sources(s)
		queue, all = append(queue, next...), all && known
	}
	return funcs, all
}

// linkCalls gives the parameters of the functions that run by a value what the calls of the value give them. A library
// that is given a function calls it with what it makes of its other arguments, as a walk does of its root. What one
// call gives may be the function another calls, so the calls are read until none gives more.
func (r *placeReader) linkCalls() {
	linked := map[linkedCall]bool{}
	for before := -1; before != len(linked); {
		before = len(linked)
		for _, d := range r.dynamic {
			if callee(d.code.info, d.call) == nil {
				r.linkValue(linked, d, d.call.Fun, d.call.Args, true)
				continue
			}
			for _, arg := range d.call.Args {
				if _, isFunc := d.code.info.TypeOf(arg).Underlying().(*types.Signature); isFunc {
					r.linkValue(linked, d, arg, otherArgs(d, arg), false)
				}
			}
		}
	}
}

// linkValue links the call d to each function that the value fun may be.
func (r *placeReader) linkValue(linked map[linkedCall]bool, d placedCall, fun ast.Expr, args []ast.Expr, paired bool) {
	funcs, _ := r.functionsOf(d.code, fun)
	for _, fn := range funcs {
		if key := (linkedCall{d.call, fn.lit, fn.fn}); !linked[key] {
			linked[key] = true
			r.link(d, fn, args, paired)
		}
	}
}

// otherArgs are what the call gives a library beside the function arg.
func otherArgs(d placedCall, arg ast.Expr) []ast.Expr {
	others := slices.DeleteFunc(slices.Clone(d.call.Args), func(e ast.Expr) bool { return e == arg })
	if sel, isSel := ast.Unparen(d.call.Fun).(*ast.SelectorExpr); isSel && d.code.info.Selections[sel] != nil {
		others = append(others, sel.X)
	}
	return others
}

// link gives the parameters of fn the values args of the call d: each its own when paired, or each all of them.
func (r *placeReader) link(d placedCall, fn functionValue, args []ast.Expr, paired bool) {
	var params []types.Object
	switch {
	case fn.lit != nil:
		params = fieldObjects(fn.code.info, fn.lit.Type.Params)
	case r.run.inModule(fn.fn):
		for param := range fn.fn.Origin().Signature().Params().Variables() {
			params = append(params, param)
		}
	default:
		r.opensGiven(d, fn.fn, args, paired)
	}
	for i, arg := range args {
		s := givenSource{textSource: textSource{code: d.code, expr: arg, result: anyResult, at: d.call}, named: true}
		for k, param := range params {
			if (!paired || k == min(i, len(params)-1)) && holdsText(d.code.info.TypeOf(arg)) {
				r.gives.add(param.Pos(), s)
			}
		}
	}
}

// opensGiven records the paths that the library's function fn opens when the call d runs it by a value.
func (r *placeReader) opensGiven(d placedCall, fn *types.Func, args []ast.Expr, paired bool) {
	indexes, opens := openedArgs[fn.FullName()]
	if _, takes := takesDirectory[fn.FullName()]; takes {
		indexes, opens = []int{0}, true
	}
	for i, arg := range args {
		if opens && (!paired || indexes == nil || slices.Contains(indexes, i)) {
			r.byValue = append(r.byValue, openedPart{d.code, arg})
		}
	}
}

// openedPart is an expression that the code opens as a path.
type openedPart struct {
	code reachedCode
	expr ast.Expr
}

// yieldSources are what the functions that the range loop of s runs over give its variable: the arguments of their
// calls of the function they are given.
func (r *placeReader) yieldSources(s textSource) (next []textSource, known bool) {
	i := s.result
	s.yields, s.result = false, anyResult
	if call, isCall := ast.Unparen(s.expr).(*ast.CallExpr); isCall {
		if fn := callee(s.code.info, call); fn != nil && !r.run.inModule(fn) {
			return r.librarySources(s, call, fn)
		}
	}
	funcs, known := r.functionsOf(s.code, s.expr)
	for _, fn := range funcs {
		yielded := r.yieldedBy(fn, i)
		for k := range yielded {
			yielded[k].joined, yielded[k].given = s.joined, s.given
		}
		next, known = append(next, yielded...), known && len(yielded) > 0
	}
	return next, known && len(funcs) > 0
}

// yieldedBy are the arguments i of the calls of the function that fn is given.
func (r *placeReader) yieldedBy(fn functionValue, i int) []textSource {
	var next []textSource
	given := r.firstParam(fn)
	for _, d := range r.dynamic {
		yield := namedVar(d.code.info, d.call.Fun)
		if given != nil && yield != nil && yield.Pos() == given.Pos() && i < len(d.call.Args) {
			next = append(next, textSource{code: d.code, expr: d.call.Args[i], result: anyResult, at: d.call})
		}
	}
	return next
}

// firstParam is the first parameter of the function; nil for none, or for a library's.
func (r *placeReader) firstParam(fn functionValue) types.Object {
	if fn.lit != nil {
		if params := fieldObjects(fn.code.info, fn.lit.Type.Params); len(params) > 0 {
			return params[0]
		}
		return nil
	}
	if params := fn.fn.Origin().Signature().Params(); params.Len() > 0 && r.run.inModule(fn.fn) {
		return params.At(0)
	}
	return nil
}
