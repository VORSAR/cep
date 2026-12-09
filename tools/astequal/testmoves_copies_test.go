package main

import (
	"fmt"
	"go/token"
	"slices"
	"strings"
	"testing"
)

func TestCopyWithNoUseLeftIsRefused(t *testing.T) {
	t.Parallel()
	behind := "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\n" +
		"func helper() int { return p.Exported() }\n\nfunc TestB(t *testing.T) {}\n"
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), behind)
	_, _, _, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	want := []string{"moves[0]: copies[0]: p/p_test.helper has no use left in p; move it (decls) instead of copying it"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestCopyMadeByAnEarlierMoveIsProvenAgain(t *testing.T) {
	t.Parallel()
	earlier := "package q_test\n\nimport \"example.com/m/p\"\n\nfunc helper() int { return p.Exported() }\n"
	moved := movedTestAOnly
	bc, ac, b, a := movedSidesWithDestination(t, earlier, earlier, moved)
	_, _, differ, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if len(differ)+len(refused) > 0 {
		t.Fatalf("differ %q, refused %q; want neither", differ, refused)
	}
}

func TestCopyChangingAnExistingToIsRefused(t *testing.T) {
	t.Parallel()
	earlier := "package q_test\n\nimport \"example.com/m/p\"\n\nfunc helper() int { return p.Exported() }\n"
	changed := strings.Replace(earlier, "p.Exported()", "p.Exported() + 0", 1)
	moved := movedTestAOnly
	bc, ac, b, a := movedSidesWithDestination(t, earlier, changed, moved)
	_, _, differ, _ := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	want := "moves[0]: copies[0]: q/q_test.helper changes in a move commit; a body change first"
	if !slices.Contains(differ, want) {
		t.Fatalf("differ %q, want it to hold %q", differ, want)
	}
}

// movedSidesWithDestination are movedSides whose destination q already holds a test file b_test.go, earlier before
// and later after, beside the moved file.
func movedSidesWithDestination(t *testing.T, earlier, later, moved string) (bc, ac *typeCheckedSide, b, a side) {
	t.Helper()
	fset := token.NewFileSet()
	b = module(t, fset, "p/p.go", moveProd, "p/a_test.go", moveTestFile("p_test", "1")+
		"\nfunc TestB(t *testing.T) { _ = helper() }\n", "q/b_test.go", earlier)
	a = module(t, fset, "p/p.go", moveProd, "p/a_test.go", stayBehindFile, "q/a_test.go", moved, "q/b_test.go", later)
	b.changed = []string{"p/a_test.go", "q/a_test.go", "q/b_test.go"}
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

// movedTestAOnly is TestA moved into q_test, where an earlier move already copied helper.
const movedTestAOnly = "package q_test\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif helper() != 1 {\n" +
	"\t\tt.Fatal(\"bad\")\n\t}\n}\n"

func TestMoveChangingABuildConstraintDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSides(t, "//go:build !race\n\n"+moveTestFile("q_test", "1"), stayBehindFile)
	_, _, differ, _ := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	for _, want := range []string{"harness p/p_test.TestA: build: before none; after !race",
		"harness p/p_test.helper: build: before none; after !race"} {
		if !slices.Contains(differ, want) {
			t.Fatalf("differ %q, want it to hold %q", differ, want)
		}
	}
}

// sinkProd is package p's production file: Run calls a Sink's methods through the interface, so a test type handed
// to Run has its methods used by no name.
const sinkProd = "package p\n\n// Sink accepts and writes.\ntype Sink interface {\n\tAccepts() int\n\tWrite(v int) error\n}\n\n" +
	"// Run writes to s when it accepts.\nfunc Run(s Sink) error {\n\tif s.Accepts() == 0 {\n\t\treturn nil\n\t}\n" +
	"\treturn s.Write(1)\n}\n"

// sinkTest is a test file of package PKG holding funcSink, a Sink whose two methods only Run calls, sinkN, and DECLS.
const sinkTest = `package PKG

import (
	"testing"

	"example.com/m/p"
)

type funcSink struct{ n int }

func (s *funcSink) Accepts() int { return s.n }

func (s *funcSink) Write(int) error { return nil }

var sinkN = 1
DECLS`

// sinkTestA is TestA, which hands Run a funcSink of sinkN.
const sinkTestA = `
func TestA(t *testing.T) {
	if p.Run(&funcSink{n: sinkN}) != nil {
		t.Fatal("bad")
	}
}
`

// sinkFile is sinkTest for package pkg with decls after it.
func sinkFile(pkg, decls string) string {
	return strings.NewReplacer("PKG", pkg, "DECLS", decls).Replace(sinkTest)
}

// sinkSides are p's TestA and its helpers before, and TestA moved into q with the helpers copied after; TestB,
// which stays in p, is behind at both sides.
func sinkSides(t *testing.T, behind string) (b, a side, fset *token.FileSet) {
	t.Helper()
	fset = token.NewFileSet()
	b = module(t, fset, "p/p.go", sinkProd, "p/a_test.go", sinkFile("p_test", sinkTestA+behind))
	a = module(t, fset, "p/p.go", sinkProd, "p/a_test.go", sinkFile("p_test", behind), "q/a_test.go",
		sinkFile("q_test", sinkTestA))
	b.changed = []string{"p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	return b, a, fset
}

// sinkMove moves TestA from p to q with decls besides it, copying copies (names of p_test, each copied to q_test).
func sinkMove(decls []string, copies ...string) *renameMap {
	mv := testMove{from: "p", to: "q", decls: append([]string{"p/p_test.TestA"}, decls...)}
	for _, c := range copies {
		mv.copies = append(mv.copies, pathMove{from: "p/p_test." + c, to: "q/q_test." + c})
	}
	return &renameMap{schema: 2, moves: []testMove{mv}}
}

// usesSink is TestB using funcSink, so the type keeps a user in p; noSink is TestB using sinkN but not funcSink.
const (
	usesSink = "\nfunc TestB(t *testing.T) { _ = p.Run(&funcSink{n: sinkN}) }\n"
	noSink   = "\nfunc TestB(t *testing.T) { _, _ = p.Run, sinkN }\n"
)

// sinkOutcome runs the whole proof of m over sinkSides.
func sinkOutcome(t *testing.T, behind string, m *renameMap) renameOutcome {
	t.Helper()
	b, a, fset := sinkSides(t, behind)
	o, err := compareKindSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// noUse is the refusal of a copy whose from has no use left in p.
func noUse(j int, name string) string {
	return fmt.Sprintf("moves[0]: copies[%d]: p/p_test.%s has no use left in p; move it (decls) instead of copying it",
		j, name)
}

func TestCopiedTypeCarriesTheMethodsAnInterfaceCalls(t *testing.T) {
	t.Parallel()
	o := sinkOutcome(t, usesSink, sinkMove(nil, "funcSink", "funcSink.Accepts", "funcSink.Write", "sinkN"))
	if len(o.differ)+len(o.refused) > 0 {
		t.Fatalf("differ %q, refused %q; want neither", o.differ, o.refused)
	}
}

func TestCopiedTypeWithNoUseLeftKeepsItsMethodsRefused(t *testing.T) {
	t.Parallel()
	o := sinkOutcome(t, noSink, sinkMove(nil, "funcSink", "funcSink.Accepts", "funcSink.Write", "sinkN"))
	want := []string{noUse(1, "funcSink.Accepts"), noUse(2, "funcSink.Write")}
	if !slices.Equal(o.refused, want) {
		t.Fatalf("refused %q, want %q", o.refused, want)
	}
}

func TestCopiedVarWithNoUseLeftBesideACopiedTypeIsRefused(t *testing.T) {
	t.Parallel()
	behind := "\nfunc TestB(t *testing.T) { _ = p.Run(&funcSink{}) }\n"
	o := sinkOutcome(t, behind, sinkMove(nil, "funcSink", "funcSink.Accepts", "funcSink.Write", "sinkN"))
	if want := []string{noUse(3, "sinkN")}; !slices.Equal(o.refused, want) {
		t.Fatalf("refused %q, want %q", o.refused, want)
	}
}

func TestCopiedTypeWithoutOneOfItsMethodsIsRefused(t *testing.T) {
	t.Parallel()
	o := sinkOutcome(t, usesSink, sinkMove(nil, "funcSink", "funcSink.Accepts", "sinkN"))
	want := []string{"moves[0]: copies[0]: from funcSink moves without its method Write"}
	if !slices.Equal(o.refused, want) {
		t.Fatalf("refused %q, want %q", o.refused, want)
	}
}

func TestMethodCopiedWhileItsTypeMovesIsRefused(t *testing.T) {
	t.Parallel()
	m := sinkMove([]string{"p/p_test.funcSink", "p/p_test.funcSink.Write"}, "funcSink.Accepts", "sinkN")
	o := sinkOutcome(t, usesSink, m)
	want := []string{"moves[0]: decls[1]: funcSink moves without its method Accepts"}
	if !slices.Equal(o.refused, want) {
		t.Fatalf("refused %q, want the resolution's %q", o.refused, want)
	}
	b, a, fset := sinkSides(t, usesSink)
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	if _, _, _, refused := proveTestMoves(bc, ac, b, a, m); !slices.Contains(refused, noUse(0, "funcSink.Accepts")) {
		t.Fatalf("proveTestMoves refused %q; want it to hold the copy check's %q", refused, noUse(0, "funcSink.Accepts"))
	}
}
