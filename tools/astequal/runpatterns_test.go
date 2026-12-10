package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// selfRunFile is package p's test file whose TEST re-runs itself by the pattern PATTERN, beside TestOldX.
const selfRunFile = "package p\n\nimport \"testing\"\n\nfunc run(args ...string) {}\n\n" +
	"func TEST(t *testing.T) {\n\trun(\"-test.run=PATTERN\")\n}\n\nfunc TestOldX(t *testing.T) {}\n"

// selfRunChecks renames TestOld to TestNew under a schema-2 map with the given literals over two sides whose
// patterns are before and after, and returns the outcome of the schema-2 checks.
func selfRunChecks(t *testing.T, before, after string, literals ...literalEdit) renameOutcome {
	t.Helper()
	fset := token.NewFileSet()
	file := func(test, pattern string) string {
		return strings.NewReplacer("TEST", test, "PATTERN", pattern).Replace(selfRunFile)
	}
	b := module(t, fset, "p/p.go", "package p\n", "p/x_test.go", file("TestOld", before))
	a := module(t, fset, "p/p.go", "package p\n", "p/x_test.go", file("TestNew", after))
	m := &renameMap{schema: 2, literals: literals,
		goNames: []goRename{{pkg: pkgP, object: "TestOld", path: parseObjectPath("TestOld"), to: "TestNew"}}}
	o, err := withRenameV2Checks(verdict{}, b, a, m, fset)
	if err != nil {
		t.Fatalf("withRenameV2Checks: %v", err)
	}
	return o
}

// patternEntry is the literals entry renaming TestOld in the pattern on line 8.
var patternEntry = literalEdit{file: "p/x_test.go", line: 8, from: "TestOld", to: "TestNew"}

func TestRunPatternLiteralLeftStaleIsRefused(t *testing.T) {
	t.Parallel()
	o := selfRunChecks(t, "^TestOld$", "^TestOld$")
	want := []string{`go[0]: the run pattern "-test.run=^TestOld$" at p/x_test.go:8 selects TestOld; ` +
		"list its rename in literals"}
	if !slices.Equal(o.refused, want) {
		t.Fatalf("refused %q, differ %q; want refused %q", o.refused, o.differ, want)
	}
}

func TestRunPatternListedSelectsTheRenamedTest(t *testing.T) {
	t.Parallel()
	o := selfRunChecks(t, "^TestOld$", "^TestNew$", patternEntry)
	if len(o.refused)+len(o.differ) > 0 {
		t.Fatalf("refused %q, differ %q; want neither", o.refused, o.differ)
	}
}

func TestRunPatternListedButSelectingAnotherSetDiffers(t *testing.T) {
	t.Parallel()
	o := selfRunChecks(t, "^TestOld", "^TestNew", patternEntry)
	want := []string{"run pattern at p/x_test.go:8: selects [TestNew], before [TestNew TestOldX]"}
	if len(o.refused) > 0 || !slices.Equal(o.differ, want) {
		t.Fatalf("refused %q, differ %q; want differ %q", o.refused, o.differ, want)
	}
}

func TestRunPatternThatDoesNotCompileIsNotJudged(t *testing.T) {
	t.Parallel()
	o := selfRunChecks(t, "(", "(")
	want := "run pattern at p/x_test.go:8 does not compile; not judged"
	if len(o.refused)+len(o.differ) > 0 || !slices.Contains(o.printed, want) {
		t.Fatalf("printed %q, refused %q, differ %q; want the not-judged line", o.printed, o.refused, o.differ)
	}
}

func TestRunPatternFormsAreFound(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/x_test.go", `package p

import "testing"

func run(args ...string) {}

func TestForms(t *testing.T) {
	run("-test.run=^A$", "-run=^B$")
	run("-test.run", "^C$")
	_ = []string{"-run", "^D$"}
	run("-test.run=" + "^E$")
	run("-test.run=^" + t.Name() + "$")
}
`)
	var got []string
	for _, p := range runPatterns(c) {
		got = append(got, p.pattern)
	}
	if want := []string{"^A$", "^B$", "^C$", "^D$", "^E$"}; !slices.Equal(got, want) {
		t.Fatalf("patterns %q, want %q", got, want)
	}
}

func TestRunPatternSelectsTopLevelTestsAsGoTestSplitsIt(t *testing.T) {
	t.Parallel()
	for re, want := range map[string]string{
		"^TestA$":        "^TestA$",
		"^TestA$/sub":    "^TestA$",
		"^Test(A|B/x)$":  "^Test(A|B/x)$",
		"[/|]x/y":        "[/|]x",
		`A\/b/c`:         `A\/b`,
		"A/x|B/y":        "(?:A)|(?:B)",
		"TestA|TestB":    "(?:TestA)|(?:TestB)",
		"]A/b":           "]A",
		"[[]x]/y|(z/w)/": "(?:[[]x])|(?:(z/w))",
	} {
		if got := firstRunElement(re); got != want {
			t.Errorf("firstRunElement(%q) = %q, want %q", re, got, want)
		}
	}
}

// v2PatternChecks runs a schema-2 map's checks over the files before and after, the map renaming each of renames'
// test functions of package p (old, new pairs) and listing literals.
func v2PatternChecks(t *testing.T, renames []string, literals []literalEdit, before, after []string) renameOutcome {
	t.Helper()
	fset := token.NewFileSet()
	m := &renameMap{schema: 2, literals: literals}
	for i := 0; i < len(renames); i += 2 {
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: renames[i], path: parseObjectPath(renames[i]),
			to: renames[i+1]})
	}
	o, err := withRenameV2Checks(verdict{}, module(t, fset, before...), module(t, fset, after...), m, fset)
	if err != nil {
		t.Fatalf("withRenameV2Checks: %v", err)
	}
	return o
}

// oneTestFile is package p's test file declaring the test function name alone.
func oneTestFile(name string) string {
	return "package p\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {}\n"
}

func TestRunPatternOfAnotherDirectoryIsNotJudgedByARenameInThisOne(t *testing.T) {
	t.Parallel()
	const qFile = "package q\n\nimport \"testing\"\n\nfunc run(args ...string) {}\n\n" +
		"func TestQ(t *testing.T) {\n\trun(\"-test.run=^TestOld$\")\n}\n\nfunc TestOld(t *testing.T) {}\n"
	side := func(pTest string) []string {
		return []string{"p/p.go", "package p\n", "p/x_test.go", oneTestFile(pTest), "q/q.go", "package q\n",
			"q/x_test.go", qFile}
	}
	o := v2PatternChecks(t, []string{"TestOld", "TestNew"}, nil, side("TestOld"), side("TestNew"))
	if len(o.refused)+len(o.differ) > 0 {
		t.Fatalf("refused %q, differ %q; want neither (q's binary runs q's TestOld, which no entry renames)",
			o.refused, o.differ)
	}
}

func TestRunPatternUnlistedThatNewlySelectsARenamedTestDiffers(t *testing.T) {
	t.Parallel()
	file := func(pattern, other string) string {
		return "package p\n\nimport \"testing\"\n\nfunc run(args ...string) {}\n\nfunc TestBkX(t *testing.T) {\n" +
			"\trun(\"-test.run=" + pattern + "\")\n}\n\nfunc " + other + "(t *testing.T) {}\n"
	}
	side := func(pattern, other string) []string {
		return []string{"p/p.go", "package p\n", "p/x_test.go", file(pattern, other)}
	}
	renames := []string{"TestOther", "TestBkOther"}
	o := v2PatternChecks(t, renames, nil, side("TestBk", "TestOther"), side("TestBk", "TestBkOther"))
	want := []string{"run pattern at p/x_test.go:8: selects [TestBkOther TestBkX], before [TestBkX]"}
	if len(o.refused) > 0 || !slices.Equal(o.differ, want) {
		t.Fatalf("TestBk: refused %q, differ %q; want differ %q", o.refused, o.differ, want)
	}
	o = v2PatternChecks(t, renames, nil, side("^TestBkX$", "TestOther"), side("^TestBkX$", "TestBkOther"))
	if len(o.refused)+len(o.differ) > 0 {
		t.Fatalf("^TestBkX$: refused %q, differ %q; want neither (it selects TestBkX alone at both sides)", o.refused,
			o.differ)
	}
}

func TestRunPatternFromANamedConstantIsListedByItsDeclaration(t *testing.T) {
	t.Parallel()
	const sameFile = "package p\n\nimport \"testing\"\n\nconst pattern = \"-test.run=^NAME$\"\n\n" +
		"func run(args ...string) {}\n\nfunc NAME(t *testing.T) {\n\trun(pattern)\n}\n"
	const chained = "package p\n\nimport \"testing\"\n\nfunc run(args ...string) {}\n\n" +
		"func NAME(t *testing.T) {\n\trun(\"-test.run=\" + name)\n}\n"
	for _, tc := range []struct {
		name  string
		files []string // path, source pairs, NAME the test's name
		entry literalEdit
	}{
		{"same file", []string{"p/x_test.go", sameFile},
			literalEdit{file: "p/x_test.go", line: 5, from: "TestOld", to: "TestNew"}},
		{"another file", []string{"p/x_test.go", chained, "p/names_test.go", "package p\n\nconst name = \"^NAME$\"\n"},
			literalEdit{file: "p/names_test.go", line: 3, from: "TestOld", to: "TestNew"}},
	} {
		side := func(test string) []string {
			files := []string{"p/p.go", "package p\n"}
			for _, f := range tc.files {
				files = append(files, strings.ReplaceAll(f, "NAME", test))
			}
			return files
		}
		o := v2PatternChecks(t, []string{"TestOld", "TestNew"}, []literalEdit{tc.entry}, side("TestOld"),
			side("TestNew"))
		if len(o.refused)+len(o.differ) > 0 {
			t.Errorf("%s: refused %q, differ %q; want neither (the constant's literal is listed)", tc.name, o.refused,
				o.differ)
		}
	}
}
