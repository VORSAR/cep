package main

import (
	"go/token"
	"slices"
	"testing"
)

// moveFixture is directory p's production file and test file, moved from in the K5 cases below.
var moveFixture = []string{
	"p/p.go", "package p\n\nfunc Prod() {}\n",
	"p/a_test.go", `package p

import "testing"

var one, two = 1, 2

type fake struct{}

func (fake) Write() {}

func init() {}

func TestMain(m *testing.M) { m.Run() }

func TestA(t *testing.T) { _ = one + two }
`,
}

// kindMoveRefusals runs compareKindSides over moveFixture at both sides, its test file the one changed path, under a
// move of decls from p to q.
func kindMoveRefusals(t *testing.T, decls ...string) []string {
	t.Helper()
	fset := token.NewFileSet()
	b, a := module(t, fset, moveFixture...), module(t, fset, moveFixture...)
	b.changed, a.changed = []string{"p/a_test.go"}, []string{"p/a_test.go"}
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: decls}}}
	o, err := compareKindSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o.refused
}

func TestMoveOfAnAbsentDeclarationIsRefused(t *testing.T) {
	t.Parallel()
	want := []string{"moves[0]: decls[0]: p has no object p/p.TestNone"}
	if got := kindMoveRefusals(t, "p/p.TestNone"); !slices.Equal(got, want) {
		t.Fatalf("refused %q, want %q", got, want)
	}
}

func TestMoveOfAProductionDeclarationIsRefused(t *testing.T) {
	t.Parallel()
	want := []string{"moves[0]: decls[0]: p/p.Prod is declared in p/p.go, not a test file"}
	if got := kindMoveRefusals(t, "p/p.Prod"); !slices.Equal(got, want) {
		t.Fatalf("refused %q, want %q", got, want)
	}
}

func TestMoveOfOneNameOfASharedSpecIsRefused(t *testing.T) {
	t.Parallel()
	want := []string{"moves[0]: decls[0]: one shares its declaration with two; move both"}
	if got := kindMoveRefusals(t, "p/p.one"); !slices.Equal(got, want) {
		t.Fatalf("refused %q, want %q", got, want)
	}
}

func TestMoveOfATypeWithoutItsMethodIsRefused(t *testing.T) {
	t.Parallel()
	want := []string{"moves[0]: decls[0]: fake moves without its method Write"}
	if got := kindMoveRefusals(t, "p/p.fake"); !slices.Equal(got, want) {
		t.Fatalf("refused %q, want %q", got, want)
	}
}

func TestMoveOfTestMainIsRefused(t *testing.T) {
	t.Parallel()
	want := []string{"moves[0]: decls[0]: TestMain is harness; a move does not move it",
		"moves[0]: decls[1]: init is harness; a move does not move it"}
	if got := kindMoveRefusals(t, "p/p.TestMain", "p/p.init"); !slices.Equal(got, want) {
		t.Fatalf("refused %q, want %q", got, want)
	}
}

// afterMoveLines type-checks an after side of files and runs the after-side resolution of a move from p to q of
// decls with copies.
func afterMoveLines(t *testing.T, mv testMove, files ...string) (differ, refused []string) {
	t.Helper()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, files...), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	return moveAfterSideLines(c, 0, mv)
}

// movedTo is TestA and its helper in q's test file of package pkg, after the move.
func movedTo(pkg string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nfunc help() {}\n\nfunc TestA(t *testing.T) { help() }\n"
}

func TestMoveThatLeavesTheTestBehindDiffers(t *testing.T) {
	t.Parallel()
	mv := testMove{from: "p", to: "q", decls: []string{"p/p.TestA"}}
	differ, refused := afterMoveLines(t, mv, "p/a_test.go", movedTo("p"), "q/b_test.go", movedTo("q"))
	want := []string{"moves[0]: p/p.TestA is still declared at p after the move (a duplicate of the test or helper)"}
	if !slices.Equal(differ, want) || len(refused) > 0 {
		t.Fatalf("differ %q, refused %q; want differ %q", differ, refused, want)
	}
}

func TestMoveNotDeclaredInItsDestinationDiffers(t *testing.T) {
	t.Parallel()
	mv := testMove{from: "p", to: "q", decls: []string{"p/p.TestA"}}
	differ, _ := afterMoveLines(t, mv, "q/b_test.go", "package q\n")
	want := []string{"moves[0]: p/p.TestA is not declared in q after the move"}
	if !slices.Equal(differ, want) {
		t.Fatalf("differ %q; want %q", differ, want)
	}
}

func TestMoveDeclaredInBothDestinationPackagesIsRefused(t *testing.T) {
	t.Parallel()
	mv := testMove{from: "p", to: "q", decls: []string{"p/p.TestA"}}
	_, refused := afterMoveLines(t, mv, "q/b_test.go", movedTo("q"), "q/c_test.go", movedTo("q_test"))
	want := []string{"moves[0]: decls[0]: TestA is declared in both q and q_test of q"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q; want %q", refused, want)
	}
}

func TestCopyNotDeclaredAfterDiffers(t *testing.T) {
	t.Parallel()
	mv := testMove{from: "p", to: "q", decls: []string{"p/p.TestA"},
		copies: []pathMove{{from: "p/p.help", to: "q/q.help"}, {from: "p/p.other", to: "q/q.other"}}}
	differ, _ := afterMoveLines(t, mv, "q/b_test.go", movedTo("q"))
	want := []string{"moves[0]: copies[1]: q/q.other is not declared after the move"}
	if !slices.Equal(differ, want) {
		t.Fatalf("differ %q; want %q", differ, want)
	}
}

func TestMovePastItsResolutionIsJudgedAtTheAfterSideAndIsNotYetPassed(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	b := module(t, fset, moveFixture...)
	a := module(t, fset, slices.Concat(moveFixture, []string{"q/b_test.go", movedTo("q"), "q/c_test.go",
		movedTo("q_test")})...)
	b.changed = []string{"p/a_test.go", "q/b_test.go", "q/c_test.go"}
	a.changed = b.changed
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA"}}}}
	o, err := compareKindSides(b, a, m, fset)
	want := []string{"moves[0]: decls[0]: TestA is declared in both q and q_test of q", "move is not built"}
	if err != nil || !slices.Equal(o.refused, want) {
		t.Fatalf("refused %q, err %v; want %q", o.refused, err, want)
	}
}
