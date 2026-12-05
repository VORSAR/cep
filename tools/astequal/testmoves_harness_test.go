package main

import (
	"slices"
	"strings"
	"testing"
)

// destinationMain is q's TestMain file, its body run.
func destinationMain(run string) string {
	return "package q_test\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { " + run + " }\n"
}

func TestMoveChangingAHarnessDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := movedSidesWithDestination(t, destinationMain("m.Run()"), destinationMain("_ = m.Run()"),
		moveTestFile("q_test", "1"))
	_, _, differ, _ := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if want := "harness q: testmain changed in a move commit"; !slices.Contains(differ, want) {
		t.Fatalf("differ %q, want it to hold %q", differ, want)
	}
	bc, ac, b, a = movedSidesWithDestination(t, destinationMain("m.Run()"), destinationMain("m.Run()"),
		moveTestFile("q_test", "1"))
	_, _, differ, _ = proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy))
	if slices.ContainsFunc(differ, func(s string) bool { return strings.HasSuffix(s, "changed in a move commit") }) {
		t.Fatalf("an unchanged harness: differ %q, want no harness-change line", differ)
	}
}
