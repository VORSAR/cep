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

// compareChanged proves each changed entry with a go: id: only listed tests and the helpers only they reach differ,
// the assertion units each group touches, adds and keeps printed for the ledger's plants, and gate/timing.json changed
// only by deleting the entries of listed tests gone after.
func compareChanged(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	dirs := comparedPackageDirs(bc, slices.Concat(before.changed, after.changed), nil)
	for _, c := range m.changed {
		if id, ok := parseTestID(c.id); ok && id.lang == "go" {
			dirs[moduleDir(before.module, id.pkg)] = true
		}
	}
	bi, err := newDeclIndex(before, bc.fset, dirs, nil)
	var ai *declIndex
	if err == nil {
		ai, err = newDeclIndex(after, bc.fset, dirs, nil)
	}
	if err != nil {
		return exemptions{}, nil, nil, []string{err.Error()}
	}
	cs := &changeState{bi: bi, ai: ai, tb: testFunctionsOf(bi.r.side, dirs), ta: testFunctionsOf(ai.r.side, dirs),
		gb: newReferenceGraph(bi.r.side, dirs), ga: newReferenceGraph(ai.r.side, dirs), dirs: dirs, m: m,
		hb: harnessRoots(bi.r.side, dirs), ha: harnessRoots(ai.r.side, dirs)}
	refused = harnessRefusals(kindBodyChange, bi, ai, dirs)
	differ, entryRefused := cs.entryLines(after)
	if refused = append(refused, entryRefused...); len(refused) > 0 {
		return exemptions{}, nil, nil, refused
	}
	differ = append(differ, cs.acceptance()...)
	for _, c := range m.changed {
		printed = append(printed, fmt.Sprintf("changed %s (%s): plants %d", c.id, c.finding, len(c.plants)))
	}
	for _, g := range cs.groups() {
		printed = append(printed, cs.groupLines(g)...)
	}
	ex = cs.exemptions(bc, ac, before, after)
	timing := newTimingDeletions(kindBodyChange, before.module, cs.goneIDs())
	timingPrinted, timingDiffer, refused := timing.judge(before, after, m, ex.accounted)
	return ex, append(printed, timingPrinted...), append(differ, timingDiffer...), refused
}

// changeState is a body change being proven: both sides' indexes, test functions and reference graphs, and what the
// acceptance found.
type changeState struct {
	bi, ai         *declIndex
	tb, ta         testFunctions
	gb, ga         *referenceGraph
	hb, ha         []harnessRoot // each side's harness roots
	dirs           map[string]bool
	m              *renameMap
	accepted       map[string]bool // the symbolic keys of the listed tests and accepted helpers that differ
	changedHelpers map[string]bool // the non-test declarations that differ, accepted or not
}

// entryLines are item 1 and item 4: each id at a side, a gone id with successors, each successor a test after, each
// plant in the commit.
func (cs *changeState) entryLines(after side) (differ, refused []string) {
	for i, c := range cs.m.changed {
		d, r := cs.entryLine(i, c, after)
		differ, refused = append(differ, d...), append(refused, r...)
	}
	return differ, refused
}

// entryLine is entryLines for entry i.
func (cs *changeState) entryLine(i int, c changedTest, after side) (differ, refused []string) {
	_, inB := cs.tb.byID[c.id]
	_, inA := cs.ta.byID[c.id]
	switch {
	case !inB && !inA:
		refused = append(refused, fmt.Sprintf("changed[%d]: %s is at neither side", i, c.id))
	case inB && !inA && len(c.into) == 0:
		refused = append(refused, fmt.Sprintf("changed[%d]: %s is gone after and names no successors; a test "+
			"removed is a removed entry", i, c.id))
	}
	for _, into := range c.into {
		if _, ok := cs.ta.byID[into]; !ok {
			differ = append(differ, fmt.Sprintf("changed[%d]: into: %s is not a test after", i, into))
		}
	}
	for _, p := range c.plants {
		if !after.tracked[p] {
			refused = append(refused, fmt.Sprintf("changed[%d]: plant %s is not in the commit", i, p))
		}
	}
	return differ, refused
}

// goneIDs are the listed ids that are tests at the before side and not after: the tests the change takes away into
// their successors.
func (cs *changeState) goneIDs() []string {
	var ids []string
	for _, c := range cs.m.changed {
		_, inB := cs.tb.byID[c.id]
		_, inA := cs.ta.byID[c.id]
		if inB && !inA {
			ids = append(ids, c.id)
		}
	}
	return ids
}

// listed reports a listed id.
func (cs *changeState) listed(id string) bool {
	return slices.ContainsFunc(cs.m.changed, func(c changedTest) bool { return c.id == id })
}

// acceptance is items 2 and 3: a differing, added or absent test function is accepted when listed; a differing,
// added or absent other declaration of a test file when every test that reaches it at either side is listed and no
// harness root (TestMain, an init function, a package-level var's initialiser) reaches it.
func (cs *changeState) acceptance() []string {
	cs.accepted, cs.changedHelpers = map[string]bool{}, map[string]bool{}
	var differ []string
	for _, sym := range cs.testFileDecls() {
		if cs.bi.textOf(sym) == cs.ai.textOf(sym) {
			continue
		}
		t, isTest := cs.tb.bySym[sym]
		if !isTest {
			t, isTest = cs.ta.bySym[sym]
		}
		if isTest {
			differ = append(differ, cs.testAcceptance(sym, t.id)...)
			continue
		}
		cs.changedHelpers[sym] = true
		if line := cmp.Or(cs.unlistedUser(sym), cs.harnessUser(sym)); line != "" {
			differ = append(differ, line)
		} else {
			cs.accepted[sym] = true
		}
	}
	return differ
}

// testAcceptance is item 2 for a differing test function: accepted when listed and no unlisted test reaches it (a
// test another test calls is that test's helper too); else its line.
func (cs *changeState) testAcceptance(sym, id string) []string {
	if !cs.listed(id) {
		return []string{id + " differs and changed does not list it"}
	}
	if line := cs.unlistedUser(sym); line != "" {
		return []string{line}
	}
	cs.accepted[sym] = true
	return nil
}

// unlistedUser is item 3's line for the first test at either side that reaches sym and is not listed; "" when none.
func (cs *changeState) unlistedUser(sym string) string {
	for _, side := range []struct {
		g  *referenceGraph
		tf testFunctions
	}{{cs.gb, cs.tb}, {cs.ga, cs.ta}} {
		for _, r := range side.g.reachers(sym) {
			if t, ok := side.tf.bySym[r]; ok && !cs.listed(t.id) {
				return fmt.Sprintf("%s differs and is used by %s (%s); list every test it changes", cs.canon(sym), t.id,
					t.place)
			}
		}
	}
	return ""
}

// canon is sym's canonical key at the before side, else the after side.
func (cs *changeState) canon(sym string) string {
	return cmp.Or(cs.bi.canonAt(cs.bi.posOf(sym)), cs.ai.canonAt(cs.ai.posOf(sym)))
}

// testFileDecls are the symbolic keys of the top-level declarations of the test files of the compared directories at
// either side, sorted; TestMain and init are the harness's.
func (cs *changeState) testFileDecls() []string {
	var syms []string
	for _, ix := range []*declIndex{cs.bi, cs.ai} {
		for sym, pos := range ix.pos {
			file, _, _ := strings.Cut(pos, ":")
			if strings.HasSuffix(file, "_test.go") && cs.dirs[path.Dir(file)] && !isHarnessKey(sym) {
				syms = append(syms, sym)
			}
		}
	}
	slices.Sort(syms)
	return slices.Compact(syms)
}

// isHarnessKey reports TestMain's and an init function's key.
func isHarnessKey(sym string) bool {
	_, name, _ := strings.CutLast(sym, ".")
	return name == "TestMain" || strings.HasPrefix(name, "init@") || name == "init"
}

// changeGroup is one group of a body change: its old tests (before) and its new tests (after), by id, in order.
type changeGroup struct{ olds, news []string }

// groups joins each listed id with its successors, an id and every entry sharing a successor one group: its olds
// the ids present before in map order, its news the successors in into order and then the other ids present after.
func (cs *changeState) groups() []changeGroup {
	u := unionFind{}
	for _, c := range cs.m.changed {
		for _, into := range c.into {
			u.join(c.id, into)
		}
		u.find(c.id)
	}
	var order []string
	members := map[string][]string{}
	for _, c := range cs.m.changed {
		for _, id := range append([]string{c.id}, c.into...) {
			r := u.find(id)
			if len(members[r]) == 0 {
				order = append(order, r)
			}
			members[r] = appendNew(members[r], id)
		}
	}
	groups := make([]changeGroup, len(order))
	for i, r := range order {
		groups[i] = cs.group(u, r, members[r])
	}
	return groups
}

// group is the group of root r with its members.
func (cs *changeState) group(u unionFind, r string, members []string) changeGroup {
	var g changeGroup
	for _, c := range cs.m.changed {
		if u.find(c.id) == r {
			g.news = appendNew(g.news, slices.DeleteFunc(slices.Clone(c.into), func(id string) bool {
				_, ok := cs.ta.byID[id]
				return !ok
			})...)
		}
	}
	for _, id := range members {
		if _, ok := cs.tb.byID[id]; ok {
			g.olds = appendNew(g.olds, id)
		}
		if _, ok := cs.ta.byID[id]; ok {
			g.news = appendNew(g.news, id)
		}
	}
	return g
}

// unionFind is a disjoint-set forest over ids.
type unionFind map[string]string

// find is x's root, x a root of its own when new.
func (u unionFind) find(x string) string {
	p, ok := u[x]
	if !ok || p == x {
		u[x] = x
		return x
	}
	u[x] = u.find(p)
	return u[x]
}

// join puts y's set under x's root.
func (u unionFind) join(x, y string) { u[u.find(y)] = u.find(x) }

// appendNew appends each of ids list lacks.
func appendNew(list []string, ids ...string) []string {
	for _, id := range ids {
		if !slices.Contains(list, id) {
			list = append(list, id)
		}
	}
	return list
}

// groupSide builds one side of a group: its tests' bodies in order, its accepted helpers reached by them in key
// order, and the package-level declarations of the test files only its tests reach.
func (cs *changeState) groupSide(ix *declIndex, tf testFunctions, g *referenceGraph, ids []string) *groupSeq {
	seq := &groupSeq{noCut: map[int]bool{}, finder: newAssertionFinder(ix.r.side, cs.dirs)}
	syms := make([]string, len(ids))
	for i, id := range ids {
		syms[i] = tf.byID[id].sym
	}
	root := cs.walkTests(seq, ix, ids, syms)
	cs.walkHelpers(seq, ix, tf, g.reached(syms...), helperRoots{first: firstOf(ids), root: root})
	for _, sym := range cs.testFileDecls() {
		if _, isFunc := ix.r.decls[ix.canonAt(ix.posOf(sym))].(*ast.FuncDecl); !isFunc && ix.posOf(sym) != "" &&
			onlyReachedBy(g, sym, syms) {
			seq.elems = append(seq.elems, seqElem{path: "pkg", text: ix.textOf(sym), root: -1})
		}
	}
	return seq
}

// walkTests walks each test's body as test#<k>; it returns the number of bodies walked.
func (cs *changeState) walkTests(seq *groupSeq, ix *declIndex, ids, syms []string) int {
	c, root := ix.r.side, 0
	for i, id := range ids {
		if fd, ok := ix.r.decls[ix.canonAt(ix.posOf(syms[i]))].(*ast.FuncDecl); ok {
			root++
			name := c.fset.Position(fd.Pos()).Filename
			newSeqWalker(seq, c, fd, id, root).body(fd, fmt.Sprintf("test#%d", root), c.files[name], true)
		}
	}
	return root
}

// helperRoots is where a group side's helpers start: the id their units carry and the bodies already walked.
type helperRoots struct {
	first string
	root  int
}

// walkHelpers walks each accepted helper the group's tests reach, in key order, as helper#<k>, its units the group's
// first test's.
func (cs *changeState) walkHelpers(seq *groupSeq, ix *declIndex, tf testFunctions, reached map[string]bool,
	at helperRoots) {
	k, first, root := 0, at.first, at.root
	for _, sym := range slices.Sorted(maps.Keys(cs.accepted)) {
		fd, ok := ix.r.decls[ix.canonAt(ix.posOf(sym))].(*ast.FuncDecl)
		if _, isTest := tf.bySym[sym]; isTest || !ok || !reached[sym] || fd.Body == nil {
			continue
		}
		k++
		root++
		newSeqWalker(seq, ix.r.side, fd, first, root).body(fd, fmt.Sprintf("helper#%d", k), nil, false)
	}
}

// onlyReachedBy reports a declaration some test reaches and only the tests of syms reach.
func onlyReachedBy(g *referenceGraph, sym string, syms []string) bool {
	rs := g.reachers(sym)
	return len(rs) > 0 && !slices.ContainsFunc(rs, func(r string) bool { return !slices.Contains(syms, r) })
}

// groupLines are one group's touched, kept, added and computation lines.
func (cs *changeState) groupLines(g changeGroup) []string {
	b := cs.groupSide(cs.bi, cs.tb, cs.gb, g.olds)
	a := cs.groupSide(cs.ai, cs.ta, cs.ga, g.news)
	d := cs.firstChange(b, a)
	lines := pairUnits(b, a, d)
	first := cmp.Or(firstOf(g.olds), firstOf(g.news))
	if n, differs := sequenceDifference(b, a); differs {
		lines = append(lines, fmt.Sprintf("computation %s: %d statements that are not assertions differ", first, n))
	}
	return lines
}

// firstOf is the first id of ids; "" for none.
func firstOf(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// firstChange is the cut's d: the first index where the sequences differ, a cleanup's change counted where the
// cleanup runs and a defer's callee where its function ends, or where an element reaches a changed declaration.
func (cs *changeState) firstChange(b, a *groupSeq) int {
	d := textualChange(b, a)
	for _, side := range []struct {
		s *groupSeq
		g *referenceGraph
	}{{b, cs.gb}, {a, cs.ga}} {
		for i, e := range side.s.elems[:min(d, len(side.s.elems))] {
			if reachesAny(side.g, e.uses, cs.changedHelpers) {
				d = min(d, i)
				break
			}
		}
	}
	return d
}

// textualChange is the first index where the sequences' paths or texts differ, a cleanup's element counted at its
// function's end and a defer whose arguments are unchanged at its function's end; past both ends when they agree.
func textualChange(b, a *groupSeq) int {
	n := min(len(b.elems), len(a.elems))
	d := max(len(b.elems), len(a.elems))
	if len(b.elems) != len(a.elems) {
		d = n
	}
	for i := range n {
		be, ae := b.elems[i], a.elems[i]
		switch {
		case be.path == ae.path && be.text == ae.text:
		case be.cleanupFn != "" && ae.cleanupFn == be.cleanupFn:
			d = min(d, b.fnEnd(be.cleanupFn))
		case be.deferFn != "" && ae.deferFn == be.deferFn && be.deferArgs == ae.deferArgs:
			d = min(d, b.fnEnd(be.deferFn))
		default:
			d = min(d, i)
		}
	}
	return d
}

// reachesAny reports whether a node of uses reaches a key of changed in g.
func reachesAny(g *referenceGraph, uses []string, changed map[string]bool) bool {
	if len(changed) == 0 {
		return false
	}
	var nodes []string
	for _, u := range uses {
		if _, isNode := g.edges[u]; isNode {
			nodes = append(nodes, u)
		}
	}
	for node := range g.edges {
		if slices.ContainsFunc(nodes, func(u string) bool { return strings.HasPrefix(node, u+".") }) {
			nodes = append(nodes, node)
		}
	}
	for k := range g.reached(nodes...) {
		if changed[k] {
			return true
		}
	}
	return false
}

// exemptions are a body change's exemptions: the listed tests and accepted helpers may differ at both sides, the
// listed tests are out of the run order, and accounted are the added or deleted files every declaration of which is
// listed or accepted and every plant file.
func (cs *changeState) exemptions(bc, ac *typeCheckedSide, before, after side) exemptions {
	ex := exemptions{mayDiffer: map[string]bool{}, orderSkip: map[string]bool{}, accounted: map[string]bool{}}
	for sym := range cs.accepted {
		for _, ix := range []*declIndex{cs.bi, cs.ai} {
			if key := ix.canonAt(ix.posOf(sym)); key != "" {
				ex.mayDiffer[key] = true
			}
		}
	}
	for _, c := range cs.m.changed {
		for _, tf := range []testFunctions{cs.tb, cs.ta} {
			if t, ok := tf.byID[c.id]; ok {
				ex.orderSkip[t.sym] = true
			}
		}
		for _, p := range c.plants {
			ex.accounted[p] = true
		}
	}
	owned := func(c *typeCheckedSide) func(types.Object) bool {
		keyer := newSymbolicKeyer(c, map[string]string{})
		return func(obj types.Object) bool { return cs.accepted[keyer.key(obj)] }
	}
	maps.Copy(ex.accounted, deletedFilesOf(bc, before, after, owned(bc)))
	maps.Copy(ex.accounted, deletedFilesOf(ac, after, before, owned(ac)))
	return ex
}
