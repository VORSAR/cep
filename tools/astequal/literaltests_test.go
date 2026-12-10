package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// literalTestsOf type-checks files and checks one literals entry: from "old" to "new" in the first string literal
// spelled "old" of file, with the given test key.
func literalTestsOf(t *testing.T, file string, tests []string, files ...string) (printed, refused []string) {
	t.Helper()
	fset := token.NewFileSet()
	s := module(t, fset, files...)
	c, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	var lit *ast.BasicLit
	ast.Inspect(c.files[file], func(n ast.Node) bool {
		if b, ok := n.(*ast.BasicLit); ok && b.Value == `"old"` && lit == nil {
			lit = b
		}
		return lit == nil
	})
	if lit == nil {
		t.Fatalf("%s holds no \"old\"", file)
	}
	offset := fset.Position(lit.Pos()).Offset + 1
	edit := literalEdit{file: file, line: strings.Count(string(s.files[file][:offset]), "\n") + 1, from: "old",
		to: "new", tests: tests}
	return literalTestChecks(c, s, []goLiteral{{lit: lit, offset: offset, within: 1, edit: edit}})
}

// subtestFile is TestT running the subtest "old" and TestU running none.
const subtestFile = `package p_test

import "testing"

func TestT(t *testing.T) {
	t.Run("old", func(t *testing.T) {})
}

func TestU(t *testing.T) {}
`

func TestV2SubtestLiteralPrintsItsTest(t *testing.T) {
	t.Parallel()
	printed, refused := literalTestsOf(t, "p/x_test.go", nil, "p/x_test.go", subtestFile)
	if want := []string{"subtest old -> new run by go:example.com/m/p.TestT"}; !slices.Equal(printed, want) ||
		len(refused) > 0 {
		t.Fatalf("printed %q, refused %q; want printed %q", printed, refused, want)
	}
}

func TestLiteralTestKeyNamingTheEnclosingTestIsEqual(t *testing.T) {
	t.Parallel()
	_, refused := literalTestsOf(t, "p/x_test.go", []string{"go:example.com/m/p.TestT"}, "p/x_test.go", subtestFile)
	if len(refused) > 0 {
		t.Fatalf("refused %q; want none", refused)
	}
}

func TestLiteralTestKeyNamingAnotherTestIsRefused(t *testing.T) {
	t.Parallel()
	_, refused := literalTestsOf(t, "p/x_test.go", []string{"go:example.com/m/p.TestU"}, "p/x_test.go", subtestFile)
	want := []string{"literals[0]: test names go:example.com/m/p.TestU; the literal at p/x_test.go:6 is run by " +
		"go:example.com/m/p.TestT"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q; want %q", refused, want)
	}
}

// tableFiles hold a package-level table whose case "old" TestA ranges over in another file and TestB reaches
// through a helper; TestC uses neither.
var tableFiles = []string{
	"p/cases_test.go", "package p\n\nvar cases = []struct{ name string }{{\"old\"}}\n",
	"p/a_test.go", "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tfor range cases {\n\t}\n}\n",
	"p/b_test.go", "package p\n\nimport \"testing\"\n\nfunc each() int { return len(cases) }\n\n" +
		"func TestB(t *testing.T) { _ = each() }\n\nfunc TestC(t *testing.T) {}\n",
}

func TestLiteralInAPackageTableNamesEveryTestThatRunsIt(t *testing.T) {
	t.Parallel()
	both := []string{"go:example.com/m/p.TestA", "go:example.com/m/p.TestB"}
	if _, refused := literalTestsOf(t, "p/cases_test.go", both, tableFiles...); len(refused) > 0 {
		t.Fatalf("[TestA TestB]: refused %q; want none", refused)
	}
	_, refused := literalTestsOf(t, "p/cases_test.go", both[:1], tableFiles...)
	want := []string{"literals[0]: test names go:example.com/m/p.TestA; the literal at p/cases_test.go:3 is run by " +
		"go:example.com/m/p.TestA, go:example.com/m/p.TestB"}
	if !slices.Equal(refused, want) {
		t.Fatalf("[TestA]: refused %q; want %q", refused, want)
	}
}

func TestLiteralInAGroupedVarBlockNamesTheTestsOfItsOwnSpec(t *testing.T) {
	t.Parallel()
	files := []string{"p/a_test.go", `package p

import "testing"

var (
	casesA = []string{"old"}
	casesB = []string{"x"}
)

func TestA(t *testing.T) { _ = casesA }

func TestB(t *testing.T) { _ = casesB }
`}
	printed, refused := literalTestsOf(t, "p/a_test.go", []string{"go:example.com/m/p.TestA"}, files...)
	want := []string{"subtest old -> new run by go:example.com/m/p.TestA"}
	if len(refused) > 0 || !slices.Equal(printed, want) {
		t.Fatalf("printed %q, refused %q; want printed %q and nothing refused", printed, refused, want)
	}
}

func TestLiteralInAHelperReachedThroughAFakeMethodNamesItsTests(t *testing.T) {
	t.Parallel()
	files := []string{"p/a_test.go", `package p

import "testing"

type fake struct{}

func (fake) Name() string { return "old" }

func TestA(t *testing.T) { _ = fake{} }

func TestB(t *testing.T) {}
`}
	if _, refused := literalTestsOf(t, "p/a_test.go", []string{"go:example.com/m/p.TestA"}, files...); len(refused) > 0 {
		t.Fatalf("refused %q; want none", refused)
	}
}

func TestLiteralNoTestReachesWithATestKeyIsRefused(t *testing.T) {
	t.Parallel()
	files := []string{"p/a_test.go", `package p

import (
	"flag"
	"testing"
)

var verbose = flag.Bool("verbose", false, "old")

func TestA(t *testing.T) {}
`}
	printed, refused := literalTestsOf(t, "p/a_test.go", []string{"go:example.com/m/p.TestA"}, files...)
	want := []string{"literals[0]: no test reaches the literal at p/a_test.go:8; drop its test key"}
	if !slices.Equal(refused, want) || !slices.Equal(printed, []string{"subtest old -> new run by no test"}) {
		t.Fatalf("printed %q, refused %q; want refused %q", printed, refused, want)
	}
}

func TestV2RenamePrintsTheTestsThatRunItsLiterals(t *testing.T) {
	t.Parallel()
	const testFile = "package p_test\n\nimport \"testing\"\n\nfunc NAME() string { return \"x\" }\n\n" +
		"func TestT(t *testing.T) {\n\tt.Run(\"NAME\", func(t *testing.T) {\n\t\t_ = NAME()\n\t})\n}\n"
	fset := token.NewFileSet()
	b := module(t, fset, "p/a.go", "package p\n", "p/x_test.go", strings.ReplaceAll(testFile, "NAME", "oldName"))
	a := module(t, fset, "p/a.go", "package p\n", "p/x_test.go", strings.ReplaceAll(testFile, "NAME", "newName"))
	m := &renameMap{schema: 2,
		goNames: []goRename{{pkg: pkgP + "_test", object: "oldName", path: parseObjectPath("oldName"), to: "newName"}},
		literals: []literalEdit{{file: "p/x_test.go", line: 8, from: "oldName", to: "newName",
			tests: []string{"go:example.com/m/p.TestU"}}}}
	o, err := withRenameV2Checks(verdict{}, b, a, m, fset)
	wantPrinted := []string{"subtest oldName -> newName run by go:example.com/m/p.TestT"}
	wantRefused := []string{"literals[0]: test names go:example.com/m/p.TestU; the literal at p/x_test.go:8 is run " +
		"by go:example.com/m/p.TestT"}
	if err != nil || !slices.Equal(o.printed, wantPrinted) || !slices.Equal(o.refused, wantRefused) {
		t.Fatalf("withRenameV2Checks: printed %q, refused %q, err %v; want printed %q, refused %q", o.printed,
			o.refused, err, wantPrinted, wantRefused)
	}
	m.schema = 1
	if o, err := withRenameV2Checks(verdict{}, b, a, m, fset); err != nil || len(o.printed)+len(o.refused) > 0 {
		t.Fatalf("schema 1: printed %q, refused %q, err %v; want none", o.printed, o.refused, err)
	}
}

// literalsOnlyRepo commits a test file whose failure message is message, then the file with afterMessage and a
// literals-only map listing entries, and runs the rename mode over the two commits.
func literalsOnlyRepo(t *testing.T, afterMessage, entries string) (int, string) {
	t.Helper()
	file := func(message string) string {
		return "package p_test\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\tt.Fatal(\"" + message +
			"\")\n}\n\nfunc TestY(t *testing.T) {\n\tt.Fatal(\"second G8-41 check\")\n}\n"
	}
	dir := gitRepo(t, src("go.mod", tinyModule, "p/p.go", "package p\n", "p/x_test.go", file("check G8-41 failed")))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	mapBody := `{"schema": 2, "commit": "test(p): failure messages without history ids", "literals": [` + entries +
		"]}\n"
	after := commitFiles(t, dir, src("p/x_test.go", file(afterMessage), kindMapPath, mapBody))
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, after)
	return code, stdout + stderr
}

func TestLiteralsOnlyMapAllowsEachListedEdit(t *testing.T) {
	t.Parallel()
	code, out := literalsOnlyRepo(t, "check the drain failed",
		`{"file": "p/x_test.go", "line": 6, "from": "G8-41", "to": "the drain"}`)
	if code != 0 || !strings.Contains(out, "astequal: subtest check G8-41 failed -> check the drain failed run by "+
		"go:example.com/m/p.TestX\n") {
		t.Fatalf("exit %d, output %q; want 0 with the literal's line", code, out)
	}
}

func TestLiteralsOnlyMapUnlistedEditDiffers(t *testing.T) {
	t.Parallel()
	code, out := literalsOnlyRepo(t, "check the drain failed now",
		`{"file": "p/x_test.go", "line": 6, "from": "G8-41", "to": "the drain"}`)
	if code != 1 || !strings.Contains(out, "func example.com/m/p_test.TestX differs") {
		t.Fatalf("exit %d, output %q; want 1, TestX differs", code, out)
	}
}

// dataLiteralsOnlyRepo commits a data file whose message is "check G8-41 failed", then message under a literals-only
// map renaming G8-41 to "the drain" there, and runs the rename mode over the two commits.
func dataLiteralsOnlyRepo(t *testing.T, message string) (int, string) {
	t.Helper()
	dir := gitRepo(t, src("go.mod", tinyModule, "p/p.go", "package p\n", "p/data.json",
		`{"message": "check G8-41 failed"}`+"\n"))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	mapBody := `{"schema": 2, "commit": "test(p): messages without history ids", "literals": [` +
		`{"file": "p/data.json", "line": 1, "from": "G8-41", "to": "the drain"}]}` + "\n"
	after := commitFiles(t, dir, src("p/data.json", `{"message": "`+message+`"}`+"\n", kindMapPath, mapBody))
	code, stdout, stderr := renamesIn(dir, kindMapPath, before, after)
	return code, stdout + stderr
}

func TestLiteralsOnlyMapAllowsEachListedDataFileEdit(t *testing.T) {
	t.Parallel()
	if code, out := dataLiteralsOnlyRepo(t, "check the drain failed"); code != 0 {
		t.Fatalf("exit %d, output %q; want 0", code, out)
	}
}

func TestLiteralsOnlyMapUnlistedDataFileEditDiffers(t *testing.T) {
	t.Parallel()
	code, out := dataLiteralsOnlyRepo(t, "check the drain failed now")
	if want := "astequal: p/data.json:1: differs from the before side with its literals applied\n"; code != 1 ||
		!strings.Contains(out, want) {
		t.Fatalf("exit %d, output %q; want 1 with %q", code, out, want)
	}
}
