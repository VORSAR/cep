package main

import (
	"bytes"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// kindMapPath is a schema-2 map's place, named as the second mapDirs row requires.
const kindMapPath = "docs/sprints/s1-1c-13-renames/TG-1.json"

func TestMapKindIsItsOneGroup(t *testing.T) {
	t.Parallel()
	goMove := testMove{from: ".", to: "conformance/scenario", decls: []string{"cep_test.TestA"}}
	pyMove := testMove{from: "gate.x.tests.test_a", to: "gate.x.tests.support_a"}
	pySplit := testMove{from: "gate.x.tests.test_a", to: "gate.x.tests.support_a", split: []string{"Scan"}}
	nets := []lawEdit{{file: netsFile, net: "G2-1", field: "pkg", from: ".", to: "conformance/scenario"}}
	for _, c := range []struct {
		name string
		m    renameMap
		want mapKind
	}{
		{"schema 1 rename", renameMap{schema: 1, goNames: []goRename{{object: "Old", to: "New"}}}, kindRename},
		{"schema 1 nets edit", renameMap{schema: 1, edits: nets}, kindRename},
		{"schema 2 literals alone", renameMap{schema: 2, literals: []literalEdit{{file: "a.go"}}}, kindRename},
		{"go move", renameMap{schema: 2, moves: []testMove{goMove}}, kindMove},
		{"python move", renameMap{schema: 2, moves: []testMove{pyMove}}, kindPyMove},
		{"python split", renameMap{schema: 2, moves: []testMove{pySplit}}, kindSplit},
		{"merge", renameMap{schema: 2, merges: []testMerge{{keep: "p/p.a", drop: []string{"p/p.b"}}}}, kindMerge},
		{"removal", renameMap{schema: 2, removed: []removedTest{{id: "go:x.TestA"}}}, kindRemoval},
		{"body change", renameMap{schema: 2, changed: []changedTest{{id: "go:x.TestA"}}}, kindBodyChange},
		{"re-anchor", renameMap{schema: 2, edits: nets}, kindReanchor},
	} {
		if got := c.m.kind(); got != c.want {
			t.Errorf("%s: kind %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPythonMapReachingAstequalIsRefused(t *testing.T) {
	t.Parallel()
	const pyMap = `{"schema": 2, "commit": "test(x): the helper copied to support_a", "moves": [` +
		`{"from": "gate.x.tests.test_a", "to": "gate.x.tests.support_a", "decls": [], "copies": [` +
		`{"from": "gate.x.tests.test_a:helper", "to": "gate.x.tests.support_a:helper"}]}]}` + "\n"
	dir, before, after := renamesRepo(t, src("gate/x/tests/support_a.py", "def helper():\n    return 1\n",
		"docs/sprints/s1-1c-13-renames/TR-1.json", pyMap))
	wantRenamesExit(t, dir, 2, "astequal: a Python map is renamecheck's\nastequal: refused\n", "",
		"docs/sprints/s1-1c-13-renames/TR-1.json", before, after)
}

func TestKindCommitChangingAProductionFileIsRefusedBeforeItsSteps(t *testing.T) {
	t.Parallel()
	const mergeMap = `{"schema": 2, "commit": "test(p): strValue merges into strV", "merges": [` +
		`{"keep": "p/p_test.strV", "drop": ["p/p_test.strValue"]}]}` + "\n"
	dir, before, after := renamesRepo(t, src("p/a.go", "package p\n\nfunc Old(a, b int) bool { return a <= b }\n",
		kindMapPath, mergeMap))
	wantRenamesExit(t, dir, 2,
		"astequal: merge: p/a.go is not a test file; a merge changes test files only\nastequal: refused\n", "",
		kindMapPath, before, after)
}

// kindTestFile is an in-package test file of directory d declaring the named test functions, each with body.
func kindTestFile(d, body string, names ...string) string {
	src := "package " + d + "\n\nimport \"testing\"\n"
	for _, n := range names {
		src += "\nfunc " + n + "(t *testing.T) {" + body + "}\n"
	}
	return src
}

func TestKindMapWithAGoLiteralIsRefused(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	files := []string{"p/a_test.go", kindTestFile("p", "", "TestA")}
	m := &renameMap{schema: 2, merges: []testMerge{{keep: "p/p.a", drop: []string{"p/p.b"}}},
		literals: []literalEdit{{file: "p/a_test.go", line: 5, from: "a", to: "b"}}}
	v, err := compareKindSides(module(t, fset, files...), module(t, fset, files...), m, fset)
	want := []string{"literals[0]: a Go literal changes only in a rename or string-only commit"}
	if err != nil || !slices.Equal(v.refused, want) {
		t.Fatalf("compareKindSides: refused %q, err %v; want %q", v.refused, err, want)
	}
}

func TestReanchorCommitChangingAnotherPathIsRefused(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	files := []string{"p/a_test.go", kindTestFile("p", "", "TestA"), netsFile, "{}\n"}
	m := &renameMap{schema: 2, edits: []lawEdit{{file: netsFile, net: "G2-1", field: "pkg", from: "p", to: "q"}}}
	v, err := compareKindSides(module(t, fset, files...), module(t, fset, files...), m, fset)
	want := []string{"re-anchor: p/a_test.go is not gate/nets.json or its map"}
	if err != nil || !slices.Equal(v.refused, want) {
		t.Fatalf("compareKindSides: refused %q, err %v; want %q", v.refused, err, want)
	}
}

// movedTestA is TestA moved from p/a_test.go into the new directory q, with the exemptions a move of it gives: its
// key at p absent after, its key at q added after, q's file accounted, and its run order left out.
func movedTestA(bBody, accounted string) (before, after []string, ex exemptions) {
	before = []string{"p/a_test.go", kindTestFile("p", "", "TestA", "TestB")}
	after = []string{"p/a_test.go", kindTestFile("p", bBody, "TestB"), "q/b_test.go", kindTestFile("q", "", "TestA")}
	ex = exemptions{
		absentAfter: map[string]bool{"p [test]: func example.com/m/p.TestA": true},
		addedAfter:  map[string]bool{"q [test]: func example.com/m/q.TestA": true},
		accounted:   map[string]bool{accounted: true},
		orderSkip:   map[string]bool{"example.com/m/p.TestA": true},
	}
	return before, after, ex
}

// underExemptions type-checks both sides and runs compareUnderExemptions over them.
func underExemptions(t *testing.T, before, after []string, ex exemptions) (differ, refused []string) {
	t.Helper()
	fset := token.NewFileSet()
	b, a := module(t, fset, before...), module(t, fset, after...)
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	return compareUnderExemptions(bc, ac, b, a, ex)
}

func TestKindCompareSkipsWhatTheKindExempts(t *testing.T) {
	t.Parallel()
	before, after, ex := movedTestA("", "q/b_test.go")
	differ, refused := underExemptions(t, before, after, ex)
	if len(differ) > 0 || len(refused) > 0 {
		t.Fatalf("compareUnderExemptions: differ %q, refused %q; want neither", differ, refused)
	}
}

func TestKindCompareFindsAnUnlistedChange(t *testing.T) {
	t.Parallel()
	before, after, ex := movedTestA(" t.Log() ", "q/b_test.go")
	differ, refused := underExemptions(t, before, after, ex)
	want := []string{"p [test]: func example.com/m/p.TestB differs"}
	if !slices.Equal(differ, want) || len(refused) > 0 {
		t.Fatalf("compareUnderExemptions: differ %q, refused %q; want differ %q", differ, refused, want)
	}
}

func TestKindCompareJudgesTheHeadOfAnUnaccountedFile(t *testing.T) {
	t.Parallel()
	before, after, ex := movedTestA("", "")
	differ, _ := underExemptions(t, before, after, ex)
	want := []string{"q: package differs"}
	if !slices.Equal(differ, want) {
		t.Fatalf("compareUnderExemptions: differ %q; want %q", differ, want)
	}
}

func TestKindCompareJudgesTheOrderOfTheTestsLeft(t *testing.T) {
	t.Parallel()
	before, after, ex := movedTestA("", "q/b_test.go")
	ex.orderSkip = nil
	differ, refused := underExemptions(t, before, after, ex)
	want := []string{"package example.com/m/p: Test function order differs"}
	if len(differ) > 0 || !slices.Equal(refused, want) {
		t.Fatalf("compareUnderExemptions: differ %q, refused %q; want refused %q", differ, refused, want)
	}
}

func TestKindCompareJudgesABlankImport(t *testing.T) {
	t.Parallel()
	before, after, ex := movedTestA("", "q/b_test.go")
	before[1] = "package p\n\nimport (\n\t_ \"embed\"\n\t\"testing\"\n)\n" +
		"\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n"
	differ, _ := underExemptions(t, before, after, ex)
	want := []string{`p [test]: import "embed" as _ differs`}
	if !slices.Equal(differ, want) {
		t.Fatalf("compareUnderExemptions: differ %q; want %q", differ, want)
	}
}

func TestKindCompareReadsTheBeforeSideThroughBeforeKey(t *testing.T) {
	t.Parallel()
	before := []string{"p/a_test.go", kindTestFile("p", " helperOld() ", "TestA") + "\nfunc helperOld() {}\n"}
	after := []string{"p/a_test.go", kindTestFile("p", " helperNew() ", "TestA") + "\nfunc helperNew() {}\n"}
	ex := exemptions{
		absentAfter: map[string]bool{"p [test]: func example.com/m/p.helperOld": true},
		addedAfter:  map[string]bool{"p [test]: func example.com/m/p.helperNew": true},
	}
	if differ, _ := underExemptions(t, before, after, ex); !slices.Equal(differ, []string{
		"p [test]: func example.com/m/p.TestA differs",
		"p/a_test.go:5:28: helperNew resolves to example.com/m/p.helperNew, before example.com/m/p.helperOld",
	}) {
		t.Fatalf("without beforeKey: differ %q; want TestA's", differ)
	}
	ex.beforeKey = func(key string) string {
		if key == "example.com/m/p.helperOld" {
			return "example.com/m/p.helperNew"
		}
		return key
	}
	if differ, refused := underExemptions(t, before, after, ex); len(differ) > 0 || len(refused) > 0 {
		t.Fatalf("with beforeKey: differ %q, refused %q; want neither", differ, refused)
	}
}

func TestKindVerdictPrintsItsLinesWithoutTheRenameCounts(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	o := renameOutcome{read: []string{"read by the reviewers: a.md"}, kind: kindMove,
		printed: []string{"moved"}}
	if want := "astequal: read by the reviewers: a.md\nastequal: moved\n"; printOutcome(o, &out) != 0 ||
		out.String() != want {
		t.Fatalf("printOutcome: %q; want exit 0 and %q", out.String(), want)
	}
	out.Reset()
	o.differ = []string{"x differs"}
	if want := "astequal: x differs\n"; printOutcome(o, &out) != 1 || out.String() != want {
		t.Fatalf("printOutcome: %q; want exit 1 and %q", out.String(), want)
	}
}

func TestRenameVerdictPrintsItsSchemaTwoLinesBeforeTheCounts(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	o := renameOutcome{verdict: verdict{files: 1, decls: 2, idents: 3, renamed: 1}, printed: []string{"subtest a -> b"}}
	want := "astequal: subtest a -> b\nastequal: 1 files, 2 declarations, 3 identifiers equal; 1 objects renamed " +
		"(0 linked)\n"
	if printOutcome(o, &out) != 0 || out.String() != want {
		t.Fatalf("printOutcome: %q; want exit 0 and %q", out.String(), want)
	}
}

func TestSchemaTwoRenameTakesTheV1Path(t *testing.T) {
	t.Parallel()
	const v2Map = `{"schema": 2, "commit": "refactor(p): Old -> New", ` +
		`"go": [{"pkg": "example.com/m/p", "object": "Old", "to": "New"}]}` + "\n"
	files := renamesRenamed("<")
	delete(files, renamesMapPath)
	files[kindMapPath] = []byte(v2Map)
	dir, before, after := renamesRepo(t, files)
	wantRenamesExit(t, dir, 0, renamesConsistentLine, "", kindMapPath, before, after)
	dir1, before1, after1 := renamesRepo(t, renamesRenamed("<"))
	wantRenamesExit(t, dir1, 0, renamesConsistentLine, "", renamesMapPath, before1, after1)
}

func TestMapUnderEitherMapDirectoryIsTheMap(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"docs/sprints/s1-1c-12-renames/TG-1.json":   true,
		"docs/sprints/s1-1c-13-renames/TG-1.json":   true,
		"docs/sprints/s1-1c-13-renames/L1-1.json":   false,
		"x/docs/sprints/s1-1c-13-renames/TG-1.json": false,
		"docs/sprints/s1-1c-13-renames/notes.md":    false,
	} {
		if got := isRenameMap(name); got != want {
			t.Errorf("isRenameMap(%q) = %v, want %v", name, got, want)
		}
		underMapDir := !strings.HasPrefix(name, "x/")
		if got := isCodeReadingMarkdown(name); got == underMapDir && strings.HasSuffix(name, ".json") {
			t.Errorf("isCodeReadingMarkdown(%q) = %v; a .json file under a map directory is left out", name, got)
		}
	}
}

// reshapeRepo commits package p with s_test.go holding TestA and TestB, then splits it into a_test.go and b_test.go
// under a reshape map whose entry adds to, with extra files added beside, and runs the rename mode.
func reshapeRepo(t *testing.T, to string, extra ...string) (int, string) {
	t.Helper()
	const header = "package p\n\nimport \"testing\"\n"
	const testA, testB = "\nfunc TestA(t *testing.T) {}\n", "\nfunc TestB(t *testing.T) {}\n"
	dir := gitRepo(t, src("go.mod", tinyModule, "p/p.go", "package p\n", "p/s_test.go", header+testA+testB))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	mapBody := `{"schema": 2, "commit": "test(p): s_test.go splits", "reshapes": [{"dir": "p", ` +
		`"from": ["s_test.go"], "to": [` + to + `]}]}` + "\n"
	files := src(append([]string{"p/a_test.go", header + testA, "p/b_test.go", header + testB, kindMapPath, mapBody},
		extra...)...)
	after := commitFiles(t, dir, files, "p/s_test.go")
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, after)
	return code, stdout + stderr
}

func TestRenameMapWithReshapesTakesTheReshapeExemptions(t *testing.T) {
	t.Parallel()
	code, out := reshapeRepo(t, `"a_test.go", "b_test.go"`)
	for _, want := range []string{
		"astequal: reshapes[0]: example.com/m/p.TestA moved s_test.go -> a_test.go; the run order skips it\n",
		"astequal: reshapes[0]: example.com/m/p.TestB moved s_test.go -> b_test.go; the run order skips it\n",
	} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("exit %d, output %q; want 0 with %q", code, out, want)
		}
	}
	code, out = reshapeRepo(t, `"a_test.go", "b_test.go"`, "p/c_test.go", "package p\n\nfunc spare() {}\n")
	if want := "astequal: p/c_test.go is added or deleted and no files or packages entry pairs it\n"; code != 2 ||
		!strings.Contains(out, want) {
		t.Fatalf("with an unlisted file: exit %d, output %q; want 2 with %q", code, out, want)
	}
}
