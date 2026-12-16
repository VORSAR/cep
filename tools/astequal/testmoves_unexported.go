package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// An unexported name belongs to its package: check in p and check in q are two names. So an interface with an
// unexported method, and an unnamed struct with an unexported field, is one type in the package a test leaves and
// another in the one it joins, though its tokens are the same. Both packages compile, and an assertion that held in one
// fails in the other, with the check it guards.

// unexportedNameRefusals refuse each moved or copied declaration of m that goes to another package and whose meaning
// unexported names decide: it writes an interface with an unexported method, it lets an unnamed struct with an
// unexported field be seen (shownStructs), or it is a type with an unexported method that an interface of either
// package asks for.
func unexportedNameRefusals(bc, ac *typeCheckedSide, before, after side, m *renameMap) []string {
	var refused []string
	for i, mv := range m.moves {
		for _, p := range resolvedMovePairs(bc, ac, i, mv) {
			if p.before == nil || p.after == nil || p.before.Pkg().Path() == p.after.Pkg().Path() {
				continue
			}
			lines := unexportedNameUses(bc, declNodeOf(bc, p.before))
			if isTypeName(p.before) {
				from, to := mustTestObject(p.path), mustTestObject(p.afterPath)
				lines = slices.Concat(lines, askedMethods(bc, p.before, from, before),
					askedMethods(bc, p.before, to, after))
			}
			refused = append(refused, labelled(p.at+" "+p.path+" ", lines)...)
		}
	}
	return refused
}

// unexportedNameUses are, in words, the uses of the declaration node of c that an unexported name decides: each
// interface it writes with an unexported method, and each place where it shows an unnamed struct with an unexported
// field. Sorted, each once.
func unexportedNameUses(c *typeCheckedSide, node ast.Node) []string {
	var lines []string
	ast.Inspect(node, func(n ast.Node) bool {
		it, ok := n.(*ast.InterfaceType)
		if !ok {
			return true
		}
		for _, field := range it.Methods.List {
			for _, name := range field.Names {
				if !name.IsExported() {
					lines = append(lines, fmt.Sprintf("writes an interface with the method %s (%s), which is another method in "+
						"another package", name.Name, positionOf(c, name.Pos())))
				}
			}
		}
		return true
	})
	s := shownStructs{c: c, info: c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)}
	ast.Inspect(node, func(n ast.Node) bool {
		s.visit(n)
		return true
	})
	lines = append(lines, s.lines...)
	slices.Sort(lines)
	return slices.Compact(lines)
}

// askedMethods are, in words, the unexported methods test files give the type obj of c that an interface written in the
// package of typ lists, at the side s and in whatever build: code of that package that is handed a value of the type
// finds the method when the type is of the package, and not when it is of another.
func askedMethods(c *typeCheckedSide, obj types.Object, typ testObject, s side) []string {
	asked := interfacesOf(typ, s)
	var lines []string
	t := obj.Type()
	if !types.IsInterface(t) {
		t = types.NewPointer(t)
	}
	for selection := range types.NewMethodSet(t).Methods() {
		method := selection.Obj()
		if file := asked[method.Name()]; file != "" && !method.Exported() && isTestFileObject(c, method) {
			lines = append(lines, fmt.Sprintf("has the method %s, which an interface of %s (%s) asks for", method.Name(),
				typ.place(), file))
		}
	}
	return lines
}

// interfacesOf are the methods the interfaces of typ's package list, each with the first file that does.
func interfacesOf(typ testObject, s side) map[string]string {
	asked := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		if path.Dir(name) != typ.dir || !strings.HasSuffix(name, ".go") {
			continue
		}
		f, _, err := parse(name, s.files[name])
		if err != nil || f.Name.Name != typ.pkg {
			continue
		}
		listed := map[string]bool{}
		addInterfaceMethods(listed, f)
		for method := range listed {
			if asked[method] == "" {
				asked[method] = name
			}
		}
	}
	return asked
}

// shownStructs finds where a declaration lets the type of an unnamed struct with an unexported field be seen. Go
// compares types only where an interface holds a value: in an assertion, a type switch, a comparison or reflection. So
// the type is seen where a value of it becomes an interface's, where an assertion or a case names it, and where it is a
// type argument, whose generic code may do either. Anywhere else, as in a table a test ranges over, the compiler alone
// compares the type, and it does so in the destination as it did in the source.
type shownStructs struct {
	c     *typeCheckedSide
	info  *types.Info
	lines []string
}

// visit reads what one node itself shows.
func (s *shownStructs) visit(n ast.Node) {
	s.types(n)
	s.values(n)
	s.statement(n)
	s.operator(n)
}

// types reads a node that names a type an interface's value may be compared with: an assertion's, a case's, a type
// argument.
func (s *shownStructs) types(n ast.Node) {
	switch n := n.(type) {
	case *ast.Ident:
		s.generic(n, n)
	case *ast.SelectorExpr:
		s.generic(n, n.Sel)
	case *ast.IndexExpr:
		s.typeArguments([]ast.Expr{n.Index})
	case *ast.IndexListExpr:
		s.typeArguments(n.Indices)
	case *ast.TypeAssertExpr:
		if n.Type != nil {
			s.show(n.Type, s.info.TypeOf(n.Type))
		}
	case *ast.TypeSwitchStmt:
		for _, e := range casesOf(n.Body) {
			s.show(e, s.info.TypeOf(e))
		}
	}
}

// casesOf are the expressions of a switch's cases.
func casesOf(body *ast.BlockStmt) []ast.Expr {
	var cases []ast.Expr
	for _, clause := range body.List {
		cases = append(cases, clause.(*ast.CaseClause).List...)
	}
	return cases
}

// values reads a function's results, a call's arguments and a literal's elements.
func (s *shownStructs) values(n ast.Node) {
	switch n := n.(type) {
	case *ast.FuncDecl:
		s.results(n.Body, s.info.Defs[n.Name].Type())
	case *ast.FuncLit:
		s.results(n.Body, s.info.TypeOf(n))
	case *ast.CallExpr:
		s.call(n)
	case *ast.CompositeLit:
		s.elements(n)
	}
}

// statement reads a statement or a declaration that gives a value another place: an assignment, a variable's
// declaration, a range over its own variables, a send.
func (s *shownStructs) statement(n ast.Node) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		s.store(n.Rhs, s.typesOf(n.Lhs))
	case *ast.ValueSpec:
		if n.Type != nil && len(n.Values) > 0 {
			s.store(n.Values, slices.Repeat([]types.Type{s.info.TypeOf(n.Type)}, len(n.Names)))
		}
	case *ast.RangeStmt:
		for _, target := range []ast.Expr{n.Key, n.Value} {
			if target != nil {
				s.convert(n.X, s.info.TypeOf(n.X), s.info.TypeOf(target))
			}
		}
	case *ast.SendStmt:
		if ch, ok := s.info.TypeOf(n.Chan).Underlying().(*types.Chan); ok {
			s.convert(n.Value, s.info.TypeOf(n.Value), ch.Elem())
		}
	}
}

// operator reads what compares two values: a map's key, a comparison, a switch's cases.
func (s *shownStructs) operator(n ast.Node) {
	switch n := n.(type) {
	case *ast.IndexExpr:
		if m, ok := s.info.TypeOf(n.X).Underlying().(*types.Map); ok {
			s.convert(n.Index, s.info.TypeOf(n.Index), m.Key())
		}
	case *ast.BinaryExpr:
		s.compare(n.X, n.Y)
	case *ast.SwitchStmt:
		if n.Tag == nil {
			return
		}
		for _, e := range casesOf(n.Body) {
			s.compare(n.Tag, e)
		}
	}
}

// generic reads a use of a generic function, whose type is the one its inferred type arguments give it.
func (s *shownStructs) generic(e ast.Expr, name *ast.Ident) {
	if fn, ok := s.info.Uses[name].(*types.Func); ok && fn.Signature().TypeParams().Len() > 0 {
		s.show(e, s.info.Types[e].Type)
	}
}

// typeArguments reads the operands of an index that are types: the type arguments written for a generic type or
// function.
func (s *shownStructs) typeArguments(operands []ast.Expr) {
	for _, e := range operands {
		if s.info.Types[e].IsType() {
			s.show(e, s.info.TypeOf(e))
		}
	}
}

// show adds a line when t is made of an unnamed struct with an unexported field.
func (s *shownStructs) show(at ast.Node, t types.Type) {
	if f := s.hiddenField(t, map[types.Type]bool{}); f != nil {
		s.lines = append(s.lines, fmt.Sprintf("lets a struct type with the field %s be seen (%s), which is another type in "+
			"another package", f.Name(), positionOf(s.c, at.Pos())))
	}
}

// hiddenField is the first unexported field of an unnamed struct that t is made of; nil when there is none. The parts
// of a type a test file declares count, since reflection reads them from a value of it; any other named type is the
// same wherever the code stands.
func (s *shownStructs) hiddenField(t types.Type, seen map[types.Type]bool) *types.Var {
	if t == nil || seen[t] {
		return nil
	}
	seen[t] = true
	parts := innerTypes(t)
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		parts = slices.Collect(t.TypeArgs().Types())
		if isTestFileObject(s.c, t.Obj()) {
			parts = append(parts, innerTypes(t.Underlying())...)
		}
	case *types.Struct:
		for f := range t.Fields() {
			if !f.Exported() {
				return f
			}
		}
	}
	for _, part := range parts {
		if f := s.hiddenField(part, seen); f != nil {
			return f
		}
	}
	return nil
}

// convert reads a value of the type from that goes to a place of the type to.
func (s *shownStructs) convert(at ast.Node, from, to types.Type) {
	if to != nil && types.IsInterface(to) {
		s.show(at, from)
	}
}

// compare reads a comparison: the operand that is no interface becomes one when the other is.
func (s *shownStructs) compare(x, y ast.Expr) {
	s.convert(x, s.info.TypeOf(x), s.info.TypeOf(y))
	s.convert(y, s.info.TypeOf(y), s.info.TypeOf(x))
}

// store reads values that go to places, one each or all from one call.
func (s *shownStructs) store(values []ast.Expr, places []types.Type) {
	if len(values) == 1 {
		if results, ok := s.info.TypeOf(values[0]).(*types.Tuple); ok {
			for i := range min(results.Len(), len(places)) {
				s.convert(values[0], results.At(i).Type(), places[i])
			}
			return
		}
	}
	for i := range min(len(values), len(places)) {
		s.convert(values[i], s.info.TypeOf(values[i]), places[i])
	}
}

// typesOf are the types of es, nil for the blank identifier.
func (s *shownStructs) typesOf(es []ast.Expr) []types.Type {
	ts := make([]types.Type, len(es))
	for i, e := range es {
		ts[i] = s.info.TypeOf(e)
	}
	return ts
}

// call reads a call's arguments, or a conversion's operand.
func (s *shownStructs) call(call *ast.CallExpr) {
	fun := s.info.Types[call.Fun]
	if fun.IsType() {
		s.store(call.Args, []types.Type{fun.Type})
		return
	}
	sig, ok := fun.Type.(*types.Signature)
	if !ok {
		if fun.Type == nil {
			return
		}
		if sig, ok = fun.Type.Underlying().(*types.Signature); !ok {
			return
		}
	}
	places := s.variableTypes(sig.Params())
	if slice, isSlice := lastOf(places).(*types.Slice); sig.Variadic() && isSlice && !call.Ellipsis.IsValid() {
		// f(g()) passes every result of g: no call passes more values than its arguments or g's results.
		extra := len(call.Args)
		if len(call.Args) == 1 {
			if results, isTuple := s.info.TypeOf(call.Args[0]).(*types.Tuple); isTuple {
				extra = results.Len()
			}
		}
		places = append(places[:len(places)-1], slices.Repeat([]types.Type{slice.Elem()}, extra)...)
	}
	s.store(call.Args, places)
}

// lastOf is the last of ts; nil for none.
func lastOf(ts []types.Type) types.Type {
	if len(ts) == 0 {
		return nil
	}
	return ts[len(ts)-1]
}

// variableTypes are the types of a signature's parameters or results.
func (s *shownStructs) variableTypes(vars *types.Tuple) []types.Type {
	ts := make([]types.Type, 0, vars.Len())
	for v := range vars.Variables() {
		ts = append(ts, v.Type())
	}
	return ts
}

// results reads the return statements of a function's own body, those of the functions written in it left to them.
func (s *shownStructs) results(body *ast.BlockStmt, fn types.Type) {
	sig, ok := fn.(*types.Signature)
	if !ok || body == nil {
		return
	}
	places := s.variableTypes(sig.Results())
	ast.Inspect(body, func(n ast.Node) bool {
		if ret, isReturn := n.(*ast.ReturnStmt); isReturn && len(ret.Results) > 0 {
			s.store(ret.Results, places)
		}
		_, isFunc := n.(*ast.FuncLit)
		return !isFunc
	})
}

// elements reads the elements of a composite literal.
func (s *shownStructs) elements(lit *ast.CompositeLit) {
	t := s.info.TypeOf(lit).Underlying()
	if p, ok := t.(*types.Pointer); ok { // an element written without its &T
		t = p.Elem().Underlying()
	}
	for i, e := range lit.Elts {
		kv, isPair := e.(*ast.KeyValueExpr)
		switch t := t.(type) {
		case *types.Struct:
			if isPair {
				s.store([]ast.Expr{kv.Value}, s.typesOf([]ast.Expr{kv.Key}))
			} else {
				s.store([]ast.Expr{e}, []types.Type{t.Field(i).Type()})
			}
		case *types.Map:
			s.store([]ast.Expr{kv.Key}, []types.Type{t.Key()})
			s.store([]ast.Expr{kv.Value}, []types.Type{t.Elem()})
		case interface{ Elem() types.Type }: // a slice, an array
			if isPair {
				e = kv.Value
			}
			s.store([]ast.Expr{e}, []types.Type{t.Elem()})
		}
	}
}
