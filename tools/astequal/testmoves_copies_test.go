package main

import (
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
