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

// compareRemovals proves each removed entry with a go: id: the test declared before and absent after, the
// declarations only it used removed with it, and every assertion unit it held printed for the ledger's plants.
func compareRemovals(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	dirs, bi, ai, err := removalIndexes(bc, before, after, m)
	if err != nil {
		return exemptions{}, nil, nil, []string{err.Error()}
	}
	refused = harnessRefusals(kindRemoval, bi, ai, dirs)
	tests := testFunctionsOf(bc, dirs)
	removed, order, differ, resolveRefused := resolveRemovals(tests, ai, m)
	if refused = append(refused, resolveRefused...); len(refused) > 0 {
		return exemptions{}, nil, nil, refused
	}
	g := newReferenceGraph(bc, dirs)
	accepted, unaccepted := removedWith(g, bi, ai, removed, order)
	for _, sym := range slices.Sorted(maps.Keys(accepted)) {
		printed = append(printed, fmt.Sprintf("removed with %s: %s", accepted[sym], bi.canonAt(bi.posOf(sym))))
	}
	differ = append(differ, unacceptedLines(g, bi, tests, unaccepted)...)
	for _, t := range tests.list {
		if _, isRemoved := removed[t.sym]; !isRemoved && ai.posOf(t.sym) == "" {
			differ = append(differ, t.id+" is removed and the map does not list it")
		}
	}
	printed = append(printed, removedUnitLines(bc, dirs, removed, order, accepted)...)
	st := removalState{bc: bc, bi: bi, ai: ai, removed: removed, accepted: accepted}
	return st.exemptions(before, after, m), printed, differ, nil
}

// removalIndexes are a removal's compared directories (those holding a changed .go file and each removed test's) and
// both sides' declaration indexes.
func removalIndexes(bc *typeCheckedSide, before, after side, m *renameMap) (
	dirs map[string]bool, bi, ai *declIndex, err error) {
	dirs = comparedPackageDirs(bc, slices.Concat(before.changed, after.changed), nil)
	for _, r := range m.removed {
		if id, ok := parseTestID(r.id); ok && id.lang == "go" {
			dirs[moduleDir(before.module, id.pkg)] = true
		}
	}
	if bi, err = newDeclIndex(before, bc.fset, dirs, nil); err != nil {
		return nil, nil, nil, err
	}
	ai, err = newDeclIndex(after, bc.fset, dirs, nil)
	return dirs, bi, ai, err
}

// resolveRemovals are items 1 and 2: each removed id a test at the before side (else refused) and absent after (else
// differs); removed maps each resolved test's symbolic key to its id, order lists them in map order.
func resolveRemovals(tests testFunctions, ai *declIndex, m *renameMap) (
	removed map[string]string, order, differ, refused []string) {
	removed = map[string]string{}
	for i, r := range m.removed {
		t, ok := tests.byID[r.id]
		switch {
		case !ok:
			refused = append(refused, fmt.Sprintf("removed[%d]: %s is not a test at the before side", i, r.id))
		case ai.posOf(t.sym) != "":
			differ = append(differ, fmt.Sprintf("removed[%d]: %s is still declared", i, r.id))
		default:
			removed[t.sym] = r.id
			order = append(order, t.sym)
		}
	}
	return removed, order, differ, refused
}

// moduleDir is the module-relative directory of the import path pkg: "." for the module itself.
func moduleDir(module, pkg string) string {
	if pkg == module {
		return "."
	}
	return strings.TrimPrefix(pkg, module+"/")
}

// removalState is a removal resolved: the before side, both sides' indexes, the removed tests and the declarations
// removed with them, each by symbolic key with its removed test's id.
type removalState struct {
	bc                *typeCheckedSide
	bi, ai            *declIndex
	removed, accepted map[string]string
}

// exemptions are a removal's exemptions: the removed tests and the declarations removed with them absent
// after, the removed tests out of the run order, and accounted every deleted file none of whose declarations is
// declared after (one the closure does not accept differs in the whole compare) and every plant file a removed entry
// names.
func (st removalState) exemptions(before, after side, m *renameMap) exemptions {
	ex := exemptions{absentAfter: map[string]bool{}, orderSkip: map[string]bool{}}
	gone := maps.Clone(st.removed)
	maps.Copy(gone, st.accepted)
	for sym := range gone {
		if key := st.bi.canonAt(st.bi.posOf(sym)); key != "" {
			ex.absentAfter[key] = true
		}
	}
	for sym := range st.removed {
		ex.orderSkip[sym] = true
	}
	keyer := newSymbolicKeyer(st.bc, map[string]string{})
	ex.accounted = deletedFilesOf(st.bc, before, after, func(obj types.Object) bool {
		return st.ai.posOf(keyer.key(obj)) == ""
	})
	for _, r := range m.removed {
		for _, p := range r.plants {
			ex.accounted[p] = true
		}
	}
	return ex
}

// testFunction is one top-level test function go test runs: its symbolic key, its id and its place.
type testFunction struct {
	sym, id, place string
	decl           *ast.FuncDecl
}

// testFunctions are a side's test functions, in file and source order and by id.
type testFunctions struct {
	list  []testFunction
	byID  map[string]testFunction
	bySym map[string]testFunction
}

// testFunctionsOf lists the test functions of the _test.go files of dirs at the side c, each id go:<import path of
// its directory>.<name>.
func testFunctionsOf(c *typeCheckedSide, dirs map[string]bool) testFunctions {
	tf := testFunctions{byID: map[string]testFunction{}, bySym: map[string]testFunction{}}
	keyer := newSymbolicKeyer(c, map[string]string{})
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if !strings.HasSuffix(name, "_test.go") || !dirs[path.Dir(name)] {
			continue
		}
		info := c.typeInfoOfFile(name)
		for _, decl := range c.files[name].Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || info.Defs[fd.Name] == nil || !isRunTestName(fd.Name.Name) {
				continue
			}
			obj := info.Defs[fd.Name]
			p := c.fset.Position(fd.Pos())
			t := testFunction{sym: keyer.key(obj), decl: fd, place: fmt.Sprintf("%s:%d", p.Filename, p.Line),
				id: "go:" + strings.TrimSuffix(obj.Pkg().Path(), "_test") + "." + obj.Name()}
			tf.list = append(tf.list, t)
			tf.byID[t.id], tf.bySym[t.sym] = t, t
		}
	}
	return tf
}

// removedWith is item 3's closure: a test-file declaration absent after is removed with a test when every node that
// reaches it at the before side is a removed test or a declaration removed this way. accepted maps each to the first
// removed test (in map order) that reaches it; unaccepted are the other absent declarations, sorted.
func removedWith(g *referenceGraph, bi, ai *declIndex, removed map[string]string, order []string) (
	accepted map[string]string, unaccepted []string) {
	absent := map[string]bool{}
	for sym := range g.edges {
		if _, isRemoved := removed[sym]; !isRemoved && bi.posOf(sym) != "" && ai.posOf(sym) == "" {
			absent[sym] = true
		}
	}
	reachersOf := g.reverseEdges()
	accepted = map[string]string{}
	for changed := true; changed; {
		changed = false
		for _, sym := range slices.Sorted(maps.Keys(absent)) {
			if _, done := accepted[sym]; done || !allGone(reachersOf[sym], removed, accepted) {
				continue
			}
			accepted[sym], changed = firstReacher(g, sym, order, removed), true
		}
	}
	unaccepted = slices.DeleteFunc(slices.Sorted(maps.Keys(absent)), func(sym string) bool {
		_, ok := accepted[sym]
		return ok
	})
	return accepted, unaccepted
}

// reverseEdges maps each node of g to the nodes with an edge to it.
func (g *referenceGraph) reverseEdges() map[string][]string {
	reachersOf := map[string][]string{}
	for from, tos := range g.edges {
		for to := range tos {
			reachersOf[to] = append(reachersOf[to], from)
		}
	}
	return reachersOf
}

// allGone reports whether every node of nodes is removed or accepted; a node nothing reaches is not removed with a
// test.
func allGone(nodes []string, removed, accepted map[string]string) bool {
	if len(nodes) == 0 {
		return false
	}
	for _, n := range nodes {
		_, isRemoved := removed[n]
		_, isAccepted := accepted[n]
		if !isRemoved && !isAccepted {
			return false
		}
	}
	return true
}

// firstReacher is the id of the first removed test, in map order, from which sym is reachable.
func firstReacher(g *referenceGraph, sym string, order []string, removed map[string]string) string {
	for _, r := range order {
		if g.reached(r)[sym] {
			return removed[r]
		}
	}
	return ""
}

// unacceptedLines name, for each declaration absent after that a test the map keeps reaches, that test.
func unacceptedLines(g *referenceGraph, bi *declIndex, tests testFunctions, unaccepted []string) []string {
	var lines []string
	for _, sym := range unaccepted {
		for _, r := range g.reachers(sym) {
			if t, ok := tests.bySym[r]; ok && r != sym {
				lines = append(lines, fmt.Sprintf("%s is removed and reached by %s (%s)", bi.canonAt(bi.posOf(sym)),
					t.id, t.place))
				break
			}
		}
	}
	return lines
}

// removedUnitLines print every assertion unit of each removed test's before body, then of the declarations removed
// with it in key order, as touched <id> <file>:<line>[ reported in <spans>].
func removedUnitLines(c *typeCheckedSide, dirs map[string]bool, removed map[string]string, order []string,
	accepted map[string]string) []string {
	f := newAssertionFinder(c, dirs)
	keyer := newSymbolicKeyer(c, map[string]string{})
	bySym := map[string]*ast.FuncDecl{}
	for obj, fd := range f.decls {
		bySym[keyer.key(obj)] = fd
	}
	var lines []string
	emit := func(id, sym string) {
		if fd := bySym[sym]; fd != nil {
			for _, u := range f.units(fd) {
				lines = append(lines, fmt.Sprintf("touched %s %s%s", id, u.place(), u.suffix()))
			}
		}
	}
	for _, sym := range order {
		emit(removed[sym], sym)
		for _, h := range slices.Sorted(maps.Keys(accepted)) {
			if accepted[h] == removed[sym] {
				emit(removed[sym], h)
			}
		}
	}
	return lines
}

// harnessRefusals refuse a harness part that differs between the sides in a compared directory: a removal or body
// change keeps the harness.
func harnessRefusals(k mapKind, bi, ai *declIndex, dirs map[string]bool) []string {
	var refused []string
	for _, d := range slices.Sorted(maps.Keys(dirs)) {
		hb, ha := harnessOf(bi.r, d), harnessOf(ai.r, d)
		for _, part := range []struct {
			name  string
			equal bool
		}{
			{"testmain", hb.testmain == ha.testmain},
			{"init", slices.Equal(hb.inits, ha.inits)},
			{"blank vars", slices.Equal(hb.blanks, ha.blanks)},
			{"flags", maps.Equal(hb.flags, ha.flags)},
		} {
			if !part.equal {
				refused = append(refused, fmt.Sprintf("%s: harness %s: %s changes; a removal or body change keeps the "+
					"harness", k, d, part.name))
			}
		}
	}
	return refused
}

// compareChanged proves each changed entry with a go: id: only listed tests and the helpers only they reach differ,
// and the assertion units each group touches, adds and keeps printed for the ledger's plants.
func compareChanged(_, _ *typeCheckedSide, _, _ side, _ *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	return exemptions{}, nil, nil, []string{"body change is not built"}
}
