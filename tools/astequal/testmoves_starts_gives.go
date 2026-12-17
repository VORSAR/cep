package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"slices"
)

// givenSource is a value that some code stores in a variable or a field, or gives a parameter.
type givenSource struct {
	textSource
	isKey   bool // a key that the code stores in the map the variable holds
	through bool // it is stored in what the variable refers to, so in every variable that refers to it
	added   bool // it is joined to the text the variable holds
	later   bool // it is given to a list after another
	named   bool // the variable is a parameter, a field or a package's, which a refusal names
}

// givesIndex are the values the code read gives each variable, field and parameter, by where it is declared.
type givesIndex struct {
	values   map[token.Pos][]givenSource
	refers   map[token.Pos][]token.Pos  // a variable → those that some code makes refer to what it does
	extended map[token.Pos]bool         // those some code joins more text to
	anything map[token.Pos]bool         // those that other code than that read may give a value
	data     map[token.Pos][]textSource // those a library fills, each with what it reads
	outputs  map[token.Pos]bool         // the field Stdout of a command, which the command fills
	env      map[string][]textSource    // a variable of the environment → what the code sets it to
}

// newGivesIndex is an index with no value.
func newGivesIndex() *givesIndex {
	return &givesIndex{values: map[token.Pos][]givenSource{}, refers: map[token.Pos][]token.Pos{},
		extended: map[token.Pos]bool{}, anything: map[token.Pos]bool{}, data: map[token.Pos][]textSource{},
		outputs: map[token.Pos]bool{}, env: map[string][]textSource{}}
}

// of are the values given to obj, those stored through another variable that refers to what it does among them.
func (g *givesIndex) of(obj types.Object) []givenSource {
	given := slices.Clone(g.values[obj.Pos()])
	for _, at := range g.referring(obj)[1:] {
		for _, v := range g.values[at] {
			if v.through {
				given = append(given, v)
			}
		}
	}
	return given
}

// referring are obj and the variables that some code makes refer to what it does.
func (g *givesIndex) referring(obj types.Object) []token.Pos {
	all := []token.Pos{obj.Pos()}
	for i := 0; i < len(all); i++ {
		for _, at := range g.refers[all[i]] {
			if !slices.Contains(all, at) {
				all = append(all, at)
			}
		}
	}
	return all
}

// give records that the code stores the value s in the place target, or in what target refers to.
func (g *givesIndex) give(target ast.Expr, s givenSource) {
	place, key := ast.Unparen(target), ast.Expr(nil)
	for inner := place; inner != nil; {
		place = inner
		switch x := inner.(type) {
		case *ast.IndexExpr:
			inner, key, s.through = ast.Unparen(x.X), x.Index, true
		case *ast.StarExpr:
			inner, s.through = ast.Unparen(x.X), true
		default:
			inner = nil
		}
	}
	id := typeIdent(place)
	if id == nil || id.Name == "_" {
		return
	}
	at := id.Pos() // where a type switch declares its variable
	if obj := s.code.info.ObjectOf(id); obj != nil {
		at = obj.Pos()
		s.named = s.named || !isLocalVar(obj)
		g.outputs[at] = g.outputs[at] || isCmdStdout(obj)
	}
	g.add(at, s)
	if key != nil {
		s.expr, s.isKey, s.result = key, true, anyResult
		g.add(at, s)
	}
}

// add records the value s of the variable declared at the place at.
func (g *givesIndex) add(at token.Pos, s givenSource) {
	g.values[at] = append(g.values[at], s)
	if s.expr == nil || s.isKey {
		return
	}
	value := ast.Unparen(s.expr)
	if address, ok := value.(*ast.UnaryExpr); ok {
		value = ast.Unparen(address.X)
	} else if t := s.code.info.TypeOf(value); t == nil || isTextType(t) {
		return
	}
	if from := namedVar(s.code.info, value); from != nil {
		g.refers[from.Pos()] = append(g.refers[from.Pos()], at)
	}
}

// givesReader records what one code gives.
type givesReader struct {
	*placeReader
	rc reachedCode
}

// value is the value e that the node at gives; nil for none.
func (g givesReader) value(e ast.Expr, at ast.Node) givenSource {
	return givenSource{textSource: textSource{code: g.rc, expr: e, result: anyResult, at: at}}
}

// gather records what the code gives.
func (g givesReader) gather() {
	ast.Inspect(g.rc.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			g.assigned(x, x.Lhs, x.Rhs)
		case *ast.ValueSpec:
			targets := make([]ast.Expr, len(x.Names))
			for i, name := range x.Names {
				targets[i] = name
			}
			g.assigned(x, targets, x.Values)
		case *ast.RangeStmt:
			g.ranged(x)
		case *ast.SendStmt:
			s := g.value(x.Value, x)
			s.through = true
			g.gives.give(x.Chan, s)
		case *ast.CompositeLit:
			givenFields(g.rc.info, x, func(field types.Object, value ast.Expr) {
				s := g.value(value, x)
				s.named = true
				g.gives.add(field.Pos(), s)
			})
		case *ast.CallExpr:
			g.call(x)
		}
		return true
	})
	g.leftOut()
}

// assigned records the values the node at stores in the targets; a variable declared with none is empty.
func (g givesReader) assigned(at ast.Node, targets, values []ast.Expr) {
	assign, isAssign := at.(*ast.AssignStmt)
	for i, target := range targets {
		s := g.value(nil, at)
		switch {
		case len(values) == len(targets):
			s.expr = values[i]
		case len(values) == 1:
			s.expr, s.result = values[0], i
		case !holdsText(g.rc.info.TypeOf(target)) || len(slices.Collect(fieldsOf(g.rc.info.TypeOf(target)))) > 0:
			continue
		}
		if sw, isSwitch := s.expr.(*ast.TypeAssertExpr); isSwitch {
			s.expr = sw.X
		}
		if obj := namedVar(g.rc.info, target); isAssign && assign.Tok == token.ADD_ASSIGN && obj != nil {
			s.added, g.gives.extended[obj.Pos()] = true, true
		}
		g.gives.give(target, s)
	}
}

// ranged records the keys and the values of what the loop runs over, or what the function it runs over gives it.
func (g givesReader) ranged(x *ast.RangeStmt) {
	key, value := g.value(x.X, x), g.value(x.X, x)
	switch g.rc.info.TypeOf(x.X).Underlying().(type) {
	case *types.Signature:
		key.yields, key.result = true, 0
		value.yields, value.result = true, 1
	case *types.Map:
		key.keys = true
	case *types.Chan:
	default: // its keys are numbers
		key.expr = nil
	}
	if x.Key != nil && key.expr != nil {
		g.gives.give(x.Key, key)
	}
	if x.Value != nil {
		g.gives.give(x.Value, value)
	}
}

// call records the arguments a call gives the functions of the module it names, what it may make a library fill, and,
// for the functions it does not name, the call itself (linkCalls).
func (g givesReader) call(x *ast.CallExpr) {
	fun := g.rc.info.Types[ast.Unparen(x.Fun)]
	fn := callee(g.rc.info, x)
	switch {
	case isBuiltinCall(g.rc.info, x, "copy"):
		s := g.value(x.Args[1], x)
		s.through = true
		g.gives.give(x.Args[0], s)
	case fun.IsType(), fun.IsBuiltin():
	case fn == nil:
		g.dynamic = append(g.dynamic, placedCall{g.rc, x})
	case g.run.inModule(fn):
		g.params(fn, x)
	default:
		g.dynamic = append(g.dynamic, placedCall{g.rc, x})
		g.libraryCall(x, fn)
	}
}

// params gives the parameters and the receiver of each function of the module that the call of fn may run what the
// call gives them.
func (g givesReader) params(fn *types.Func, call *ast.CallExpr) {
	for _, m := range g.run.mayRun(fn) {
		g.paramsOf(m.(*types.Func), call)
	}
}

// paramsOf is params for the one function fn.
func (g givesReader) paramsOf(fn *types.Func, call *ast.CallExpr) {
	s := g.value(nil, call)
	s.named = true
	params := fn.Signature().Params()
	if len(call.Args) == 1 && params.Len() > 1 { // f(g())
		s.expr = call.Args[0]
		for i := range params.Len() {
			s.result = i
			g.gives.add(params.At(i).Pos(), s)
		}
	} else if params.Len() > 0 {
		for i, arg := range call.Args {
			s.expr, s.later = arg, i >= params.Len()
			g.gives.add(paramOf(fn, i).Pos(), s)
		}
	}
	if sel, isSel := calledExpr(ast.Unparen(call.Fun)).(*ast.SelectorExpr); isSel && fn.Signature().Recv() != nil {
		s.expr, s.result, s.later = sel.X, anyResult, false
		g.gives.add(fn.Signature().Recv().Pos(), s)
	}
}

// leftOut records the fields of text that the code leaves out of a struct it makes. A struct returned beside an error,
// or one a library fills, is none.
func (g givesReader) leftOut() {
	assigned := assignedVars(g.rc.info, g.rc.body)
	info := g.rc.info
	ast.Inspect(g.rc.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if isBuiltinCall(info, x, "new") {
				g.leave(info.TypeOf(x.Args[0]), nil, assigned)
			}
		case *ast.ValueSpec:
			if g.isLeftZero(x) {
				g.leave(info.TypeOf(x.Type), nil, assigned)
			}
		case *ast.CompositeLit:
			if !g.isFailed(x) {
				g.leave(info.TypeOf(x), givenFields(info, x, func(types.Object, ast.Expr) {}), assigned)
			}
		}
		return true
	})
}

// leave records the fields of text of the struct t that are neither set nor assigned.
func (g givesReader) leave(t types.Type, set map[string]bool, assigned map[token.Pos]bool) {
	for field := range fieldsOf(t) {
		if isTextType(field.Type()) && !set[field.Name()] && !assigned[field.Pos()] {
			s := g.value(nil, g.rc.by)
			s.named = true
			g.gives.add(field.Pos(), s)
		}
	}
}

// isLeftZero reports a declaration of a variable with no value, which no library fills.
func (g givesReader) isLeftZero(x *ast.ValueSpec) bool {
	return len(x.Values) == 0 && x.Type != nil && len(g.gives.data[x.Names[0].Pos()]) == 0
}

// isFailed reports an empty struct returned beside an error or a false, which the function's caller does not use.
func (g givesReader) isFailed(lit *ast.CompositeLit) bool {
	ret, isReturn := g.rc.parents[lit].(*ast.ReturnStmt)
	return isReturn && len(lit.Elts) == 0 && besideFailure(g.rc.info, ret)
}

// assignedVars are the fields and package-level variables the node assigns, by place.
func assignedVars(info *types.Info, node ast.Node) map[token.Pos]bool {
	assigned := map[token.Pos]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		for _, target := range allTargets(n) {
			if target == nil {
				continue
			}
			if v := namedVar(info, target); v != nil && !isLocalVar(v) {
				assigned[v.Pos()] = true
			}
		}
		return true
	})
	return assigned
}

// givenFields tells give the fields that the literal of a struct sets, and returns their names.
func givenFields(info *types.Info, lit *ast.CompositeLit, give func(types.Object, ast.Expr)) map[string]bool {
	set := map[string]bool{}
	fields := slices.Collect(fieldsOf(info.TypeOf(lit)))
	for i, e := range lit.Elts {
		kv, isPair := e.(*ast.KeyValueExpr)
		switch {
		case len(fields) == 0:
		case !isPair:
			set[fields[i].Name()] = true
			give(fields[i], e)
		default:
			if field := info.Uses[typeIdent(kv.Key)]; field != nil {
				set[field.Name()] = true
				give(field, kv.Value)
			}
		}
	}
	return set
}

// fieldsOf are the fields of the struct t is, or points to; none for another type.
func fieldsOf(t types.Type) iter.Seq[*types.Var] {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	if st, ok := t.Underlying().(*types.Struct); ok {
		return st.Fields()
	}
	return func(func(*types.Var) bool) {}
}
