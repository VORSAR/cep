package main

import (
	"slices"
	"testing"
)

func TestMoveFromAnEmbeddingFileIsRefused(t *testing.T) {
	t.Parallel()
	embedding := "package p_test\n\nimport (\n\t_ \"embed\"\n\t\"testing\"\n)\n\n//go:embed a.txt\nvar text string\n\n" +
		"func TestE(t *testing.T) { _ = text }\n"
	bc, ac, b, a := movedSides(t, moveTestFile("q_test", "1"), stayBehindFile, "p/e_test.go", embedding)
	m := testAMove(nil, helperCopy)
	m.moves[0].decls = append(m.moves[0].decls, "p/p_test.TestE", "p/p_test.text")
	_, _, _, refused := proveTestMoves(bc, ac, b, a, m)
	want := "moves[0]: decls[1]: p/e_test.go embeds files; a move cannot carry them"
	if !slices.Contains(refused, want) {
		t.Fatalf("refused %q, want it to hold %q", refused, want)
	}
}
