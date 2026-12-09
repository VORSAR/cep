package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// repeatItem is a moved test's race-repeat row item as K5 prints it: the largest --repeat count of the race rows
// holding the test's directory, and those rows' tiers.
func repeatItem(count int, tiers []string) string {
	return fmt.Sprintf("race-repeat count=%d tiers=%v", count, tiers)
}

// deferredRepeatLine is the line K5 prints with exit 0 when a test's first move into a test package that has no
// --repeat row yet leaves its race-repeat item (item) unmet at toDir; the ledger holds the deferral, and the next
// commit must register the row.
func deferredRepeatLine(fromID, toID, item, toDir string) string {
	return fmt.Sprintf("rows %s -> %s: %s deferred: %s has no --repeat row yet; the next commit registers one",
		fromID, toID, item, toDir)
}

// rowPrograms are the programs a go-scope row may run, each with the item it gives a test its packages hold: race,
// unit and cpu by kind, gotest by row id; the coverage program is printed; the others run no test.
var rowPrograms = map[string]string{
	"gate/runner/rows/race.py":    "race",
	"gate/runner/rows/unit.py":    "unit",
	"gate/runner/rows/cpu.py":     "cpu",
	"gate/runner/rows/gotest.py":  "gotest",
	"gate/coverage/main.py":       "coverage",
	"gate/runner/rows/apidiff.py": "",
	"gate/runner/rows/docsync.py": "",
	"./tools/apipartition":        "",
}

// raceStressTimeout is race.py's go timeout of a --repeat row with no --timeout (gate/runner/rows/race.py's
// STRESS_TIMEOUT_MIN).
const raceStressTimeout = "25m"

// gateRow is one registry row as the row kinds read it.
type gateRow struct {
	id, program string
	scope       []string // expected_scope after its kind
	git         bool     // a git-scope row: scope holds pathspecs
	goScope     bool     // a go-scope row: scope holds go package arguments, and its program must be known
	flags       []string // the command's arguments after the program
	tiers       []string
}

// gateFiles are one side's gate files as the row kinds read them.
type gateFiles struct {
	rows    []gateRow
	timing  []*jsonObject // gate/timing.json's go entries
	law     []*jsonObject // gate/law.json's instruments
	nets    []*jsonObject // gate/nets.json's nets
	refused []string
}

// readGateFiles decodes the side's gate/registry.json, gate/timing.json, gate/law.json and gate/nets.json, each
// absent one empty; a file that does not decode, or holds a key twice, is refused.
func readGateFiles(s side) gateFiles {
	var g gateFiles
	read := func(name string) *jsonObject {
		data, ok := s.files[name]
		if !ok {
			return &jsonObject{vals: map[string]any{}}
		}
		top, msg := decodeMap(data)
		if msg != "" {
			g.refused = append(g.refused, fmt.Sprintf("rows: %s: %s", name, msg))
			return &jsonObject{vals: map[string]any{}}
		}
		return top
	}
	for _, v := range read("gate/registry.json").listAt("rows") {
		if row, ok := v.(*jsonObject); ok {
			g.rows = append(g.rows, newGateRow(row))
		}
	}
	g.timing = objects(read("gate/timing.json").listAt("go"))
	g.law = objects(read("gate/law.json").listAt("instruments"))
	g.nets = objects(read("gate/nets.json").listAt("nets"))
	return g
}

// objects are the objects of a JSON array.
func objects(list []any) []*jsonObject {
	var out []*jsonObject
	for _, v := range list {
		if o, ok := v.(*jsonObject); ok {
			out = append(out, o)
		}
	}
	return out
}

// newGateRow reads a registry row: its program is the script after python3.15's flags, the tool after go run, or
// the command's first word.
func newGateRow(row *jsonObject) gateRow {
	r := gateRow{id: row.stringAt("id"), tiers: stringsOf(row.listAt("tiers"))}
	if scope := stringsOf(row.listAt("expected_scope")); len(scope) > 0 {
		r.git, r.goScope, r.scope = scope[0] == "git", scope[0] == "go", scope[1:]
	}
	command := stringsOf(row.listAt("command"))
	switch {
	case len(command) > 2 && command[0] == "go" && command[1] == "run":
		r.program, r.flags = command[2], command[3:]
	case len(command) > 0 && strings.HasPrefix(command[0], "python"):
		for i, w := range command[1:] {
			if strings.HasSuffix(w, ".py") {
				r.program, r.flags = w, command[i+2:]
				break
			}
		}
	case len(command) > 0:
		r.program, r.flags = command[0], command[1:]
	}
	return r
}

// stringsOf are the strings of a JSON array.
func stringsOf(list []any) []string {
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// flagValue is the value of the flag --name=<v> (or -name <v>) among flags; "" when absent.
func flagValue(flags []string, name string) string {
	for i, f := range flags {
		if v, ok := strings.CutPrefix(f, name+"="); ok {
			return v
		}
		if f == name && i+1 < len(flags) {
			return flags[i+1]
		}
	}
	return ""
}

// expandPackages expands a go package argument at the side s to the import paths of the module's packages it names,
// sorted: the side's units are go list's listing of the module, so ./... is every package go runs (testdata, _x and
// a nested module are not among them), ./x/... is x and every package below it, and ./x or . is that package alone.
func expandPackages(s side, arg string) []string {
	base, all := packagePattern(s.module, arg)
	held := map[string]bool{}
	for _, u := range s.units {
		p := u.path
		if u.variant != u.path {
			p = strings.TrimSuffix(p, "_test")
		}
		if p == base || all && (strings.HasPrefix(p, base+"/") || base == s.module) {
			held[p] = true
		}
	}
	return slices.Sorted(maps.Keys(held))
}

// packagePattern is a go package argument's base import path and whether it names every package below the base
// (a /... pattern).
func packagePattern(module, arg string) (base string, all bool) {
	pattern, all := strings.CutSuffix(arg, "/...")
	if arg == "./..." || arg == "..." {
		pattern, all = ".", true
	}
	if strings.HasPrefix(pattern, module) {
		return pattern, all
	}
	rel := strings.TrimPrefix(path.Clean(pattern), "./")
	if rel == "." || rel == "" {
		return module, all
	}
	return module + "/" + rel, all
}

// rowItems is R(side, d, N): its items by kind, each item's text after its kind; and what K5 prints of the side.
type rowItems struct {
	items     map[string][]string
	repeatRow string // the race-repeat row with the largest count, for the timeout line
	timeout   string // that row's go timeout
	repeatN   int
	repeatT   []string
	coverage  bool     // coverage-inclusion measures d
	nets      []string // the ids of the nets naming the test
}

// rowItemsOf reads R(side, d, N) from g: dir is d's import path, file the test's file at the side.
func rowItemsOf(s side, g gateFiles, d, n, file string) rowItems {
	r := rowItems{items: map[string][]string{}}
	dirPath := moduleImportPath(s.module, d)
	tiersOf := map[string][]string{}
	for _, row := range g.rows {
		if row.git {
			if pathspecsHold(row.scope, file) {
				r.items["file "+row.id] = append(r.items["file "+row.id], row.id)
			}
			continue
		}
		kind, known := rowPrograms[row.program] // a go-scope row's unknown program is refused by unknownProgramRefusals
		if !known || kind == "" || !rowHolds(s, row, dirPath) {
			continue
		}
		r.addRowItem(kind, row, n, tiersOf)
	}
	for kind, tiers := range tiersOf {
		r.items[kind] = []string{fmt.Sprintf("tiers=%v", sortedUnique(tiers))}
	}
	if r.repeatN > 0 {
		r.items["race-repeat"] = []string{fmt.Sprintf("count=%d tiers=%v", r.repeatN, sortedUnique(r.repeatT))}
	}
	r.addEntries(g, d, n)
	return r
}

// addRowItem takes a go-scope row holding the test's directory into R.
func (r *rowItems) addRowItem(kind string, row gateRow, n string, tiersOf map[string][]string) {
	switch {
	case kind == "coverage":
		r.coverage = r.coverage || row.id == "coverage-inclusion"
	case kind == "gotest":
		if re, err := regexp.Compile(firstRunElement(flagValue(row.flags, "-run"))); err == nil && re.MatchString(n) {
			r.items["gotest "+row.id] = append(r.items["gotest "+row.id], row.id)
		}
	case kind == "race" && flagValue(row.flags, "--repeat") != "":
		r.addRepeat(row)
	default:
		tiersOf[kind] = append(tiersOf[kind], row.tiers...)
	}
}

// addRepeat takes a race.py --repeat row into R: its tiers join the item's, and the row with the largest count (the
// first by id among equals) gives the count and the go timeout.
func (r *rowItems) addRepeat(row gateRow) {
	count, _ := strconv.Atoi(flagValue(row.flags, "--repeat"))
	r.repeatT = append(r.repeatT, row.tiers...)
	if count > r.repeatN || count == r.repeatN && row.id < r.repeatRow {
		r.repeatN, r.repeatRow = count, row.id
		r.timeout = cmp.Or(flagValue(row.flags, "--timeout"), raceStressTimeout)
	}
}

// addEntries takes the timing entries, law instruments and nets naming test n of directory d into R.
func (r *rowItems) addEntries(g gateFiles, d, n string) {
	for _, e := range g.timing {
		if e.stringAt("pkg") == d && e.stringAt("test") == n {
			r.items["timing"] = append(r.items["timing"], fmt.Sprintf("count=%s timeout_s=%s", e.vals["count"],
				e.vals["timeout_s"]))
		}
	}
	for _, in := range g.law {
		if in.stringAt("go_test") == d+"."+n {
			id := in.stringAt("id")
			r.items["law "+id] = append(r.items["law "+id], id)
		}
	}
	for _, net := range g.nets {
		if net.stringAt("pkg") == d && net.stringAt("test") == n {
			r.nets = append(r.nets, net.stringAt("id"))
		}
	}
}

// sortedUnique is xs sorted with each value once.
func sortedUnique(xs []string) []string { return slices.Compact(slices.Sorted(slices.Values(xs))) }

// moduleImportPath is the import path of the module-relative directory d.
func moduleImportPath(module, d string) string {
	if d == "." {
		return module
	}
	return module + "/" + d
}

// rowHolds reports whether a go-scope row's packages, each expanded at the side, hold the import path dirPath.
func rowHolds(s side, row gateRow, dirPath string) bool {
	for _, arg := range row.scope {
		if slices.Contains(expandPackages(s, arg), dirPath) {
			return true
		}
	}
	return false
}

// pathspecsHold reports whether git pathspecs hold the repo path p: some include spec matches and no exclude spec
// does; a :(glob) spec matches as a glob whose ** spans directories, a plain spec matches the path or a directory
// above it.
func pathspecsHold(specs []string, p string) bool {
	held := false
	for _, spec := range specs {
		magic, pattern := "", spec
		if rest, ok := strings.CutPrefix(spec, ":("); ok {
			magic, pattern, _ = strings.Cut(rest, ")")
		}
		words := strings.Split(magic, ",")
		matched := pattern == p || strings.HasPrefix(p, strings.TrimSuffix(pattern, "/")+"/")
		if slices.Contains(words, "glob") {
			matched = globMatch(pattern, p)
		}
		switch {
		case matched && slices.Contains(words, "exclude"):
			return false
		case matched:
			held = true
		}
	}
	return held
}

// globMatch matches a slash-separated glob against p: ** matches any number of path elements, every other element
// as path.Match does.
func globMatch(pattern, p string) bool {
	pe, ne := strings.Split(pattern, "/"), strings.Split(p, "/")
	var match func(i, j int) bool
	match = func(i, j int) bool {
		switch {
		case i == len(pe):
			return j == len(ne)
		case pe[i] == "**":
			for k := j; k <= len(ne); k++ {
				if match(i+1, k) {
					return true
				}
			}
			return false
		case j == len(ne):
			return false
		}
		ok, _ := path.Match(pe[i], ne[j])
		return ok && match(i+1, j+1)
	}
	return match(0, 0)
}

// rowMovedTest is one moved test function of a move: its name, its directories and its files at each side.
type rowMovedTest struct {
	name, from, to        string
	beforeFile, afterFile string
}

// rowMovedTests are the test functions (not TestMain) a move's decls name, each with its file at both sides.
func rowMovedTests(bc, ac *typeCheckedSide, mv testMove) []rowMovedTest {
	var tests []rowMovedTest
	for _, d := range mv.decls {
		o, ok := parseTestObject(d)
		if !ok || o.member != "" || !isRunTestName(o.name) {
			continue
		}
		mt := rowMovedTest{name: o.name, from: mv.from, to: mv.to}
		if obj := lookupTestObject(bc, o); obj != nil {
			mt.beforeFile = bc.fset.Position(obj.Pos()).Filename
		}
		for _, pkg := range packagesDeclaring(ac, mv.to, o) {
			if obj := lookupTestObject(ac, testObject{dir: mv.to, pkg: pkg, name: o.name}); obj != nil {
				mt.afterFile = ac.fset.Position(obj.Pos()).Filename
			}
		}
		tests = append(tests, mt)
	}
	return tests
}

// moveRowLines is K5's row kinds for every Go moves entry: R(before, from, N) against R(after, to, N) for each moved
// test N, a failing item a difference but for the first move into a new test package, whose missing race-repeat item
// is deferred; the go timeouts of the race-repeat rows, leaving coverage-inclusion's scope and each net to re-anchor
// are printed. A go-scope row running a program K5 does not know is refused.
func moveRowLines(bc, ac *typeCheckedSide, before, after side, m *renameMap) (printed, differ, refused []string) {
	gb, ga := readGateFiles(before), readGateFiles(after)
	refused = slices.Concat(gb.refused, ga.refused)
	refused = append(refused, unknownProgramRefusals(gb, ga)...)
	if len(refused) > 0 {
		return nil, nil, refused
	}
	for _, mv := range m.moves {
		newPackage := !holdsTestBefore(bc, mv.to)
		for _, mt := range rowMovedTests(bc, ac, mv) {
			p, d := mt.compare(before, after, gb, ga, newPackage)
			printed, differ = append(printed, p...), append(differ, d...)
		}
	}
	return printed, differ, nil
}

// unknownProgramRefusals refuse each go-scope row of either side whose program K5 does not know, each once, sorted;
// a row of another scope kind (git, go-vet-units) runs no go test over packages, so its program is not refused.
func unknownProgramRefusals(gb, ga gateFiles) []string {
	var refused []string
	for _, g := range []gateFiles{gb, ga} {
		for _, row := range g.rows {
			if _, known := rowPrograms[row.program]; row.goScope && !known {
				refused = append(refused, fmt.Sprintf("rows: %s runs %s, which K5 does not know; add it to the item "+
					"table", row.id, row.program))
			}
		}
	}
	slices.Sort(refused)
	return slices.Compact(refused)
}

// holdsTestBefore reports whether the before side declares a test function other than TestMain in a test file of
// dir; it reads each name from the type information, so a tree the compare has rewritten to keys reads alike.
func holdsTestBefore(c *typeCheckedSide, dir string) bool {
	for name, f := range c.files {
		if path.Dir(name) != dir || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		info := c.typeInfoOfFile(name)
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && info.Defs[fd.Name] != nil &&
				isRunTestName(info.Defs[fd.Name].Name()) {
				return true
			}
		}
	}
	return false
}

// compare is one moved test's rows: each item kind but the nets, before against after.
func (mt rowMovedTest) compare(before, after side, gb, ga gateFiles, newPackage bool) (printed, differ []string) {
	rb := rowItemsOf(before, gb, mt.from, mt.name, mt.beforeFile)
	ra := rowItemsOf(after, ga, mt.to, mt.name, mt.afterFile)
	fromID := "go:" + moduleImportPath(before.module, mt.from) + "." + mt.name
	toID := "go:" + moduleImportPath(after.module, mt.to) + "." + mt.name
	failing := failingKinds(rb, ra)
	if newPackage && slices.Equal(failing, []string{"race-repeat"}) && len(ra.items["race-repeat"]) == 0 {
		printed = append(printed, deferredRepeatLine(fromID, toID, repeatItem(rb.repeatN, sortedUnique(rb.repeatT)),
			mt.to))
		failing = nil
	}
	for _, kind := range failing {
		differ = append(differ, fmt.Sprintf("rows %s -> %s: %s: before %s; after %s", fromID, toID, kind,
			listText(rb.items[kind]), listText(ra.items[kind])))
	}
	return append(printed, mt.printedLines(rb, ra, fromID, toID)...), differ
}

// failingKinds are the item kinds of either side, sorted, whose comparison fails.
func failingKinds(rb, ra rowItems) []string {
	kinds := slices.AppendSeq(slices.Collect(maps.Keys(rb.items)), maps.Keys(ra.items))
	return slices.DeleteFunc(sortedUnique(kinds), func(kind string) bool { return itemHolds(kind, rb, ra) })
}

// printedLines are what K5 prints of a moved test's rows, never a difference: the race-repeat rows' go timeouts,
// leaving coverage-inclusion's scope, and each net that names the test before.
func (mt rowMovedTest) printedLines(rb, ra rowItems, fromID, toID string) []string {
	var printed []string
	if rb.repeatN > 0 && ra.repeatN > 0 {
		printed = append(printed, fmt.Sprintf("race-repeat timeout: before %s (%s), after %s (%s)", rb.timeout,
			rb.repeatRow, ra.timeout, ra.repeatRow))
	}
	if rb.coverage && !ra.coverage {
		printed = append(printed, fmt.Sprintf("coverage: coverage-inclusion measured %s with this test before and "+
			"does not measure %s", mt.from, mt.to))
	}
	for _, id := range rb.nets {
		printed = append(printed, fmt.Sprintf("re-anchor: net %s names %s; it must name %s", id, fromID, toID))
	}
	return printed
}

// listText prints an item list as [a b].
func listText(items []string) string { return "[" + strings.Join(items, " ") + "]" }

// itemHolds reports whether a kind's items compare as the item table says: race, unit and cpu present before mean
// present after with tiers at least before's; race-repeat also with a count at least before's; every other kind
// (by id, timing, law) equal.
func itemHolds(kind string, rb, ra rowItems) bool {
	b, a := rb.items[kind], ra.items[kind]
	switch kind {
	case "race", "unit", "cpu":
		return len(b) == 0 || len(a) > 0 && tiersCover(a[0], b[0])
	case "race-repeat":
		return len(b) == 0 || ra.repeatN >= rb.repeatN && len(a) > 0 && supersetOf(ra.repeatT, rb.repeatT)
	}
	return slices.Equal(b, a)
}

// tiersCover reports whether the tiers=[…] text a holds every tier of b.
func tiersCover(a, b string) bool {
	parse := func(s string) []string {
		return strings.Fields(strings.Trim(strings.TrimPrefix(s, "tiers="), "[]"))
	}
	return supersetOf(parse(a), parse(b))
}

// supersetOf reports whether a holds every value of b.
func supersetOf(a, b []string) bool {
	return !slices.ContainsFunc(b, func(x string) bool { return !slices.Contains(a, x) })
}
