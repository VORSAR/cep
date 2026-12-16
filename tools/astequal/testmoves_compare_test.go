package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// extTest is an external test file of package p's directory DIR (package PKG) holding helper and TestA, which
// checks helper's value against WANT; TestB, with KEEP, stays behind.
const extTest = `package PKG

import (
	"testing"

	"example.com/m/p"
)

func helper() int { return p.Exported() }

func TestA(t *testing.T) {
	if helper() != WANT {
		t.Fatal("bad")
	}
}
`

// moveTestFile is extTest for package pkg with want.
func moveTestFile(pkg, want string) string {
	return strings.NewReplacer("PKG", pkg, "WANT", want).Replace(extTest)
}

const (
	moveProd = "package p\n\nfunc Exported() int { return 1 }\n\nfunc unexported() int { return 2 }\n"
)

// stayBehindFile is p's test file after the move: helper, still used by TestB, which stays.
const stayBehindFile = "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\n" +
	"func helper() int { return p.Exported() }\n\nfunc TestB(t *testing.T) { _ = helper() }\n"

// movedSides are p's TestA and its helper before, and TestA moved into q with helper copied after, q's file being
// after and p's behind; TestB stays in p and still uses p's helper.
func movedSides(t *testing.T, after, behind string, extraBefore ...string) (bc, ac *typeCheckedSide, b, a side) {
	t.Helper()
	fset := token.NewFileSet()
	b = module(t, fset, slices.Concat([]string{"p/p.go", moveProd, "p/a_test.go", moveTestFile("p_test", "1") +
		"\nfunc TestB(t *testing.T) { _ = helper() }\n"}, extraBefore)...)
	a = module(t, fset, "p/p.go", moveProd, "p/a_test.go", behind, "q/a_test.go", after)
	b.changed = []string{"p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	var err error
	if bc, err = checkSide(b, fset); err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	if ac, err = checkSide(a, fset); err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	return bc, ac, b, a
}

// testAMove moves TestA from p to q, copying helper, with qualifiers.
func testAMove(qualifiers map[string]string, copies ...pathMove) *renameMap {
	return &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA"},
		qualifiers: qualifiers, copies: copies}}}
}

var helperCopy = pathMove{from: "p/p_test.helper", to: "q/q_test.helper"}

func TestMoveFromExternalTestPackageWithQualifiersKeptIsEqualUnderTheMoveExemptions(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), stayBehindFile)
	ex, _, differ, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if len(differ)+len(refused) > 0 {
		t.Fatalf("proveTestMoves: differ %q, refused %q; want neither", differ, refused)
	}
	if !ex.accounted["q/a_test.go"] || ex.accounted["p/a_test.go"] {
		t.Fatalf("accounted %v: want q/a_test.go alone", ex.accounted)
	}
	wholeDiffer, wholeRefused := compareUnderExemptions(bc, ac, b, a, ex)
	if len(wholeDiffer)+len(wholeRefused) > 0 {
		t.Fatalf("compareUnderExemptions: differ %q, refused %q; want neither", wholeDiffer, wholeRefused)
	}
}

func TestMoveWithOneStatementChangedDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "2"), stayBehindFile)
	_, _, differ, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if len(refused) > 0 || len(differ) == 0 || differ[0] != "q/q_test.TestA differs from p/p_test.TestA moved" {
		t.Fatalf("differ %q, refused %q; want q/q_test.TestA differs from p/p_test.TestA moved", differ, refused)
	}
}

func TestMoveWithAWeakenedHelperCopyDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, strings.Replace(moveTestFile("q_test", "1"), "return p.Exported()",
		"return p.Exported() * 1", 1), stayBehindFile)
	_, _, differ, _ := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if len(differ) == 0 || differ[0] != "q/q_test.helper differs from p/p_test.helper moved" {
		t.Fatalf("differ %q; want q/q_test.helper differs from p/p_test.helper moved", differ)
	}
}

func TestMoveUsingATestDeclarationNeitherMovedNorCopiedIsRefused(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), stayBehindFile)
	_, _, _, refused := proveTestMoves(bc, ac, b, a, testAMove(nil))
	want := []string{"moves[0]: decls[0]: p/p_test.TestA uses example.com/m/p_test.helper (p/a_test.go:12), " +
		"a test declaration of p that is neither moved nor copied"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestMoveOntoANameTheDestinationDeclaresIsRefused(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), stayBehindFile, "q/b_test.go",
		"package q_test\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	_, _, _, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	want := []string{`moves[0]: decls[0]: "TestA" is already declared at q/b_test.go:5 in q_test`}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestMoveChangingAnUnlistedDeclarationDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), strings.Replace(stayBehindFile, "return p.Exported()",
		"return p.Exported() + 1", 1))
	ex, _, differ, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if len(differ)+len(refused) > 0 {
		t.Fatalf("proveTestMoves: differ %q, refused %q; want neither", differ, refused)
	}
	wholeDiffer, _ := compareUnderExemptions(bc, ac, b, a, ex)
	if len(wholeDiffer) == 0 || wholeDiffer[0] != "p [package p_test test]: func example.com/m/p_test.helper differs" {
		t.Fatalf("compareUnderExemptions: differ %q; want p's helper differs", wholeDiffer)
	}
}

func TestMoveIntoAnotherPackageKeepingAnUnexportedNameIsRefused(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	const internalTest = "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif unexported() != 2 {\n" +
		"\t\tt.Fatal(\"bad\")\n\t}\n}\n"
	b := module(t, fset, "p/p.go", moveProd, "p/a_test.go", internalTest)
	a := module(t, fset, "p/p.go", moveProd, "q/a_test.go",
		"package q_test\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	b.changed, a.changed = []string{"p/a_test.go", "q/a_test.go"}, []string{"p/a_test.go", "q/a_test.go"}
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatal(err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatal(err)
	}
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA"}}}}
	_, _, _, refused := proveTestMoves(bc, ac, b, a, m)
	want := []string{"moves[0]: decls[0]: p/p.TestA uses example.com/m/p.unexported (p/a_test.go:6), which q_test " +
		"cannot reach"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

// internalMoveRefusals moves an in-package test of p calling Exported unqualified into q_test, where it calls
// p.Exported, under qualifiers, and returns proveTestMoves' differ and refused lines.
func internalMoveRefusals(t *testing.T, qualifiers map[string]string) (differ, refused []string) {
	t.Helper()
	fset := token.NewFileSet()
	const body = "(t *testing.T) {\n\tif QExported() != 1 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
	b := module(t, fset, "p/p.go", moveProd, "p/a_test.go", "package p\n\nimport \"testing\"\n\nfunc TestA"+
		strings.ReplaceAll(body, "Q", ""))
	a := module(t, fset, "p/p.go", moveProd, "q/a_test.go", "package q_test\n\nimport (\n\t\"testing\"\n\n"+
		"\t\"example.com/m/p\"\n)\n\nfunc TestA"+strings.ReplaceAll(body, "Q", "p."))
	b.changed, a.changed = []string{"p/a_test.go", "q/a_test.go"}, []string{"p/a_test.go", "q/a_test.go"}
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatal(err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatal(err)
	}
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA"},
		qualifiers: qualifiers}}}
	_, _, differ, refused = proveTestMoves(bc, ac, b, a, m)
	return differ, refused
}

func TestMoveOutOfThePackageWithItsQualifiersAddedIsEqual(t *testing.T) {
	t.Parallel()
	if differ, refused := internalMoveRefusals(t, map[string]string{"p": "p"}); len(differ)+len(refused) > 0 {
		t.Fatalf("differ %q, refused %q; want neither", differ, refused)
	}
}

func TestMoveWithAnUnlistedQualifierChangeIsRefused(t *testing.T) {
	t.Parallel()
	_, refused := internalMoveRefusals(t, map[string]string{})
	want := []string{"moves[0]: qualifiers: p is written unqualified before and p after; list it"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestMoveWithAQualifierThatChangesNothingIsRefused(t *testing.T) {
	t.Parallel()
	_, refused := internalMoveRefusals(t, map[string]string{"p": "p", "testing": "testing"})
	want := []string{`moves[0]: qualifiers: "testing" changes no qualifier`}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestMovePrintsItsCountsWhenNothingDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), stayBehindFile)
	_, printed, differ, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	want := []string{"1 declarations moved, 1 copied, 1 tests; harness, rows and paths equal"}
	if len(differ)+len(refused) > 0 || !slices.Equal(printed, want) {
		t.Fatalf("printed %q, differ %q, refused %q; want printed %q", printed, differ, refused, want)
	}
}

// shadowingLog is package pkg's test file with TestA and the type log, whose own methods override takes the place of
// those bytes.Buffer gives it.
func shadowingLog(pkg, override string) string {
	return "package " + pkg + "\n\nimport (\n\t\"bytes\"\n\t\"fmt\"\n\t\"testing\"\n)\n\ntype log struct{ bytes.Buffer }\n\n" + override +
		"\nfunc TestA(t *testing.T) {\n\tif fmt.Sprint(&log{}) == \"mine\" {\n\t\tt.Fatal(\"ran\")\n\t}\n}\n"
}

// The destination's log has no String method of its own: the name is found, promoted from bytes.Buffer, which no file
// of the module declares.
func TestMoveLosingAMethodAnEmbeddedTypeGivesTooIsRefused(t *testing.T) {
	t.Parallel()
	const override = "func (*log) String() string { return \"mine\" }\n"
	both := []string{"p/p.go", "package p\n", "q/q.go", "package q\n"}
	move := func(after string) renameOutcome {
		return runMoveOutcome(t, append([]string{"p/a_test.go", shadowingLog("p_test", override)}, both...),
			append([]string{"q/a_test.go", shadowingLog("q_test", after)}, both...), testMove{from: "p", to: "q",
				decls: []string{"p/p_test.TestA", "p/p_test.log", "p/p_test.log.String"}})
	}
	const want = "moves[0]: decls[2]: q/q_test.log.String is declared in no file of the module after the move"
	if o := move(""); !slices.Contains(o.refused, want) {
		t.Errorf("differ %q, refused %q; want refused to hold %q", o.differ, o.refused, want)
	}
	noOutcome(t, move(override))
}
