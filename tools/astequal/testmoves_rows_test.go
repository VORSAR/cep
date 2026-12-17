package main

import (
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// TestDeferredLineMatchesTheGolden pins the deferral line's form, which the test ledger parses: the first move of a
// root test into the scenario package, whose race-repeat item waits for the next commit's row.
func TestDeferredLineMatchesTheGolden(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile("testdata/lines/deferred.txt")
	if err != nil {
		t.Fatal(err)
	}
	const name = "TestTwoInPredicatesAgreeUnderUpserts"
	line := "astequal: " + deferredRepeatLine("go:github.com/vorsar/cep."+name,
		"go:github.com/vorsar/cep/conformance/scenario."+name, repeatItem(20, []string{"nightly"}),
		"conformance/scenario") + "\n"
	if line != string(golden) {
		t.Fatalf("deferral line\n %q\nwant the golden\n %q", line, golden)
	}
}

// cepModule is the module path the row cases' fixtures declare, the one the map's ids and the goldens name.
const cepModule = "github.com/vorsar/cep"

// cepSide builds a side of module cepModule from path, source pairs as go list would give its units: each
// directory's package, its in-package test variant and its external test package; files that are not Go are files
// of the side only.
func cepSide(t *testing.T, pairs ...string) side {
	t.Helper()
	s := side{files: map[string][]byte{}, tracked: map[string]bool{}, external: exportImporter(token.NewFileSet()),
		module: cepModule}
	type dirFiles struct{ plain, inTest, extTest []string }
	dirs := map[string]*dirFiles{}
	for i := 0; i < len(pairs); i += 2 {
		name, src := pairs[i], pairs[i+1]
		s.files[name], s.tracked[name] = []byte(src), true
		if !strings.HasSuffix(name, ".go") || strings.Contains(name, "testdata/") || strings.HasPrefix(name, "_") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.PackageClauseOnly)
		if err != nil {
			t.Fatalf("cepSide: %v", err)
		}
		d := dirs[path.Dir(name)]
		if d == nil {
			d = &dirFiles{}
			dirs[path.Dir(name)] = d
		}
		switch {
		case !strings.HasSuffix(name, "_test.go"):
			d.plain = append(d.plain, name)
		case strings.HasSuffix(f.Name.Name, "_test"):
			d.extTest = append(d.extTest, name)
		default:
			d.inTest = append(d.inTest, name)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		d, p := dirs[dir], cepModule+"/"+dir
		if dir == "." {
			p = cepModule
		}
		if len(d.plain) > 0 {
			s.units = append(s.units, unit{path: p, variant: p, files: slices.Sorted(slices.Values(d.plain))})
		}
		if len(d.inTest) > 0 {
			files := slices.Sorted(slices.Values(append(slices.Clone(d.plain), d.inTest...)))
			s.units = append(s.units, unit{path: p, variant: p + " [" + p + ".test]", files: files})
		}
		if len(d.extTest) > 0 {
			s.units = append(s.units, unit{path: p + "_test", variant: p + "_test [" + p + ".test]",
				files: slices.Sorted(slices.Values(d.extTest))})
		}
	}
	return s
}

// rowLines type-checks both sides and runs the row kinds of m over them.
func rowLines(t *testing.T, m *renameMap, before, after []string) (printed, differ, refused []string) {
	t.Helper()
	fset := token.NewFileSet()
	b, a := cepSide(t, before...), cepSide(t, after...)
	b.external, a.external = exportImporter(fset), exportImporter(fset)
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	return moveRowLines(bc, ac, b, a, m)
}

// testFileOf is a test file of package pkg declaring the named test functions with empty bodies.
func testFileOf(pkg string, names ...string) string {
	src := "package " + pkg + "\n\nimport \"testing\"\n"
	for _, n := range names {
		if n == "TestMain" {
			src += "\nfunc TestMain(m *testing.M) { m.Run() }\n"
			continue
		}
		src += "\nfunc " + n + "(t *testing.T) {}\n"
	}
	return src
}

// registry is gate/registry.json holding rows.
func registry(rows ...string) string {
	return `{"schema": 1, "rows": [` + strings.Join(rows, ", ") + "]}\n"
}

// goRow is a go-scope registry row running program with flags over pkgs.
func goRow(id, tiers, program string, flags []string, pkgs ...string) string {
	q := func(xs []string) string {
		out := make([]string, len(xs))
		for i, x := range xs {
			out[i] = `"` + x + `"`
		}
		return strings.Join(out, ", ")
	}
	command := slices.Concat([]string{"python3.15", "-I", "-B", "-X", "utf8", program}, flags, pkgs)
	return `{"id": "` + id + `", "tiers": [` + tiers + `], "expected_scope": ["go", ` + q(pkgs) + `], "command": [` +
		q(command) + `]}`
}

// raceRepeat is a race.py --repeat row over pkg.
func raceRepeat(id string, n string, timeout string, pkg string) string {
	flags := []string{"--repeat=" + n}
	if timeout != "" {
		flags = append(flags, "--timeout="+timeout)
	}
	return goRow(id, `"nightly"`, "gate/runner/rows/race.py", flags, pkg)
}

// moveAB moves internal/a's TestMoved to internal/b, each directory keeping a test of its own; gate are the gate files
// at each side (path, source pairs).
func moveAB(t *testing.T, beforeGate, afterGate []string) (printed, differ, refused []string) {
	t.Helper()
	before := slices.Concat([]string{
		"internal/a/a_test.go", testFileOf("a", "TestKeepA", "TestMoved"),
		"internal/b/b_test.go", testFileOf("b", "TestKeepB"),
	}, beforeGate)
	after := slices.Concat([]string{
		"internal/a/a_test.go", testFileOf("a", "TestKeepA"),
		"internal/b/b_test.go", testFileOf("b", "TestKeepB"),
		"internal/b/moved_test.go", testFileOf("b", "TestMoved"),
	}, afterGate)
	m := &renameMap{schema: 2, moves: []testMove{{from: "internal/a", to: "internal/b",
		decls: []string{"internal/a/a.TestMoved"}}}}
	return rowLines(t, m, before, after)
}

const movedAB = "rows go:github.com/vorsar/cep/internal/a.TestMoved -> go:github.com/vorsar/cep/internal/b.TestMoved: "

// wantRows fails unless the lines are exactly the wanted ones.
func wantRows(t *testing.T, printed, differ, refused, wantPrinted, wantDiffer, wantRefused []string) {
	t.Helper()
	if !slices.Equal(printed, wantPrinted) || !slices.Equal(differ, wantDiffer) || !slices.Equal(refused, wantRefused) {
		t.Fatalf("printed %q, differ %q, refused %q;\nwant printed %q, differ %q, refused %q", printed, differ, refused,
			wantPrinted, wantDiffer, wantRefused)
	}
}

func TestMoveBetweenTwoPackagesEachWithItsOwnRepeatRowIsEqual(t *testing.T) {
	t.Parallel()
	g := registry(raceRepeat("race-stress-a", "20", "5m", "./internal/a"),
		raceRepeat("race-stress-b", "20", "5m", "./internal/b"))
	printed, differ, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, printed, differ, refused,
		[]string{"race-repeat timeout: before 5m (race-stress-a), after 5m (race-stress-b)"}, nil, nil)
}

func TestMoveOntoAWeakerRepeatRowDiffers(t *testing.T) {
	t.Parallel()
	g := registry(raceRepeat("race-stress-a", "20", "5m", "./internal/a"),
		raceRepeat("race-stress-b", "5", "5m", "./internal/b"))
	_, differ, _ := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, differ, nil, nil,
		[]string{movedAB + "race-repeat: before [count=20 tiers=[nightly]]; after [count=5 tiers=[nightly]]"}, nil)
}

func TestMoveOntoARepeatRowWithALowerTimeoutIsEqual(t *testing.T) {
	t.Parallel()
	g := registry(raceRepeat("race-stress-a", "20", "55m", "./internal/a"),
		raceRepeat("race-stress-b", "20", "", "./internal/b"))
	printed, differ, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, printed, differ, refused,
		[]string{"race-repeat timeout: before 55m (race-stress-a), after 25m (race-stress-b)"}, nil, nil)
}

func TestRowsThatDoNotRunTheTestAreNotCompared(t *testing.T) {
	t.Parallel()
	before := registry(goRow("baseline", `"T2"`, "gate/runner/rows/gotest.py", []string{"-run", "^TestBaseline$"},
		"./internal/a"), goRow("apidiff", `"T4"`, "gate/runner/rows/apidiff.py", nil, "./internal/a"))
	printed, differ, refused := moveAB(t, []string{"gate/registry.json", before},
		[]string{"gate/registry.json", registry()})
	wantRows(t, printed, differ, refused, nil, nil, nil)
}

func TestGoScopeRowWithAnUnknownProgramIsRefused(t *testing.T) {
	t.Parallel()
	g := registry(goRow("other", `"T2"`, "gate/runner/rows/other.py", nil, "./internal/a"))
	_, _, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, nil, refused, nil, nil,
		[]string{"rows: other runs gate/runner/rows/other.py, which K5 does not know; add it to the item table"})
}

// vetRow is a registry row whose expected_scope kind is neither go nor git (the vet row's go-vet-units), running
// program over ./...
func vetRow(program string) string {
	return `{"id": "vet", "tiers": ["T1"], "expected_scope": ["go-vet-units", "./..."], "command": ["python3.15", ` +
		`"-I", "-B", "-X", "utf8", "` + program + `", "./..."]}`
}

func TestRowThatRunsTheVetProgramIsNotRefused(t *testing.T) {
	t.Parallel()
	g := registry(vetRow("gate/runner/rows/vet.py"))
	printed, differ, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, printed, differ, refused, nil, nil, nil)
}

// A row over Go packages may run their tests, whatever its scope's kind is called.
func TestRowOverVetUnitsWithAnUnknownProgramIsRefused(t *testing.T) {
	t.Parallel()
	g := registry(vetRow("gate/runner/rows/other.py"))
	_, _, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, nil, refused, nil, nil,
		[]string{"rows: vet runs gate/runner/rows/other.py, which K5 does not know; add it to the item table"})
}

// A scope of a kind the proof does not read says nothing it could compare, so the row is refused, not passed over.
func TestRowWithAnUnknownScopeKindIsRefused(t *testing.T) {
	t.Parallel()
	known := goRow("unit", `"T2"`, "gate/runner/rows/unit.py", nil, "./...")
	for kind, scope := range map[string]string{`"go-files"`: `["go-files", "./..."]`, `""`: `[]`} {
		row := `{"id": "new", "tiers": ["T2"], "expected_scope": ` + scope +
			`, "command": ["python3.15", "gate/runner/rows/unit.py", "./..."]}`
		want := []string{"rows: new has the scope kind " + kind + ", which K5 does not know; it reads git, go and " +
			"go-vet-units"}
		for _, sides := range [][2]string{{registry(known, row), registry(known)}, {registry(known), registry(known, row)}} {
			_, _, refused := moveAB(t, []string{"gate/registry.json", sides[0]}, []string{"gate/registry.json", sides[1]})
			wantRows(t, nil, nil, refused, nil, nil, want)
		}
	}
}

func TestOnlyTheGoScopeRowWithAnUnknownProgramIsRefused(t *testing.T) {
	t.Parallel()
	g := registry(vetRow("gate/runner/rows/vet.py"),
		goRow("other", `"T2"`, "gate/runner/rows/other.py", nil, "./internal/a"))
	_, _, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, nil, refused, nil, nil,
		[]string{"rows: other runs gate/runner/rows/other.py, which K5 does not know; add it to the item table"})
}

func TestMoveOfATimedTestMovesItsTimingEntry(t *testing.T) {
	t.Parallel()
	timing := func(pkg string) string {
		return `{"schema": 1, "go": [{"pkg": "` + pkg + `", "test": "TestMoved", "count": 10, "timeout_s": 300}], ` +
			`"py": []}` + "\n"
	}
	printed, differ, refused := moveAB(t, []string{"gate/timing.json", timing("internal/a")},
		[]string{"gate/timing.json", timing("internal/b")})
	wantRows(t, printed, differ, refused, nil, nil, nil)
	_, differ, _ = moveAB(t, []string{"gate/timing.json", timing("internal/a")}, []string{"gate/timing.json", timing("internal/a")})
	wantRows(t, nil, differ, nil, nil, []string{movedAB + "timing: before [count=10 timeout_s=300]; after []"}, nil)
}

func TestMoveNamedByANetPrintsTheReanchor(t *testing.T) {
	t.Parallel()
	nets := `{"schema": 1, "nets": [{"id": "G2-1", "pkg": "internal/a", "test": "TestMoved"}], "retired": []}` + "\n"
	printed, differ, refused := moveAB(t, []string{"gate/nets.json", nets}, []string{"gate/nets.json", nets})
	wantRows(t, printed, differ, refused, []string{"re-anchor: net G2-1 names go:github.com/vorsar/cep/internal/a." +
		"TestMoved; it must name go:github.com/vorsar/cep/internal/b.TestMoved"}, nil, nil)
}

func TestMoveOfALawNamedTestMovesItsInstrument(t *testing.T) {
	t.Parallel()
	law := func(goTest string) string {
		return `{"schema": 1, "instruments": [{"id": "law-1", "row": "unit", "go_test": "` + goTest + `"}]}` + "\n"
	}
	printed, differ, refused := moveAB(t, []string{"gate/law.json", law("internal/a.TestMoved")},
		[]string{"gate/law.json", law("internal/b.TestMoved")})
	wantRows(t, printed, differ, refused, nil, nil, nil)
}

func TestMoveOfALawNamedTestLeavingItsInstrumentDiffers(t *testing.T) {
	t.Parallel()
	law := `{"schema": 1, "instruments": [{"id": "law-1", "row": "unit", "go_test": "internal/a.TestMoved"}]}` + "\n"
	_, differ, _ := moveAB(t, []string{"gate/law.json", law}, []string{"gate/law.json", law})
	wantRows(t, nil, differ, nil, nil, []string{movedAB + "law law-1: before [law-1]; after []"}, nil)
}

// gotestRow is a gotest.py row running TestMoved over pkg.
func gotestRow(pkg string) string {
	return registry(goRow("moved", `"T2"`, "gate/runner/rows/gotest.py", []string{"-run", "^TestMoved$"}, pkg))
}

func TestMoveOfAGotestRowsTestMovesTheRow(t *testing.T) {
	t.Parallel()
	printed, differ, refused := moveAB(t, []string{"gate/registry.json", gotestRow("./internal/a")},
		[]string{"gate/registry.json", gotestRow("./internal/b")})
	wantRows(t, printed, differ, refused, nil, nil, nil)
}

func TestMoveOfAGotestRowsTestLeavingTheRowDiffers(t *testing.T) {
	t.Parallel()
	_, differ, _ := moveAB(t, []string{"gate/registry.json", gotestRow("./internal/a")}, []string{"gate/registry.json", gotestRow("./internal/a")})
	wantRows(t, nil, differ, nil, nil, []string{movedAB + "gotest moved: before [moved]; after []"}, nil)
}

// moveRoot moves the root's TestMoved to dir, whose files at the before side are toFiles; gate are the gate files.
func moveRoot(t *testing.T, dir string, toFiles []string, beforeGate, afterGate []string) (
	printed, differ, refused []string) {
	t.Helper()
	pkg := path.Base(dir)
	before := slices.Concat([]string{"a_test.go", testFileOf("cep", "TestKeep", "TestMoved")}, toFiles, beforeGate)
	after := slices.Concat([]string{"a_test.go", testFileOf("cep", "TestKeep"),
		dir + "/moved_test.go", testFileOf(pkg, "TestMoved")}, toFiles, afterGate)
	m := &renameMap{schema: 2, moves: []testMove{{from: ".", to: dir, decls: []string{"cep.TestMoved"}}}}
	return rowLines(t, m, before, after)
}

func TestMoveThatLosesItsRepeatRowListsTheRows(t *testing.T) {
	t.Parallel()
	g := registry(raceRepeat("race-stress-root", "20", "5m", "."))
	_, differ, _ := moveRoot(t, "internal/x", []string{"internal/x/x_test.go", testFileOf("x", "TestX")},
		[]string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, differ, nil, nil, []string{"rows go:github.com/vorsar/cep.TestMoved -> " +
		"go:github.com/vorsar/cep/internal/x.TestMoved: race-repeat: before [count=20 tiers=[nightly]]; after []"}, nil)
}

func TestMoveKeepingItsRowKindsIsEqual(t *testing.T) {
	t.Parallel()
	g := registry(raceRepeat("race-stress-root", "20", "5m", "."),
		raceRepeat("race-stress-x", "20", "5m", "./internal/x"))
	printed, differ, refused := moveRoot(t, "internal/x", []string{"internal/x/x_test.go", testFileOf("x", "TestX")},
		[]string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, printed, differ, refused,
		[]string{"race-repeat timeout: before 5m (race-stress-root), after 5m (race-stress-x)"}, nil, nil)
}

func TestFirstMoveIntoANewTestPackageDefersItsRepeatRow(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile("testdata/lines/deferred.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.TrimSuffix(strings.TrimPrefix(string(golden), "astequal: "), "\n"),
		"TestTwoInPredicatesAgreeUnderUpserts", "TestMoved", 2)
	g := registry(raceRepeat("race-stress-root", "20", "5m", "."))
	printed, differ, refused := moveRoot(t, "conformance/scenario",
		[]string{"conformance/scenario/main_test.go", testFileOf("scenario", "TestMain")},
		[]string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, printed, differ, refused, []string{want}, nil, nil)
	_, differ, _ = moveRoot(t, "conformance/scenario",
		[]string{"conformance/scenario/main_test.go", testFileOf("scenario", "TestMain", "TestHeld")},
		[]string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, differ, nil, nil, []string{"rows go:github.com/vorsar/cep.TestMoved -> " +
		"go:github.com/vorsar/cep/conformance/scenario.TestMoved: race-repeat: before [count=20 tiers=[nightly]]; " +
		"after []"}, nil)
}

// programOf is the program rowPrograms gives the item kind; read from it, so this file spells no program a planned
// files move renames.
func programOf(t *testing.T, kind string) string {
	t.Helper()
	for program, k := range rowPrograms {
		if k == kind {
			return program
		}
	}
	t.Fatalf("no program gives %q", kind)
	return ""
}

func TestMoveOutOfCoverageScopePrintsIt(t *testing.T) {
	t.Parallel()
	g := registry(goRow("coverage-inclusion", `"T2"`, programOf(t, "coverage"), []string{"--floor", "90"}, "."))
	printed, differ, refused := moveRoot(t, "conformance/scenario",
		[]string{"conformance/scenario/main_test.go", testFileOf("scenario", "TestMain")},
		[]string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, printed, differ, refused, []string{"coverage: coverage-inclusion measured . with this test before " +
		"and does not measure conformance/scenario"}, nil, nil)
}

func TestMoveOutOfTheHygieneRowsScopeListsTheRows(t *testing.T) {
	t.Parallel()
	g := registry(`{"id": "testhygiene", "tiers": ["T1"], "expected_scope": ["git", ":(glob)**/*_test.go", ` +
		`":(glob,exclude)bench/**"], "command": ["go", "run", "./tools/archcheck", "-tests", "{files}"]}`)
	_, differ, _ := moveRoot(t, "bench/x", nil, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, differ, nil, nil, []string{"rows go:github.com/vorsar/cep.TestMoved -> " +
		"go:github.com/vorsar/cep/bench/x.TestMoved: file testhygiene: before [testhygiene]; after []"}, nil)
}

// cpuMove moves internal/x's TestMoved to dir, a cpu.py ./internal/... row at both sides.
func cpuMove(t *testing.T, dir string) []string {
	t.Helper()
	g := registry(goRow("cpu", `"nightly"`, "gate/runner/rows/cpu.py", nil, "./internal/..."))
	pkg := path.Base(dir)
	if dir == "." {
		pkg = "cep"
	}
	before := []string{"internal/x/x_test.go", testFileOf("x", "TestKeep", "TestMoved"), "gate/registry.json", g,
		"z_test.go", testFileOf("cep", "TestRoot")}
	after := []string{"internal/x/x_test.go", testFileOf("x", "TestKeep"), "gate/registry.json", g,
		"z_test.go", testFileOf("cep", "TestRoot"), path.Join(dir, "moved_test.go"), testFileOf(pkg, "TestMoved")}
	m := &renameMap{schema: 2, moves: []testMove{{from: "internal/x", to: dir, decls: []string{"internal/x/x.TestMoved"}}}}
	_, differ, refused := rowLines(t, m, before, after)
	if len(refused) > 0 {
		t.Fatalf("refused %q", refused)
	}
	return differ
}

func TestMoveOutOfTheCpuRowsPackagesListsTheRows(t *testing.T) {
	t.Parallel()
	wantRows(t, nil, cpuMove(t, "."), nil, nil, []string{"rows go:github.com/vorsar/cep/internal/x.TestMoved -> " +
		"go:github.com/vorsar/cep.TestMoved: cpu: before [tiers=[nightly]]; after []"}, nil)
}

func TestMoveKeepingTheCpuRowIsEqual(t *testing.T) {
	t.Parallel()
	wantRows(t, nil, cpuMove(t, "internal/y"), nil, nil, nil, nil)
}

func TestPackagePatternsAreExpandedNotMatchedAsText(t *testing.T) {
	t.Parallel()
	s := cepSide(t, "p/p.go", "package p\n", "p/testdata/x/x.go", "package x\n", "_x/y.go", "package y\n",
		"q/q_test.go", testFileOf("q", "TestQ"))
	got := expandPackages(s, "./...")
	if want := []string{cepModule + "/p", cepModule + "/q"}; !slices.Equal(got, want) {
		t.Fatalf("./... expands to %q; want %q", got, want)
	}
	if got := expandPackages(s, "./p/..."); !slices.Equal(got, []string{cepModule + "/p"}) {
		t.Fatalf("./p/... expands to %q; want p alone", got)
	}
}

func TestUnknownProgramAtBothSidesIsRefusedOnce(t *testing.T) {
	t.Parallel()
	g := registry(goRow("other", `"T2"`, "gate/runner/rows/other.py", nil, "./internal/a"),
		goRow("third", `"T2"`, "gate/runner/rows/third.py", nil, "./internal/a"))
	_, _, refused := moveAB(t, []string{"gate/registry.json", g}, []string{"gate/registry.json", g})
	wantRows(t, nil, nil, refused, nil, nil, []string{
		"rows: other runs gate/runner/rows/other.py, which K5 does not know; add it to the item table",
		"rows: third runs gate/runner/rows/third.py, which K5 does not know; add it to the item table",
	})
}
