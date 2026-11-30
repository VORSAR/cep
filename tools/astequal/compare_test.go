package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// goRenamesOfP is a map renaming objects of package example.com/m/p: object, to pairs.
func goRenamesOfP(renames ...string) *renameMap {
	m := &renameMap{}
	for i := 0; i < len(renames); i += 2 {
		object := renames[i]
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: object, path: parseObjectPath(object), to: renames[i+1]})
	}
	return m
}

// wantMapVerdict runs compareRenamed over two module sides under m and checks the exit class and the refused or
// differ lines (written by hand).
func wantMapVerdict(t *testing.T, m *renameMap, before, after []string, exit int, lines ...string) verdict {
	t.Helper()
	fset := token.NewFileSet()
	v, err := compareRenamed(module(t, fset, before...), module(t, fset, after...), m, fset)
	if err != nil {
		t.Fatalf("compareRenamed: %v", err)
	}
	got := v.differ
	if exit == 2 {
		got = v.refused
	}
	if renamedExit(v) != exit || !slices.Equal(got, lines) {
		t.Fatalf("compareRenamed: exit %d, refused %q, differ %q; want exit %d with %q",
			renamedExit(v), v.refused, v.differ, exit, lines)
	}
	return v
}

// literalSide is p/a.go declaring the variable name on line 3 and returning the literal source lit on line 5.
func literalSide(name, lit string) []string {
	return []string{"p/a.go", "package p\n\nvar " + name + " = 1\n\nfunc F() string { return " + lit + " }\n"}
}

// withLiterals adds literals entries of p/a.go to m: line, from, to triples.
func withLiterals(m *renameMap, triples ...any) *renameMap {
	for i := 0; i < len(triples); i += 3 {
		line, _ := triples[i].(int)
		from, _ := triples[i+1].(string)
		to, _ := triples[i+2].(string)
		m.literals = append(m.literals, literalEdit{file: "p/a.go", line: line, from: from, to: to})
	}
	return m
}

func TestRenamedUnlistedLiteralUnequal(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, goRenamesOfP("Old", "New"), literalSide("Old", `"Old count"`), literalSide("New", `"New count"`),
		1, "p: func "+renamedKeyP+"F differs")
}

func TestRenamedListedLiteralEqual(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, "Old", "New"),
		literalSide("Old", `"Old count"`), literalSide("New", `"New count"`), 0)
}

func TestRenamedListedLiteralNotARenameRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, "Old", "Fresh"),
		literalSide("Old", `"Old count"`), literalSide("New", `"Fresh count"`), 2,
		`literals[0]: "Old" → "Fresh" is not a rename under this map (Old → Fresh is not a pair of the map)`)
}

func TestRenamedLiteralEscapeRunRefused(t *testing.T) {
	t.Parallel()
	// Decoded, "\n" is a line break and "\fired" a form feed before the run ired: the runs differ in number.
	wantMapVerdict(t, withLiterals(goRenamesOfP("n", "fired"), 5, `\n`, `\fired`),
		literalSide("n", `"\n"`), literalSide("fired", `"\fired"`), 2,
		`literals[0]: "\n" → "\fired" is not a rename under this map (runs differ in number)`)
}

func TestRenamedLiteralFormatVerbRunRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("d", "delay"), 5, "%d", "%delay"),
		literalSide("d", `"%d"`), literalSide("delay", `"%delay"`), 2,
		`literals[0]: "%d" → "%delay" is not a rename under this map (run inside a format directive %d)`)
}

func TestRenamedLiteralArgIndexVerbRunRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("d", "delay"), 5, "%[1]d", "%[1]delay"),
		literalSide("d", `"%[1]d"`), literalSide("delay", `"%[1]delay"`), 2,
		`literals[0]: "%[1]d" → "%[1]delay" is not a rename under this map (run inside a format directive %[1]d)`)
}

func TestRenamedLiteralPrecisionVerbRunRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("d", "delay"), 5, "%.2d", "%.2delay"),
		literalSide("d", `"%.2d"`), literalSide("delay", `"%.2delay"`), 2,
		`literals[0]: "%.2d" → "%.2delay" is not a rename under this map (run inside a format directive %.2d)`)
}

func TestRenamedLiteralRunOutsideDirectiveEqual(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("d", "delay"), 5, `"%d d"`, `"%d delay"`),
		literalSide("d", `"%d d"`), literalSide("delay", `"%d delay"`), 0)
}

func TestRenamedMessageChangeRefused(t *testing.T) {
	t.Parallel()
	// G6-23's shape: a reworded message is not a rename, even beside a run the map renames.
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, "Old is bad", "New is invalid"),
		literalSide("Old", `"Old is bad"`), literalSide("New", `"New is invalid"`), 2,
		`literals[0]: "Old is bad" → "New is invalid" is not a rename under this map (bad → invalid is not a pair `+
			`of the map)`)
}

func TestRenamedListedLiteralRenameEqual(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, `"Old"`, `"New"`),
		literalSide("Old", `"Old"`), literalSide("New", `"New"`), 0)
}

func TestRenamedLiteralRewrappedEqual(t *testing.T) {
	t.Parallel()
	// DA-9: the space between the runs becomes a line break.
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, "Old count", `New\ncount`),
		literalSide("Old", `"Old count"`), literalSide("New", `"New\ncount"`), 0)
}

func TestRenamedLiteralEditLeavesStringRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, "Old", `New" + "`),
		literalSide("Old", `"Old count"`), literalSide("New", `"New" + " count"`), 2,
		`literals[0]: "New" + "" does not keep one string literal`)
}

func TestRenamedLiteralOutsideStringRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 3, "Old", "New"),
		literalSide("Old", `"Old count"`), literalSide("New", `"Old count"`), 2,
		`literals[0]: "Old" at p/a.go:3 is not inside one string literal`)
}

func TestRenamedLiteralNotFoundRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 0, "Gone", "New"),
		literalSide("Old", `"Old count"`), literalSide("New", `"New count"`), 2,
		`literals[0]: "Gone" not found in p/a.go`)
}

func TestRenamedGoRepeatedLiteralByLineEqual(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nvar Old = 1\n\nfunc F() string { return \"Old\" }\n\nfunc G() string { return \"Old\" }\n"
	before := []string{"p/a.go", src}
	after := []string{"p/a.go", swapped(src, "Old", "New")}
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 5, `"Old"`, `"New"`, 7, `"Old"`, `"New"`),
		before, after, 0)
	wantMapVerdict(t, withLiterals(goRenamesOfP("Old", "New"), 0, `"Old"`, `"New"`), before, after, 2,
		`literals[0]: ""Old"" occurs 2 times in p/a.go; give its line`)
}

// renamedGoPair is p/a.go renaming Old to New, followed by other path, before, after triples split per side.
func renamedGoPair(triples ...string) (before, after []string) {
	before = []string{"p/a.go", "package p\n\nvar Old = 1\n"}
	after = []string{"p/a.go", "package p\n\nvar New = 1\n"}
	for i := 0; i < len(triples); i += 3 {
		if triples[i+1] != "" {
			before = append(before, triples[i], triples[i+1])
		}
		if triples[i+2] != "" {
			after = append(after, triples[i], triples[i+2])
		}
	}
	return before, after
}

const plantedDriver = "gate/proofs/drivers/test_api_planted.py"

func TestRenamedRuleTListedDriverEqual(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.literals = []literalEdit{{file: plantedDriver, line: 1, from: `"Old"`, to: `"New"`}}
	before, after := renamedGoPair(plantedDriver, "name = \"Old\"\n", "name = \"New\"\n")
	wantMapVerdict(t, m, before, after, 0)
}

func TestRenamedRuleTUnlistedDriverRefused(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair(plantedDriver, "name = \"Old\"\n", "name = \"New\"\n")
	wantMapVerdict(t, goRenamesOfP("Old", "New"), before, after, 2,
		plantedDriver+" changed and is neither compared nor listed")
}

func TestRenamedRegistryEditThroughCompareEqual(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.edits = []lawEdit{{file: "gate/registry.json", pointer: "/rows/0/note", hasPointer: true, from: "Old", to: "New"}}
	before, after := renamedGoPair("gate/registry.json", `{"rows": [{"note": "reads Old"}]}`+"\n",
		`{"rows": [{"note": "reads New"}]}`+"\n")
	wantMapVerdict(t, m, before, after, 0)
	m.edits = nil
	wantMapVerdict(t, m, before, after, 1, `gate/registry.json: /rows/0/note: "reads Old" → "reads New", want "reads Old"`)
}

func TestRenamedUnpairedAddedPathRefused(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair("docs/extra.txt", "", "x\n")
	wantMapVerdict(t, goRenamesOfP("Old", "New"), before, after, 2,
		"docs/extra.txt is added or deleted and no files or packages entry pairs it")
}

func TestRenamedTheMapItselfJudgedByNothing(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair("docs/sprints/s1-1c-12-renames/TG-1.json", "", "{}\n")
	wantMapVerdict(t, goRenamesOfP("Old", "New"), before, after, 0)
}

func TestRenamedPythonOwnedTestdataRefused(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair("gate/runner/testdata/case.txt", "Old\n", "New\n")
	wantMapVerdict(t, goRenamesOfP("Old", "New"), before, after, 2,
		"gate/runner/testdata/case.txt is Python-owned; no Python test regenerates a file")
}

func TestRenamedGoldenNotInTextThroughCompareRefused(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair("q/testdata/case.golden", "Old\n", "New\n")
	wantMapVerdict(t, goRenamesOfP("Old", "New"), before, after, 2,
		"q/testdata/case.golden changed and is not in text (a golden is regenerated only with its test named)")
}

func TestRenamedMarkdownReadByReviewers(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair("docs/notes.md", "Old\n", "New\n")
	v := wantMapVerdict(t, goRenamesOfP("Old", "New"), before, after, 0)
	if want := []string{"read by the reviewers: docs/notes.md"}; !slices.Equal(v.read, want) {
		t.Errorf("read %q, want %q", v.read, want)
	}
}

// TestRenamedRuleRFilePassesTheCore: a text entry's file is not judged by the core (the adapter regenerates it in
// the after side's tree, rule R); gate/nets.json, respaced only, passes rule N.
func TestRenamedRuleRFilePassesTheCore(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.text = []textFile{{file: "q/testdata/case.golden", test: "TestCase", flag: "-update"}}
	before, after := renamedGoPair("gate/nets.json", "{}\n", "{ }\n", "q/testdata/case.golden", "Old\n", "New\n")
	wantMapVerdict(t, m, before, after, 0)
}

func TestRenamedChangedBytesNotLoadedRefused(t *testing.T) {
	t.Parallel()
	before, after := renamedGoPair("docs/x.txt", "Old\n", "New\n")
	fset := token.NewFileSet()
	b, a := module(t, fset, before...), module(t, fset, after...)
	delete(b.files, "docs/x.txt")
	v, err := compareRenamed(b, a, goRenamesOfP("Old", "New"), fset)
	want := []string{"docs/x.txt changed but its bytes were not loaded at the before side"}
	if err != nil || !slices.Equal(v.refused, want) {
		t.Fatalf("compareRenamed: err %v, refused %q; want %q", err, v.refused, want)
	}
}

func TestRenamedLinkedMethodListedEqual(t *testing.T) {
	t.Parallel()
	after := swapped(countedShape, "Stats() Stats", "Snapshot() Stats", "c.Stats()", "c.Snapshot()")
	v := wantMapVerdict(t, goRenamesOfP("T.Stats", "Snapshot", "Counted.Stats", "Snapshot"),
		[]string{"p/a.go", countedShape}, []string{"p/a.go", after}, 0)
	want := []string{"linked example.com/m/p.Counted.Stats -> Snapshot", "linked example.com/m/p.T.Stats -> Snapshot"}
	if !slices.Equal(v.linked, want) {
		t.Errorf("linked %q, want %q", v.linked, want)
	}
}

func TestRenamedConcreteMethodMissesModuleInterfaceRefused(t *testing.T) {
	t.Parallel()
	after := swapped(countedShape, "func (T) Stats() Stats", "func (T) Snapshot() Stats")
	wantMapVerdict(t, goRenamesOfP("T.Stats", "Snapshot"), []string{"p/a.go", countedShape},
		[]string{"p/a.go", after}, 2,
		"go[0]: example.com/m/p.T.Stats is linked to example.com/m/p.Counted.Stats (T satisfies Counted); add it "+
			"to the map with the same to",
		"go[0]: example.com/m/p.T.Stats → Snapshot makes T stop satisfying Counted, tested at p/a.go:16")
}

func TestRenamedMovedNonGoFileRefused(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.files = []pathMove{{from: "docs/a.txt", to: "docs/b.txt"}}
	before, after := renamedGoPair("docs/a.txt", "Old\n", "", "docs/b.txt", "", "Old\n")
	wantMapVerdict(t, m, before, after, 2,
		"docs/a.txt is moved by files or packages; the proof cannot judge a moved non-Go file yet",
		"docs/b.txt is moved by files or packages; the proof cannot judge a moved non-Go file yet")
}

// TestRenamedGoLiteralsOverlapRefused lists two entries on overlapping bytes of one Go string literal: each alone is
// a rename, together they are refused with rule T's overlap line (design note §2.8, §2.12 item 9).
func TestRenamedGoLiteralsOverlapRefused(t *testing.T) {
	t.Parallel()
	m := withLiterals(goRenamesOfP("Old", "New"), 5, `"Old`, `"New`, 5, "Old count", "New count")
	wantMapVerdict(t, m, literalSide("Old", `"Old count"`), literalSide("New", `"New count"`), 2,
		`literals[1]: "Old count" overlaps literals[0]`)
}

// TestRenamedLiteralInUnchangedFileRefused lists literals in a Go file the commit does not change and in one at
// neither side: both refused (design note §2.8).
func TestRenamedLiteralInUnchangedFileRefused(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.literals = []literalEdit{{file: "p/b.go", line: 3, from: "Old", to: "New"},
		{file: "p/c.go", line: 1, from: "Old", to: "New"}}
	unchanged := "package p\n\nfunc G() string { return \"Old\" }\n"
	fset := token.NewFileSet()
	before := module(t, fset, "p/a.go", "package p\n\nvar Old = 1\n", "p/b.go", unchanged)
	after := module(t, fset, "p/a.go", "package p\n\nvar New = 1\n", "p/b.go", unchanged)
	before.changed, after.changed = []string{"p/a.go"}, []string{"p/a.go"}
	v, err := compareRenamed(before, after, m, fset)
	want := []string{"literals[0]: p/b.go is not changed by this commit",
		"literals[1]: p/c.go is not changed by this commit"}
	if err != nil || !slices.Equal(v.refused, want) {
		t.Fatalf("compareRenamed: %v, refused %q, differ %q; want refused %q", err, v.refused, v.differ, want)
	}
}

// TestRenamedLiteralInUnchangedNonGoFileRefused lists literals in a driver and a text file the commit does not
// change: refused like a Go file's, whatever the file kind (design note §2.8).
func TestRenamedLiteralInUnchangedNonGoFileRefused(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.literals = []literalEdit{{file: plantedDriver, line: 1, from: `"Old"`, to: `"New"`},
		{file: "docs/x.txt", line: 1, from: "Old", to: "New"}}
	fset := token.NewFileSet()
	before := module(t, fset, "p/a.go", "package p\n\nvar Old = 1\n", plantedDriver, "name = \"Old\"\n",
		"docs/x.txt", "Old\n")
	after := module(t, fset, "p/a.go", "package p\n\nvar New = 1\n", plantedDriver, "name = \"Old\"\n",
		"docs/x.txt", "Old\n")
	before.changed, after.changed = []string{"p/a.go"}, []string{"p/a.go"}
	v, err := compareRenamed(before, after, m, fset)
	want := []string{"literals[0]: " + plantedDriver + " is not changed by this commit",
		"literals[1]: docs/x.txt is not changed by this commit"}
	if err != nil || !slices.Equal(v.refused, want) {
		t.Fatalf("compareRenamed: %v, refused %q, differ %q; want refused %q", err, v.refused, v.differ, want)
	}
}

// TestRenamedLiteralInFileNotCompiledBeforeRefused lists a literal in p/b.go, which the commit adds (paired by a
// files entry) and so no unit compiles at the before side: refused, the proof cannot locate it (design note §2.8).
func TestRenamedLiteralInFileNotCompiledBeforeRefused(t *testing.T) {
	t.Parallel()
	m := goRenamesOfP("Old", "New")
	m.files = []pathMove{{from: "p/z.go", to: "p/b.go"}}
	m.literals = []literalEdit{{file: "p/b.go", line: 3, from: `"Old"`, to: `"New"`}}
	before := []string{"p/a.go", "package p\n\nvar Old = 1\n", "p/z.go", "package p\n\nfunc G() string { return \"Old\" }\n"}
	after := []string{"p/a.go", "package p\n\nvar New = 1\n", "p/b.go", "package p\n\nfunc G() string { return \"New\" }\n"}
	wantMapVerdict(t, m, before, after, 2,
		"literals[0]: p/b.go is not compiled at the before side; the proof cannot locate it")
}

// renamedGoldenSides are p/p.go's twoStructs with Alpha renamed to Gamma, each side holding api/exports.golden as
// given.
func renamedGoldenSides(beforeGolden, afterGolden string) (before, after []string) {
	return []string{"p/p.go", twoStructs, goldenPath, beforeGolden},
		[]string{"p/p.go", strings.Replace(twoStructs, "Alpha", "Gamma", 1), goldenPath, afterGolden}
}

// TestRenamedGoldenProjectedEqual is design note §6's public rename with the golden updated: rule G projects the
// before golden per object and the after golden holds exactly the projected entries.
func TestRenamedGoldenProjectedEqual(t *testing.T) {
	t.Parallel()
	before, after := renamedGoldenSides(twoStructsGolden,
		"p Beta type type Beta struct {\n\tCount int\n}\np Gamma type type Gamma struct {\n\tName string\n}\n")
	wantMapVerdict(t, goRenamesOfP("Alpha", "Gamma"), before, after, 0)
}

// TestRenamedGoldenProjectionMissingThroughCompareUnequal: the golden changed but still spells the old entry, so
// the projected entry is missing and the old one extra (exit 1).
func TestRenamedGoldenProjectionMissingThroughCompareUnequal(t *testing.T) {
	t.Parallel()
	before, after := renamedGoldenSides(twoStructsGolden, "\n"+twoStructsGolden)
	wantMapVerdict(t, goRenamesOfP("Alpha", "Gamma"), before, after, 1,
		"golden: entry missing p Gamma type type Gamma struct {\n\tName string\n}",
		"golden: entry extra p Alpha type type Alpha struct {\n\tName string\n}")
}

// TestRenamedGoldenProjectionErrorRefused: a before golden entry no declaration prints cannot be projected (exit 2).
func TestRenamedGoldenProjectionErrorRefused(t *testing.T) {
	t.Parallel()
	stale := twoStructsGolden + "p Delta type type Delta int\n"
	before, after := renamedGoldenSides(stale, stale)
	wantMapVerdict(t, goRenamesOfP("Alpha", "Gamma"), before, after, 2,
		"golden: no declaration of the before side prints the entry p Delta type type Delta int")
}
