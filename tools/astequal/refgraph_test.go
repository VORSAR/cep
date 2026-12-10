package main

import (
	"go/token"
	"maps"
	"slices"
	"testing"
)

// refgraphFiles is a package whose TestA builds a fake through a helper and never calls the fake's methods, which a
// sink would call through an interface; TestB uses nothing; the external TestC calls an exported helper of the
// in-package test file.
var refgraphFiles = []string{
	"p/a_test.go", `package p

import "testing"

type fake struct{}

func (fake) Write() string { return label }

func (*fake) Close() {}

var label = "x"

func build() any { return fake{} }

func Helper() int { return 1 }

func TestA(t *testing.T) { _ = build() }

func TestB(t *testing.T) {}
`,
	"p/x_test.go", `package p_test

import (
	"testing"

	"example.com/m/p"
)

func TestC(t *testing.T) { _ = p.Helper() }

func TestMain(m *testing.M) { _ = p.Helper(); m.Run() }
`,
	"p/p.go", "package p\n",
}

// refgraphOf type-checks refgraphFiles and builds the reference graph of directory p.
func refgraphOf(t *testing.T) *referenceGraph {
	t.Helper()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, refgraphFiles...), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	return newReferenceGraph(c, map[string]bool{"p": true})
}

func TestReachedFollowsAReceiverTypeToItsMethods(t *testing.T) {
	t.Parallel()
	g := refgraphOf(t)
	got := slices.Sorted(maps.Keys(g.reached("example.com/m/p.TestA")))
	want := []string{"example.com/m/p.TestA", "example.com/m/p.build", "example.com/m/p.fake",
		"example.com/m/p.fake.Close", "example.com/m/p.fake.Write", "example.com/m/p.label"}
	if !slices.Equal(got, want) {
		t.Fatalf("reached(TestA) = %q, want %q", got, want)
	}
	if got := slices.Sorted(maps.Keys(g.reached("example.com/m/p.TestB"))); !slices.Equal(got,
		[]string{"example.com/m/p.TestB"}) {
		t.Fatalf("reached(TestB) = %q, want TestB alone", got)
	}
}

func TestReachersAreTheTestFunctionsThatReachADeclaration(t *testing.T) {
	t.Parallel()
	g := refgraphOf(t)
	for key, want := range map[string][]string{
		"example.com/m/p.label":      {"example.com/m/p.TestA"},
		"example.com/m/p.fake.Close": {"example.com/m/p.TestA"},
		"example.com/m/p.Helper":     {"example.com/m/p_test.TestC"},
		"example.com/m/p.TestB":      {"example.com/m/p.TestB"},
		"example.com/m/p.nothing":    nil,
	} {
		if got := g.reachers(key); !slices.Equal(got, want) {
			t.Errorf("reachers(%s) = %q, want %q", key, got, want)
		}
	}
}

func TestGroupedSpecNamesAreNodesWithTheirOwnUses(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, "p/p.go", "package p\n", "p/a_test.go", `package p

import "testing"

var label = "x"

func pair() (int, int) { return 1, 2 }

var (
	tableA         = []string{label}
	tableB, tableC = len(label), 1
	tableD, tableE = pair()
)

const base = "b"

const (
	k1 = len(base) + iota
	k2
)

func TestC(t *testing.T) { _ = tableC }

func TestE(t *testing.T) { _ = tableE }

func TestK2(t *testing.T) { _ = k2 }
`), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	g := newReferenceGraph(c, map[string]bool{"p": true})
	const p = "example.com/m/p."
	for test, want := range map[string][]string{
		"TestC":  {p + "TestC", p + "tableC"},
		"TestE":  {p + "TestE", p + "pair", p + "tableE"},
		"TestK2": {p + "TestK2", p + "base", p + "k2"},
	} {
		if got := slices.Sorted(maps.Keys(g.reached(p + test))); !slices.Equal(got, want) {
			t.Errorf("reached(%s) = %q, want %q", test, got, want)
		}
	}
	if got, want := g.reachers(p+"label"), []string(nil); !slices.Equal(got, want) {
		t.Errorf("reachers(label) = %q, want none (only tableA and tableB use it)", got)
	}
}
