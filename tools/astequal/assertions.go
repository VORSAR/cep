package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// failMethods are the testing methods whose call fails the test: an assertion call is one of them on a value of type
// *testing.T, *testing.B, *testing.F or testing.TB (the method is the testing package's, so the methods
// *testing.common promotes count).
var failMethods = []string{"Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow"}

// assertionUnit is one statement holding an assertion call: its place and the spans of the assertion helpers it
// reaches whose bodies do not begin with <param>.Helper(), where go test reports their failures.
type assertionUnit struct {
	file  string
	line  int
	spans []string
}

// place is the unit's <file>:<line>.
func (u assertionUnit) place() string { return fmt.Sprintf("%s:%d", u.file, u.line) }

// suffix is the unit's " reported in <spans>" when it has spans; "" otherwise.
func (u assertionUnit) suffix() string {
	if len(u.spans) == 0 {
		return ""
	}
	return " reported in " + strings.Join(u.spans, ",")
}

// assertionFinder finds the assertion units of one type-checked side's test files: its assertion helpers are the
// functions and methods of the _test.go files of dirs with a testing parameter whose bodies hold an assertion call,
// directly or through other assertion helpers (a fixed point).
type assertionFinder struct {
	c       *typeCheckedSide
	decls   map[types.Object]*ast.FuncDecl // every function and method of the test files of dirs
	helpers map[types.Object]bool
}

// newAssertionFinder indexes the functions of the test files of dirs and computes the assertion helpers.
func newAssertionFinder(c *typeCheckedSide, dirs map[string]bool) *assertionFinder {
	f := &assertionFinder{c: c, decls: map[types.Object]*ast.FuncDecl{}, helpers: map[types.Object]bool{}}
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if strings.HasSuffix(name, "_test.go") && dirs[path.Dir(name)] {
			f.indexFile(name)
		}
	}
	for changed := true; changed; {
		changed = false
		for obj, fd := range f.decls {
			if !f.helpers[obj] && hasTestingParam(fd, f.infoOf(fd)) && f.holdsAssertion(fd.Body, f.infoOf(fd)) {
				f.helpers[obj], changed = true, true
			}
		}
	}
	return f
}

// indexFile takes every function and method with a body of the file name into f.decls.
func (f *assertionFinder) indexFile(name string) {
	info := f.c.typeInfoOfFile(name)
	for _, decl := range f.c.files[name].Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil && info.Defs[fd.Name] != nil {
			f.decls[info.Defs[fd.Name]] = fd
		}
	}
}

// infoOf is the type information of the file declaring fd.
func (f *assertionFinder) infoOf(n ast.Node) *types.Info {
	return f.c.typeInfoOfFile(f.c.fset.Position(n.Pos()).Filename)
}

// hasTestingParam reports a parameter of type *testing.T, *testing.B, *testing.F or testing.TB.
func hasTestingParam(fd *ast.FuncDecl, info *types.Info) bool {
	for _, field := range fd.Type.Params.List {
		if isTestingType(info.TypeOf(field.Type)) {
			return true
		}
	}
	return false
}

// isTestingType reports *testing.T, *testing.B, *testing.F or testing.TB.
func isTestingType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "testing" {
		return false
	}
	return slices.Contains([]string{"T", "B", "F", "TB"}, named.Obj().Name())
}

// holdsAssertion reports whether n holds an assertion call anywhere, its function literals' bodies included: a helper
// whose literal fails its parameter still fails the test.
func (f *assertionFinder) holdsAssertion(n ast.Node, info *types.Info) bool {
	found := false
	ast.Inspect(n, func(c ast.Node) bool {
		if call, ok := c.(*ast.CallExpr); ok && f.isAssertionCall(call, info) {
			found = true
		}
		return !found
	})
	return found
}

// isAssertionCall reports a call of a fail method of the testing package or of an assertion helper.
func (f *assertionFinder) isAssertionCall(call *ast.CallExpr, info *types.Info) bool {
	return isFailCall(call, info) || f.helpers[calleeOf(call, info)]
}

// isFailCall reports a call of one of failMethods declared by the testing package.
func isFailCall(call *ast.CallExpr, info *types.Info) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := info.Uses[sel.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "testing" && fn.Signature().Recv() != nil &&
		slices.Contains(failMethods, fn.Name())
}

// calleeOf is the function or method a call names; nil for any other callee.
func calleeOf(call *ast.CallExpr, info *types.Info) types.Object {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return funcOrigin(info.Uses[fun])
	case *ast.SelectorExpr:
		return funcOrigin(info.Uses[fun.Sel])
	case *ast.IndexExpr:
		return calleeOf(&ast.CallExpr{Fun: fun.X}, info)
	}
	return nil
}

// funcOrigin is a function's generic origin; nil for anything but a function.
func funcOrigin(obj types.Object) types.Object {
	if fn, ok := obj.(*types.Func); ok {
		return fn.Origin()
	}
	return nil
}

// units are the assertion units of the function fd in source order: each statement holding an assertion call in
// its own expressions, a function literal's statements walked in place.
func (f *assertionFinder) units(fd *ast.FuncDecl) []assertionUnit {
	info := f.infoOf(fd)
	var units []assertionUnit
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		stmt, ok := n.(ast.Stmt)
		if !ok || isCompoundStmt(stmt) {
			return true
		}
		if calls := f.ownAssertionCalls(stmt, info); len(calls) > 0 {
			p := f.c.fset.Position(stmt.Pos())
			units = append(units, assertionUnit{file: p.Filename, line: p.Line, spans: f.spans(calls, info)})
		}
		return true
	})
	return units
}

// isCompoundStmt reports a statement that holds other statements: its own statements are the units.
func isCompoundStmt(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt,
		*ast.SelectStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt:
		return true
	}
	return false
}

// ownAssertionCalls are the assertion calls of a simple statement outside its function literals.
func (f *assertionFinder) ownAssertionCalls(s ast.Stmt, info *types.Info) []*ast.CallExpr {
	var calls []*ast.CallExpr
	ast.Inspect(s, func(n ast.Node) bool {
		switch c := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if f.isAssertionCall(c, info) {
				calls = append(calls, c)
			}
		}
		return true
	})
	return calls
}

// spans are the line spans <file>:<from>-<to> of the assertion helpers the calls reach through assertion helpers
// whose bodies do not begin with <param>.Helper(), sorted.
func (f *assertionFinder) spans(calls []*ast.CallExpr, info *types.Info) []string {
	seen := map[types.Object]bool{}
	var queue []types.Object
	for _, call := range calls {
		if obj := calleeOf(call, info); f.helpers[obj] {
			queue = append(queue, obj)
		}
	}
	var spans []string
	for len(queue) > 0 {
		obj := queue[0]
		queue = queue[1:]
		if seen[obj] {
			continue
		}
		seen[obj] = true
		fd := f.decls[obj]
		if !beginsWithHelper(fd, f.infoOf(fd)) {
			from, to := f.c.fset.Position(fd.Pos()), f.c.fset.Position(fd.End())
			spans = append(spans, fmt.Sprintf("%s:%d-%d", from.Filename, from.Line, to.Line))
		}
		fdInfo := f.infoOf(fd)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && f.helpers[calleeOf(call, fdInfo)] {
				queue = append(queue, calleeOf(call, fdInfo))
			}
			return true
		})
	}
	slices.Sort(spans)
	return slices.Compact(spans)
}

// beginsWithHelper reports a body whose first statement is a call of the testing package's Helper method.
func beginsWithHelper(fd *ast.FuncDecl, info *types.Info) bool {
	if len(fd.Body.List) == 0 {
		return false
	}
	es, ok := fd.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	fn, ok := calleeOf(call, info).(*types.Func)
	return ok && fn.Name() == "Helper" && fn.Pkg() != nil && fn.Pkg().Path() == "testing"
}

// sequenceDifference compares S, the sequence without the bare checks: the multiset difference both ways, at least
// 1 when the sequences differ in order only.
func sequenceDifference(b, a *groupSeq) (int, bool) {
	s := func(g *groupSeq) []string {
		var out []string
		for _, e := range g.elems {
			if !e.bare {
				out = append(out, e.path+"\x00"+e.text)
			}
		}
		return out
	}
	sb, sa := s(b), s(a)
	if slices.Equal(sb, sa) {
		return 0, false
	}
	count := map[string]int{}
	for _, e := range sb {
		count[e]++
	}
	for _, e := range sa {
		count[e]--
	}
	n := 0
	for _, c := range count {
		n += max(c, -c)
	}
	return max(n, 1), true
}

// pairUnits prints the before side's units, touched or kept, in sequence order, then the after side's added units: a
// text's before units kept up to the number of its after units (the rest touched, the last in source order), its
// after units beyond the number of its before units added.
func pairUnits(b, a *groupSeq, d int) []string {
	afterOf := map[string][]*unitSite{}
	for _, u := range a.units {
		afterOf[u.text] = append(afterOf[u.text], u)
	}
	seen := map[string]int{}
	var lines []string
	for _, u := range b.units {
		i := seen[u.text]
		seen[u.text]++
		afters := afterOf[u.text]
		if i >= len(afters) {
			lines = append(lines, "touched "+u.id+" "+u.place()+u.suffix()+markSuffix(u.mark))
			continue
		}
		places := make([]assertionUnit, len(afters))
		for j, au := range afters {
			places[j] = au.assertionUnit
		}
		slices.SortFunc(places, func(x, y assertionUnit) int {
			return cmp.Or(cmp.Compare(x.file, y.file), cmp.Compare(x.line, y.line))
		})
		as := make([]string, len(places))
		for j, p := range places {
			as[j] = p.place()
		}
		cut := ""
		if b.beforeTheCut(u, d) {
			cut = " (before the first change)"
		}
		lines = append(lines, "kept "+u.id+" "+u.place()+" as "+strings.Join(as, ",")+u.suffix()+cut+markSuffix(u.mark))
	}
	added := map[string]int{}
	for _, u := range a.units {
		added[u.text]++
		if added[u.text] > seen[u.text] {
			lines = append(lines, "added "+u.id+" "+u.place()+u.suffix()+markSuffix(u.mark))
		}
	}
	return lines
}

// markSuffix is " (<mark>)" for a marked unit; "" otherwise.
func markSuffix(mark string) string {
	if mark == "" {
		return ""
	}
	return " (" + mark + ")"
}

// beforeTheCut reports a kept unit that needs no plant: its statement before d, in no function literal and no
// defer, in no loop whose body holds an element at or after d, its body holding no goto and no label.
func (s *groupSeq) beforeTheCut(u *unitSite, d int) bool {
	if u.elem < 0 || u.elem >= d {
		return false
	}
	e := s.elems[u.elem]
	if e.inLit || e.deferFn != "" || s.noCut[e.root] {
		return false
	}
	for _, loop := range e.loops {
		for j := d; j < len(s.elems); j++ {
			if p := s.elems[j].path; p == loop || strings.HasPrefix(p, loop+"/") {
				return false
			}
		}
	}
	return true
}
