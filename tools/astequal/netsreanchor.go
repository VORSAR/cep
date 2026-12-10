package main

import (
	"fmt"
	"go/ast"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// compareReanchor is rule N's schema-2 part: the pairs of every committed schema-2 map, each nets edit checked to be
// one, and every Go net naming a test at the after side. It judges the pkg, test and subtest fields a re-anchor edits;
// a py edit is gate/bench/renamecheck.py's and is printed, and rule N (compareRuleN) judges every other field.
func compareReanchor(_, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	pairs, refused := committedReanchorPairs(before)
	if len(refused) > 0 {
		return ex, nil, nil, refused
	}
	beforeNets, afterNets := netsByID(before.files[netsFile]), netsByID(after.files[netsFile])
	edits := map[string][]int{} // a net's id → the indices of its Go field edits, in map order
	var ids []string
	for i, e := range m.edits {
		switch {
		case e.file != netsFile || e.field != "py" && !isReanchorGoField(e.field):
		case e.field == "py":
			printed = append(printed, "re-anchor: net "+e.net+": py judged by gate/bench/renamecheck.py")
		default:
			if edits[e.net] == nil {
				ids = append(ids, e.net)
			}
			edits[e.net] = append(edits[e.net], i)
		}
	}
	for _, id := range ids {
		net := reanchoredNet{id: id, indices: edits[id], before: beforeNets[id], after: afterNets[id]}
		netDiffer, netRefused := net.judge(m, pairs)
		differ, refused = append(differ, netDiffer...), append(refused, netRefused...)
	}
	if len(refused) > 0 {
		return ex, nil, nil, refused
	}
	return ex, printed, append(differ, netsNamingNoTest(ac, decodedNets(after.files[netsFile]))...), nil
}

// isReanchorGoField reports the net fields a re-anchor's Go proof judges: where a Go net's test runs.
func isReanchorGoField(field string) bool {
	return field == "pkg" || field == "test" || field == "subtest"
}

// isReanchorJudgedField reports the net fields rule N leaves to a re-anchor's own proofs, the Go ones and py.
func isReanchorJudgedField(field string) bool { return field == "py" || isReanchorGoField(field) }

// netTarget is the test a Go net runs: its pkg (a directory), test and subtest ("" for none).
type netTarget struct{ pkg, test, subtest string }

// String is the target as go:<pkg>.<test>[/<subtest>].
func (t netTarget) String() string {
	s := "go:" + t.pkg + "." + t.test
	if t.subtest != "" {
		s += "/" + t.subtest
	}
	return s
}

// field is the target's value of a re-anchor's Go field.
func (t netTarget) field(name string) string {
	switch name {
	case "pkg":
		return t.pkg
	case "test":
		return t.test
	}
	return t.subtest
}

// withField is the target with a re-anchor's Go field set to value.
func (t netTarget) withField(name, value string) netTarget {
	switch name {
	case "pkg":
		t.pkg = value
	case "test":
		t.test = value
	default:
		t.subtest = value
	}
	return t
}

// netTargetOf is a decoded net's target.
func netTargetOf(net *jsonObject) netTarget {
	return netTarget{pkg: net.stringAt("pkg"), test: net.stringAt("test"), subtest: net.stringAt("subtest")}
}

// netsByID is a gate/nets.json's nets by id; none when it does not decode.
func netsByID(nets []byte) map[string]*jsonObject {
	byID := map[string]*jsonObject{}
	for _, net := range decodedNets(nets) {
		byID[net.stringAt("id")] = net
	}
	return byID
}

// reanchoredNet is one net a re-anchor edits: its id, the indices of its Go field edits in the map, in order, and
// the net at each side (nil where absent).
type reanchoredNet struct {
	id            string
	indices       []int
	before, after *jsonObject
}

// judge checks the net's Go field edits: each edit's from is the field's value before it, the target before → the
// target the edits make is a pair of the committed maps, and the after side holds what the edits make.
func (n reanchoredNet) judge(m *renameMap, pairs reanchorPairs) (differ, refused []string) {
	if n.before == nil {
		e := m.edits[n.indices[0]]
		return nil, []string{fmt.Sprintf(`edits[%d]: "%s" not found in net %s %s`, n.indices[0], e.from, n.id,
			e.field)}
	}
	from := netTargetOf(n.before)
	to, refused := n.edited(m, from)
	if len(refused) == 0 && !pairs.allows(from, to) {
		refused = append(refused, fmt.Sprintf("edits[%d]: net %s: %s -> %s is not a rename, move or split of a "+
			"committed map", n.indices[0], n.id, from, to))
	}
	if len(refused) > 0 || n.after == nil {
		return nil, refused
	}
	for _, field := range []string{"pkg", "test", "subtest"} {
		if got := netTargetOf(n.after).field(field); got != to.field(field) {
			differ = append(differ, fmt.Sprintf("net %s: %s: %s → %s, want %s", n.id, field,
				netsValueJSON(n.before, field), netsValueJSON(n.after, field), appendLawJSON(nil, to.field(field))))
		}
	}
	return differ, nil
}

// edited is the target from with the net's edits applied in order, refusing an edit whose from is not the field's
// value before it and one whose field the after side leaves unchanged.
func (n reanchoredNet) edited(m *renameMap, from netTarget) (to netTarget, refused []string) {
	to = from
	for _, i := range n.indices {
		e := m.edits[i]
		switch {
		case to.field(e.field) != e.from:
			refused = append(refused, fmt.Sprintf(`edits[%d]: "%s" not found in net %s %s`, i, e.from, n.id, e.field))
		case n.after != nil && n.after.stringAt(e.field) == from.field(e.field):
			refused = append(refused, fmt.Sprintf("edits[%d]: listed but %s.%s is unchanged", i, n.id, e.field))
		}
		to = to.withField(e.field, e.to)
	}
	return to, refused
}

// netsNamingNoTest is a line for each Go net (one with pkg and test) whose test is no test function of a _test.go file
// of its pkg directory at the side c.
func netsNamingNoTest(c *typeCheckedSide, nets []*jsonObject) []string {
	tests := testFunctionsByDir(c)
	var differ []string
	for _, net := range nets {
		if t := netTargetOf(net); net.has("pkg") && net.has("test") && !tests[[2]string{t.pkg, t.test}] {
			differ = append(differ, fmt.Sprintf("net %s: go:%s.%s names no test at the after side",
				net.stringAt("id"), t.pkg, t.test))
		}
	}
	return differ
}

// testFunctionsByDir holds (directory, name) for each test function go test runs in a _test.go file of the side c.
func testFunctionsByDir(c *typeCheckedSide) map[[2]string]bool {
	tests := map[[2]string]bool{}
	for name, f := range c.files {
		if !strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && isRunTestName(fn.Name.Name) {
				tests[[2]string{path.Dir(name), fn.Name.Name}] = true
			}
		}
	}
	return tests
}

// reanchorPairs are the moves of tests the committed maps make: names (a go rename of a test function, a Go move of
// one) keep the subtest; splits (a changed entry's successors) leave it free; subtests (a literals entry with a test
// key) change it under one test.
type reanchorPairs struct {
	names, splits map[[2]string][][2]string // (dir, test) → (dir, test)
	subtests      map[netTarget][]netTarget
}

// committedReanchorPairs are the pairs of every schema-2 map the before side tracks; a map that does not load is
// refused.
func committedReanchorPairs(before side) (reanchorPairs, []string) {
	pairs := reanchorPairs{names: map[[2]string][][2]string{}, splits: map[[2]string][][2]string{},
		subtests: map[netTarget][]netTarget{}}
	var refused []string
	for _, name := range slices.Sorted(maps.Keys(before.files)) {
		if dir, schema, ok := mapDirOf(name); !ok || schema != 2 || path.Dir(name)+"/" != dir {
			continue
		}
		m, err := loadMap(name, before.files[name])
		if err != nil {
			refused = append(refused, "re-anchor: "+err.Error())
			continue
		}
		pairs.addNames(m, before.module)
		pairs.addLiterals(m, before.module)
		pairs.addSplits(m, before.module)
	}
	return pairs, refused
}

// addNames adds a map's go renames of test functions and its Go moves of them.
func (p reanchorPairs) addNames(m *renameMap, module string) {
	for _, e := range m.goNames {
		if len(e.path.scope) == 1 && !e.path.hasLocal && isRunTestName(e.path.lastName()) {
			dir := moduleDirOf(e.pkg, module)
			p.add(p.names, [2]string{dir, e.path.lastName()}, [2]string{dir, e.to})
		}
	}
	for _, mv := range m.moves {
		for _, name := range movedTestFunctions(mv) {
			p.add(p.names, [2]string{mv.from, name}, [2]string{mv.to, name})
		}
	}
}

// movedTestFunctions are the test functions a Go move's decls name; none for a Python move.
func movedTestFunctions(mv testMove) []string {
	var names []string
	for _, decl := range mv.decls {
		if o, ok := parseTestObject(decl); ok && mv.isGoMove() && o.member == "" && isRunTestName(o.name) {
			names = append(names, o.name)
		}
	}
	return names
}

// addLiterals adds a map's subtest pairs: each literals entry with a test key, its decoded from → to under each test.
func (p reanchorPairs) addLiterals(m *renameMap, module string) {
	for _, l := range m.literals {
		for _, id := range l.tests {
			if t, ok := testTargetOf(id, module); ok {
				from, to := t.withField("subtest", unquotedText(l.from)), t.withField("subtest", unquotedText(l.to))
				p.subtests[from] = append(p.subtests[from], to)
			}
		}
	}
}

// addSplits adds a map's changed entries with into: the test → each successor.
func (p reanchorPairs) addSplits(m *renameMap, module string) {
	for _, c := range m.changed {
		t, ok := testTargetOf(c.id, module)
		for _, into := range c.into {
			if succ, isGo := testTargetOf(into, module); ok && isGo {
				p.add(p.splits, [2]string{t.pkg, t.test}, [2]string{succ.pkg, succ.test})
			}
		}
	}
}

// add adds the pair from → to to one of the pair maps.
func (reanchorPairs) add(pairs map[[2]string][][2]string, from, to [2]string) {
	pairs[from] = append(pairs[from], to)
}

// reanchorStep is a target the committed maps reach; free once a split was followed (any subtest of it).
type reanchorStep struct {
	at   netTarget
	free bool
}

// allows reports whether the committed maps take the target from to the target to in one or more steps: a name pair
// keeps the subtest, a split leaves it free, a subtest pair changes it.
func (p reanchorPairs) allows(from, to netTarget) bool {
	seen := map[reanchorStep]bool{}
	queue := []reanchorStep{{at: from}}
	for len(queue) > 0 {
		step := queue[0]
		queue = queue[1:]
		for _, n := range p.next(step) {
			if n.at.pkg == to.pkg && n.at.test == to.test && (n.free || n.at.subtest == to.subtest) {
				return true
			}
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return false
}

// next are the steps one pair takes from step.
func (p reanchorPairs) next(step reanchorStep) []reanchorStep {
	key := [2]string{step.at.pkg, step.at.test}
	var next []reanchorStep
	for _, n := range p.names[key] {
		next = append(next, reanchorStep{at: netTarget{pkg: n[0], test: n[1], subtest: step.at.subtest},
			free: step.free})
	}
	for _, n := range p.splits[key] {
		next = append(next, reanchorStep{at: netTarget{pkg: n[0], test: n[1]}, free: true})
	}
	if !step.free {
		for _, n := range p.subtests[step.at] {
			next = append(next, reanchorStep{at: n})
		}
	}
	return next
}

// testTargetOf is a go: test id's target in the module: its import path's directory and its name.
func testTargetOf(id, module string) (netTarget, bool) {
	t, ok := parseTestID(id)
	if !ok || t.lang != "go" {
		return netTarget{}, false
	}
	return netTarget{pkg: moduleDirOf(t.pkg, module), test: t.name}, true
}

// moduleDirOf is the module-relative directory of an import path, an external test package's folded into its
// directory's ("." for the module's root package).
func moduleDirOf(importPath, module string) string {
	importPath = strings.TrimSuffix(importPath, "_test")
	if importPath == module {
		return "."
	}
	return strings.TrimPrefix(importPath, module+"/")
}

// unquotedText is a literals entry's text decoded when it is a quoted Go string, else as written.
func unquotedText(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}
