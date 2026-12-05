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
