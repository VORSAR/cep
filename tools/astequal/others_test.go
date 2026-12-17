package main

import (
	"slices"
	"strings"
	"testing"
)

// changedFileMapPath is the map's own path in the changed-file tests.
const changedFileMapPath = "docs/sprints/s1-1c-12-renames/tg-1.json"

// TestChangedFileRuleTable pins every row of the changed-file table: which rule judges each kind of changed path.
func TestChangedFileRuleTable(t *testing.T) {
	t.Parallel()
	golden := textFile{file: "internal/plan/testdata/plan.golden", test: "TestPlanGolden", flag: "-update", why: "renamed"}
	m := &renameMap{text: []textFile{golden}}
	rows := []struct {
		path string
		want changedFileKind
	}{
		{"internal/model/canonical.go", changedFileGoCompare},
		{"tools/astequal/main.go", changedFileGoCompare},
		{"gate/proofs/drivers/main.go", changedFileRuleT},
		{"gate/runner/testdata/teeth/plant.json", changedFilePythonOwned},
		{"gate/runner/testdata/known_issues/decisions.md", changedFilePythonOwned},
		{"gate/coverage/report.golden", changedFilePythonOwned},
		{"gate/nets.json", changedFileRuleN},
		{"gate/law.json", changedFileRuleJ},
		{"gate/registry.json", changedFileRuleJ},
		{"tools/importcheck/rules.json", changedFileRuleJ},
		{"api/exports.golden", changedFileRuleG},
		{"internal/plan/testdata/plan.golden", changedFileRuleR},
		{"docs/sprints/s1-1c-12-design.md", changedFileReadByReviewers},
		{changedFileMapPath, changedFileTheMap},
		{"gate/bench/launcher.py", changedFileRuleT},
		{"gate/proofs/drivers/test_api_planted.py", changedFileRuleT},
		{"Makefile", changedFileRuleT},
		{".github/workflows/ci.yml", changedFileRuleT},
		{"gate/sprints.json", changedFileRuleT},
		{"internal/plan/testdata/input.txt", changedFileGoldenNotInText},
		{"tools/analyzers/testdata/src/clockcheck/clockcheck.go", changedFileGoldenNotInText},
		{"internal/model/canonical.golden", changedFileGoldenNotInText},
	}
	for _, row := range rows {
		if got := changedFileRule(row.path, m, changedFileMapPath); got != row.want {
			t.Errorf("changedFileRule(%s) = %d, want %d", row.path, got, row.want)
		}
	}
	want := "gate/coverage/report.golden is Python-owned; no Python test regenerates a file"
	if got := pythonOwnedRefusal("gate/coverage/report.golden"); got != want {
		t.Errorf("pythonOwnedRefusal = %q, want %q", got, want)
	}
}

func TestRenamedAddedPathUnpairedRefused(t *testing.T) {
	t.Parallel()
	before := []string{"gate/bench/launcher.py", "internal/model/canonical.go", "io/inmemory/source.go"}
	after := []string{changedFileMapPath, "gate/bench/proc.py", "internal/model/canonical.go", "io/memory/source.go"}
	want := []string{
		"gate/bench/launcher.py is added or deleted and no files or packages entry pairs it",
		"gate/bench/proc.py is added or deleted and no files or packages entry pairs it",
		"io/inmemory/source.go is added or deleted and no files or packages entry pairs it",
		"io/memory/source.go is added or deleted and no files or packages entry pairs it",
	}
	if got := unpairedPaths(side{changed: before}, side{changed: after}, &renameMap{}, changedFileMapPath); !slices.Equal(got, want) {
		t.Errorf("unpairedPaths =\n%q\nwant\n%q", got, want)
	}
}

func TestRenamedAddedPathPairedEqual(t *testing.T) {
	t.Parallel()
	before := []string{"gate/bench/launcher.py", "internal/model/canonical.go", "io/inmemory/source.go"}
	after := []string{changedFileMapPath, "gate/bench/proc.py", "internal/model/canonical.go", "io/memory/source.go"}
	m := &renameMap{
		files:    []pathMove{{from: "gate/bench/launcher.py", to: "gate/bench/proc.py"}},
		packages: []pathMove{{from: "io/inmemory", to: "io/memory"}},
	}
	if got := unpairedPaths(side{changed: before}, side{changed: after}, m, changedFileMapPath); len(got) != 0 {
		t.Errorf("unpairedPaths = %q, want none", got)
	}
	// A pair is directional: the move's to does not pair a deleted path.
	reversed := &renameMap{files: []pathMove{{from: "gate/bench/proc.py", to: "gate/bench/launcher.py"}}}
	want := []string{
		"gate/bench/launcher.py is added or deleted and no files or packages entry pairs it",
		"gate/bench/proc.py is added or deleted and no files or packages entry pairs it",
	}
	got := unpairedPaths(side{changed: []string{"gate/bench/launcher.py"}}, side{changed: []string{"gate/bench/proc.py"}},
		reversed, changedFileMapPath)
	if !slices.Equal(got, want) {
		t.Errorf("unpairedPaths reversed = %q, want %q", got, want)
	}
}

// plantedDriverPath is the gate/proofs/drivers/test_api_planted.py:21 shape: a .py driver string spelling a Go name.
const plantedDriverPath = "gate/proofs/drivers/test_api_planted.py"

const plantedDriverBefore = "import unittest\n\nNAME = \"Executor.Advance\"\n\nclass T(unittest.TestCase):\n    pass\n"

const plantedDriverAfter = "import unittest\n\nNAME = \"Executor.Step\"\n\nclass T(unittest.TestCase):\n    pass\n"

func plantedDriverMap(literals ...literalEdit) *renameMap {
	object := "Executor.Advance"
	return &renameMap{
		goNames: []goRename{
			{pkg: "github.com/vorsar/cep/internal/runtime", object: object, path: parseObjectPath(object), to: "Step"},
		},
		literals: literals,
	}
}

func checkRuleT(t *testing.T, path, before, after string, m *renameMap, wantDiffer, wantRefused []string) {
	t.Helper()
	differ, refused := compareRuleT(path, []byte(before), []byte(after), m)
	if !slices.Equal(differ, wantDiffer) || !slices.Equal(refused, wantRefused) {
		t.Errorf("compareRuleT(%s) =\n differ %q\n refused %q\nwant\n differ %q\n refused %q",
			path, differ, refused, wantDiffer, wantRefused)
	}
}

func TestRenamedRuleTUnlistedRefused(t *testing.T) {
	t.Parallel()
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, plantedDriverAfter, plantedDriverMap(), nil,
		[]string{plantedDriverPath + " changed and is neither compared nor listed"})
	// A literal of another file does not list this one.
	other := plantedDriverMap(literalEdit{file: "gate/proofs/drivers/other.py", from: "Advance", to: "Step"})
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, plantedDriverAfter, other, nil,
		[]string{plantedDriverPath + " changed and is neither compared nor listed"})
}

func TestRenamedRuleTListedEqual(t *testing.T) {
	t.Parallel()
	// The whole quoted token: the token rule runs on the text between its quotes.
	wholeToken := literalEdit{file: plantedDriverPath, line: 3, from: `"Executor.Advance"`, to: `"Executor.Step"`}
	whole := plantedDriverMap(wholeToken)
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, plantedDriverAfter, whole, nil, nil)
	// Inside the token, found once, no line.
	inside := plantedDriverMap(literalEdit{file: plantedDriverPath, from: "Advance", to: "Step"})
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, plantedDriverAfter, inside, nil, nil)
	// An unchanged file with no literals is not refused.
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, plantedDriverBefore, plantedDriverMap(), nil, nil)
}

func TestRenamedRuleTOtherChangeUnequal(t *testing.T) {
	t.Parallel()
	m := plantedDriverMap(literalEdit{file: plantedDriverPath, line: 3, from: "Advance", to: "Step"})
	after := "import unittest\n\nNAME = \"Executor.Step\"\n\nclass T(unittest.TestCase):\n    skip = True\n"
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, after, m,
		[]string{plantedDriverPath + ":6: differs from the before side with its literals applied"}, nil)
	// A line removed at the end: the first differing after-side line is one past the after side.
	short := "import unittest\n\nNAME = \"Executor.Step\"\n"
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, short, m,
		[]string{plantedDriverPath + ":4: differs from the before side with its literals applied"}, nil)
}

// regenPath is the gate/baseline/tests/test_regen.py shape: "fresh_run" at two lines.
const regenPath = "gate/baseline/tests/test_regen.py"

const regenBefore = "def test_a():\n    run(\"fresh_run\")\n\ndef test_b():\n    run(\"fresh_run\")\n"

const regenAfter = "def test_a():\n    run(\"first_run\")\n\ndef test_b():\n    run(\"first_run\")\n"

func regenMap(literals ...literalEdit) *renameMap {
	return &renameMap{
		pyNames: []pyRename{
			{module: "gate.baseline.regen", object: "fresh_run", path: parseObjectPath("fresh_run"), to: "first_run"},
		},
		literals: literals,
	}
}

func TestRenamedRepeatedLiteralByLineEqual(t *testing.T) {
	t.Parallel()
	m := regenMap(
		literalEdit{file: regenPath, line: 2, from: "fresh_run", to: "first_run"},
		literalEdit{file: regenPath, line: 5, from: "fresh_run", to: "first_run"},
	)
	checkRuleT(t, regenPath, regenBefore, regenAfter, m, nil, nil)
}

func TestRenamedRepeatedLiteralWithoutLineRefused(t *testing.T) {
	t.Parallel()
	m := regenMap(literalEdit{file: regenPath, from: "fresh_run", to: "first_run"})
	checkRuleT(t, regenPath, regenBefore, regenAfter, m, nil,
		[]string{`literals[0]: "fresh_run" occurs 2 times in ` + regenPath + "; give its line"})
	absent := regenMap(literalEdit{file: regenPath, from: "stale_run", to: "first_run"})
	checkRuleT(t, regenPath, regenBefore, regenAfter, absent, nil,
		[]string{`literals[0]: "stale_run" not found in ` + regenPath})
	wrongLine := regenMap(literalEdit{file: regenPath, line: 3, from: "fresh_run", to: "first_run"})
	checkRuleT(t, regenPath, regenBefore, regenAfter, wrongLine, nil,
		[]string{`literals[0]: "fresh_run" not found in ` + regenPath + ":3"})
}

func TestRenamedLiteralEditNotARenameRefused(t *testing.T) {
	t.Parallel()
	before := "MESSAGE = \"bad input\"\n"
	after := "MESSAGE = \"wrong input\"\n"
	m := regenMap(literalEdit{file: "gate/runner/law.py", from: "bad input", to: "wrong input"})
	checkRuleT(t, "gate/runner/law.py", before, after, m, nil,
		[]string{`literals[0]: "bad input" → "wrong input" is not a rename under this map ` +
			`(bad → wrong is not a pair of the map)`})
}

func TestPathFormsPackagesPair(t *testing.T) {
	t.Parallel()
	const module = "github.com/vorsar/cep"
	m := &renameMap{packages: []pathMove{{from: "io", to: "connectors"}}}
	tracked := map[string]bool{"io/inmemory/source.go": true, "io/doc.go": true}
	rows := []struct{ file, value, want string }{
		{"gate/law.json", "./io/inmemory", "./connectors/inmemory"},
		{"gate/law.json", "./io", "./connectors"},
		{"gate/registry.json", "github.com/vorsar/cep/io", "github.com/vorsar/cep/connectors"},
		{"gate/registry.json", "github.com/vorsar/cep/io/inmemory", "github.com/vorsar/cep/connectors/inmemory"},
		{"tools/importcheck/rules.json", "io/*", "connectors/*"},
		{"tools/importcheck/rules.json", "io/...", "connectors/..."},
		{"tools/importcheck/rules.json", "io", "connectors"},
		{"gate/registry.json", "io/inmemory", "connectors/inmemory"},
		{"gate/registry.json", "io/inmemory/...", "connectors/inmemory/..."},
		{"gate/registry.json", "io/doc.go", "connectors/doc.go"},
		// Not substituted: bare io outside rules.json, the standard library's io/fs, prose, other prefixes.
		{"gate/registry.json", "io", "io"},
		{"tools/importcheck/rules.json", "io/fs", "io/fs"},
		{"gate/law.json", "see io/inmemory for the source", "see io/inmemory for the source"},
		{"gate/law.json", "github.com/vorsar/cep/iox", "github.com/vorsar/cep/iox"},
		{"gate/law.json", "github.com/vorsar/cep/internal/io", "github.com/vorsar/cep/internal/io"},
		{"gate/law.json", "./iox", "./iox"},
	}
	for _, row := range rows {
		if got := applyPathForms(row.file, row.value, m, module, tracked); got != row.want {
			t.Errorf("applyPathForms(%s, %q) = %q, want %q", row.file, row.value, got, row.want)
		}
	}
}

func TestPathFormsFilesPairAndDottedModule(t *testing.T) {
	t.Parallel()
	const module = "github.com/vorsar/cep"
	m := &renameMap{files: []pathMove{
		{from: "gate/bench/launcher.py", to: "gate/bench/proc.py"},
		{from: "gate/old/__init__.py", to: "gate/fresh/__init__.py"},
		{from: "internal/plan/row.go", to: "internal/plan/rows.go"},
	}}
	rows := []struct{ value, want string }{
		{"gate/bench/launcher.py", "gate/bench/proc.py"},
		{"gate/bench/launcher.py:12", "gate/bench/proc.py:12"},
		{"gate/bench/launcher.py#run", "gate/bench/proc.py#run"},
		{"gate.bench.launcher", "gate.bench.proc"},
		{"gate.bench.launcher.run", "gate.bench.proc.run"},
		{"gate.old", "gate.fresh"},
		{"gate.old.helper", "gate.fresh.helper"},
		{"internal/plan/row.go:40", "internal/plan/rows.go:40"},
		// Not substituted: prose holding the path, a longer name, a Go file's dotted form.
		{"see gate/bench/launcher.py for the driver", "see gate/bench/launcher.py for the driver"},
		{"gate/bench/launcher.pyc", "gate/bench/launcher.pyc"},
		{"gate.bench.launchers", "gate.bench.launchers"},
		{"internal.plan.row", "internal.plan.row"},
	}
	for _, row := range rows {
		if got := applyPathForms("gate/law.json", row.value, m, module, nil); got != row.want {
			t.Errorf("applyPathForms(%q) = %q, want %q", row.value, got, row.want)
		}
	}
}

// TestRenamePairsIncludeModuleAndPackageElements: the pairs are every entry's last element and its
// to (two targets for one spelling kept), a moved .py module's differing dotted parts, a moved .go file's
// differing path elements without the extension, and a packages pair's differing path elements.
func TestRenamePairsIncludeModuleAndPackageElements(t *testing.T) {
	t.Parallel()
	m := &renameMap{
		goNames: []goRename{
			{pkg: "github.com/vorsar/cep/internal/plan", object: "Row.name", path: parseObjectPath("Row.name"), to: "label"},
			{pkg: "github.com/vorsar/cep/internal/plan", object: "Col.name", path: parseObjectPath("Col.name"), to: "title"},
			{pkg: "github.com/vorsar/cep/internal/plan", object: "Cell.name", path: parseObjectPath("Cell.name"), to: "label"},
		},
		files: []pathMove{
			{from: "gate/bench/launcher.py", to: "gate/bench/proc.py"},
			{from: "internal/plan/row.go", to: "internal/plan/rows.go"},
		},
		packages: []pathMove{{from: "io/inmemory", to: "cepio/inmemory"}},
	}
	want := map[string][]string{"name": {"label", "title"}, "launcher": {"proc"}, "row": {"rows"}, "io": {"cepio"}}
	got := renamePairs(m)
	if len(got) != len(want) {
		t.Fatalf("renamePairs = %q, want %q", got, want)
	}
	for old, targets := range want {
		if !slices.Equal(got[old], targets) {
			t.Errorf("renamePairs[%s] = %q, want %q", old, got[old], targets)
		}
	}
	py := &renameMap{pyNames: []pyRename{
		{module: "gate.bench.mutate", object: "run", path: parseObjectPath("run"), to: "execute"},
		{module: "gate.bench.compare", object: "run", path: parseObjectPath("run"), to: "execute"},
	}}
	if got := renamePairs(py); len(got) != 1 || !slices.Equal(got["run"], []string{"execute"}) {
		t.Errorf("renamePairs(py) = %q, want run → [execute]", got)
	}
}

// TestRenamedGoldenNotInTextRefused: a changed Go-owned golden or testdata
// file (outside gate/) that is not a text entry is refused; listed in text, rule R examines it.
func TestRenamedGoldenNotInTextRefused(t *testing.T) {
	t.Parallel()
	const golden = "internal/plan/testdata/plan.golden"
	if got := changedFileRule(golden, &renameMap{}, changedFileMapPath); got != changedFileGoldenNotInText {
		t.Errorf("changedFileRule(%s) without text = %d, want %d", golden, got, changedFileGoldenNotInText)
	}
	want := golden + " changed and is not in text (a golden is regenerated only with its test named)"
	if got := goldenNotInTextRefusal(golden); got != want {
		t.Errorf("goldenNotInTextRefusal = %q, want %q", got, want)
	}
	const driver = "tools/analyzers/testdata/src/clockcheck/clockcheck.go"
	listed := &renameMap{text: []textFile{
		{file: golden, test: "TestPlanGolden", flag: "-update", why: "renamed"},
		{file: driver, test: "TestClockcheck", flag: "-update", why: "renamed"},
	}}
	for _, path := range []string{golden, driver} {
		if got := changedFileRule(path, listed, changedFileMapPath); got != changedFileRuleR {
			t.Errorf("changedFileRule(%s) in text = %d, want %d", path, got, changedFileRuleR)
		}
	}
}

// TestRenamedOverlappingLiteralsRefused: two literals entries on overlapping bytes of one rule-T file
// are refused, the later one naming the earlier.
func TestRenamedOverlappingLiteralsRefused(t *testing.T) {
	t.Parallel()
	m := plantedDriverMap(
		literalEdit{file: plantedDriverPath, line: 3, from: "Executor.Advance", to: "Executor.Step"},
		literalEdit{file: plantedDriverPath, line: 3, from: "Advance", to: "Step"},
	)
	checkRuleT(t, plantedDriverPath, plantedDriverBefore, plantedDriverAfter, m, nil,
		[]string{`literals[1]: "Advance" overlaps literals[0]`})
}

// TestRenamedLiteralTwiceOnItsLineRefused: a literal whose from starts twice on its given line is refused.
func TestRenamedLiteralTwiceOnItsLineRefused(t *testing.T) {
	t.Parallel()
	before := "def test_a():\n    run(\"fresh_run\", \"fresh_run\")\n"
	after := "def test_a():\n    run(\"first_run\", \"first_run\")\n"
	m := regenMap(literalEdit{file: regenPath, line: 2, from: "fresh_run", to: "first_run"})
	checkRuleT(t, regenPath, before, after, m, nil,
		[]string{`literals[0]: "fresh_run" occurs 2 times at ` + regenPath + ":2"})
}

// TestPathFormsNetsPkgBareSubstituted: a net's pkg and file are repo-relative paths by the nets schema, so a bare
// value equal to a packages entry's from, or starting from/, takes its to; the find text keeps a bare path as is.
func TestPathFormsNetsPkgBareSubstituted(t *testing.T) {
	t.Parallel()
	m := &renameMap{packages: []pathMove{{from: "internal/plan", to: "internal/planner"}, {from: "io", to: "connect"}}}
	anchor := pathFormsAnchor{module: lawModule}
	for _, c := range []struct{ field, value, want string }{
		{"pkg", "internal/plan", "internal/planner"},
		{"pkg", "internal/plan/sub", "internal/planner/sub"},
		{"pkg", "internal/planning", "internal/planning"},
		{"pkg", "io", "connect"},
		{"file", "internal/plan/state.go", "internal/planner/state.go"},
		{"find", "io", "io"},
		{"find", "internal/plan", "internal/plan"},
		{"replace", "io/kafka", "io/kafka"},
		{"guards", "internal/plan", "internal/plan"},
	} {
		if got := applyNetsFieldPathForms(c.field, c.value, m, anchor); got != c.want {
			t.Errorf("applyNetsFieldPathForms(%q, %q) = %q, want %q", c.field, c.value, got, c.want)
		}
	}
	if got := applyPathForms(netsFile, "internal/plan", m, lawModule, nil); got != "internal/plan" {
		t.Errorf("applyPathForms(nets.json, internal/plan) = %q, want it unchanged for the whole file", got)
	}
}

// timedMove is the move of TestMoved from internal/a to the directory to, TestKept staying in internal/a, with each
// side's gate/timing.json and gate/bench/tests/test_load.py and the literals that edit them.
func timedMove(t *testing.T, to string, before, after [2]string, literals ...literalEdit) renameOutcome {
	t.Helper()
	test := func(pkg, name string) string {
		return "package " + pkg + "\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {}\n"
	}
	both := []string{"internal/a/keep_test.go", test("a", "TestKept"), to + "/stay_test.go", test("b", "TestStays")}
	gate := func(s [2]string) []string {
		return []string{"gate/timing.json", s[0], "gate/bench/tests/test_load.py", s[1]}
	}
	m := &renameMap{schema: 2, literals: literals, moves: []testMove{{from: "internal/a", to: to,
		decls: []string{"internal/a/a.TestMoved"}}}}
	return kindOutcome(t, m,
		slices.Concat(both, []string{"internal/a/moved_test.go", test("a", "TestMoved")}, gate(before)),
		slices.Concat(both, []string{to + "/moved_test.go", test("b", "TestMoved")}, gate(after)))
}

// timedIn are gate/timing.json and test_load.py naming TestMoved in package moved, on line 2 of each, and TestKept in
// package kept, on line 3.
func timedIn(moved, kept string) [2]string {
	entry := func(pkg, name string) string {
		return `{"pkg": "` + pkg + `", "test": "` + name + `", "count": 10, "timeout_s": 300}`
	}
	return [2]string{
		"{\"schema\": 1, \"go\": [\n" + entry(moved, "TestMoved") + ",\n" + entry(kept, "TestKept") + "\n], \"py\": []}\n",
		"WALLS = {\n    (\"" + moved + "\", \"TestMoved\"): 0.8,\n    (\"" + kept + "\", \"TestKept\"): 0.7,\n}\n",
	}
}

// packageLiterals edit from to the package to on the line of gate/timing.json and of test_load.py.
func packageLiterals(to string, line int) []literalEdit {
	return []literalEdit{{file: "gate/timing.json", line: line, from: "internal/a", to: to},
		{file: "gate/bench/tests/test_load.py", line: line, from: "internal/a", to: to}}
}

// A move takes its test's package name with it in the data files that name the test.
func TestMoveEditsTheLiteralsNamingItsTest(t *testing.T) {
	t.Parallel()
	o := timedMove(t, "internal/b", timedIn("internal/a", "internal/a"), timedIn("internal/b", "internal/a"),
		packageLiterals("internal/b", 2)...)
	if exitOf(o) != 0 {
		t.Fatalf("exit %d, differ %q, refused %q; want 0", exitOf(o), o.differ, o.refused)
	}
}

// TestKept stays in internal/a: its package name is no rename of the move that takes TestMoved away.
func TestMoveDoesNotEditTheLiteralsOfAnotherTest(t *testing.T) {
	t.Parallel()
	o := timedMove(t, "internal/b", timedIn("internal/a", "internal/a"), timedIn("internal/b", "internal/b"),
		slices.Concat(packageLiterals("internal/b", 2), packageLiterals("internal/b", 3))...)
	want := []string{ // the files in path order
		`literals[3]: "internal/a" → "internal/b" is not a rename under this map (a → b is not a pair of the map)`,
		`literals[2]: "internal/a" → "internal/b" is not a rename under this map (a → b is not a pair of the map)`}
	if exitOf(o) != 2 || !slices.Equal(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}

// A test of the moved one's name in another package stays, and so does its row.
func TestMoveDoesNotEditTheLiteralOfANamesakeElsewhere(t *testing.T) {
	t.Parallel()
	namesake := func(s [2]string) [2]string {
		return [2]string{strings.Replace(s[0], "TestKept", "TestMoved", 1), strings.Replace(s[1], "TestKept", "TestMoved", 1)}
	}
	o := timedMove(t, "internal/b", namesake(timedIn("internal/a", "internal/x/a")),
		namesake(timedIn("internal/b", "internal/x/b")), slices.Concat(packageLiterals("internal/b", 2),
			[]literalEdit{{file: "gate/timing.json", line: 3, from: "internal/x/a", to: "internal/x/b"},
				{file: "gate/bench/tests/test_load.py", line: 3, from: "internal/x/a", to: "internal/x/b"}})...)
	want := []string{
		`literals[3]: "internal/x/a" → "internal/x/b" is not a rename under this map (a → b is not a pair of the map)`,
		`literals[2]: "internal/x/a" → "internal/x/b" is not a rename under this map (a → b is not a pair of the map)`}
	if exitOf(o) != 2 || !slices.Equal(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}

// Directories of different depths pair no element, so no literal of the move is a rename.
func TestMoveBetweenDirectoriesOfDifferentDepthEditsNoLiteral(t *testing.T) {
	t.Parallel()
	for _, to := range []string{"b", "internal/c/b"} {
		o := timedMove(t, to, timedIn("internal/a", "internal/a"), timedIn(to, "internal/a"), packageLiterals(to, 2)...)
		want := []string{
			`literals[1]: "internal/a" → "` + to + `" is not a rename under this map (runs differ in number)`,
			`literals[0]: "internal/a" → "` + to + `" is not a rename under this map (runs differ in number)`}
		if exitOf(o) != 2 || !slices.Equal(o.refused, want) {
			t.Errorf("to %s: exit %d, differ %q, refused %q; want 2 with %q", to, exitOf(o), o.differ, o.refused, want)
		}
	}
}
