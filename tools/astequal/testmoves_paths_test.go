package main

import (
	"go/token"
	"path"
	"slices"
	"testing"
)

func TestMoveFromAnEmbeddingFileIsRefused(t *testing.T) {
	t.Parallel()
	embedding := "package p_test\n\nimport (\n\t_ \"embed\"\n\t\"testing\"\n)\n\n//go:embed a.txt\nvar text string\n\n" +
		"func TestE(t *testing.T) { _ = text }\n"
	after := moveTestFile("q_test", "1") + "\nvar text string\n\nfunc TestE(t *testing.T) { _ = text }\n"
	bc, ac, b, a := movedSides(t, after, stayBehindFile, "p/e_test.go", embedding)
	m := testAMove(nil, helperCopy)
	m.moves[0].decls = append(m.moves[0].decls, "p/p_test.TestE", "p/p_test.text")
	_, _, _, refused := proveTestMoves(bc, ac, b, a, m)
	want := "moves[0]: decls[1]: p/e_test.go embeds files; a move cannot carry them"
	if !slices.Contains(refused, want) {
		t.Fatalf("refused %q, want it to hold %q", refused, want)
	}
}

// pathMoveLines moves TestP, which uses the string literal before, from p to to (where it uses after), with the
// tracked files tracked at both sides, and returns proveTestMoves' differ and refused lines.
func pathMoveLines(t *testing.T, to, before, after string, tracked ...string) (differ, refused []string) {
	t.Helper()
	file := func(pkg, lit string) string {
		return "package " + pkg + "\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestP(t *testing.T) {\n\t_, _ = os.Stat(" +
			lit + ")\n}\n"
	}
	fset := token.NewFileSet()
	var both []string
	for _, f := range tracked {
		both = append(both, f, "x\n")
	}
	b := module(t, fset, slices.Concat([]string{"p/p.go", moveProd, "p/a_test.go", file("p_test", before)}, both)...)
	a := module(t, fset, slices.Concat([]string{"p/p.go", moveProd, to + "/a_test.go", file(path.Base(to)+"_test",
		after)}, both)...)
	b.changed = []string{"p/a_test.go", to + "/a_test.go"}
	a.changed = b.changed
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: to, decls: []string{"p/p_test.TestP"}}}}
	_, _, differ, refused = proveTestMoves(bc, ac, b, a, m)
	return differ, refused
}

func TestMoveWithAnUnrebasedPathLiteralDiffers(t *testing.T) {
	t.Parallel()
	differ, refused := pathMoveLines(t, "q/r", `"../docs/x.md"`, `"../docs/x.md"`, "docs/x.md")
	if len(refused) > 0 || len(differ) == 0 || differ[0] != "q/r/r_test.TestP differs from p/p_test.TestP moved" {
		t.Fatalf("differ %q, refused %q; want TestP differs", differ, refused)
	}
}

func TestMoveWithARebasedPathLiteralIsEqual(t *testing.T) {
	t.Parallel()
	if differ, refused := pathMoveLines(t, "q/r", `"../docs/x.md"`, `"../../docs/x.md"`, "docs/x.md"); len(differ)+
		len(refused) > 0 {
		t.Fatalf("differ %q, refused %q; want neither", differ, refused)
	}
}

func TestMoveReadingTestdataIsRefused(t *testing.T) {
	t.Parallel()
	_, refused := pathMoveLines(t, "q", `"testdata/in.txt"`, `"testdata/in.txt"`, "p/testdata/in.txt")
	want := []string{"moves[0]: decls[0]: p/p_test.TestP reads p/testdata/in.txt (p/a_test.go:9); a moved test does " +
		"not take testdata with it"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestMoveCallingADirectoryDependentFunctionIsRefused(t *testing.T) {
	t.Parallel()
	_, refused := pathMoveLines(t, "q", `func() string { d, _ := os.Getwd(); return d }()`,
		`func() string { d, _ := os.Getwd(); return d }()`)
	want := []string{"moves[0]: decls[0]: p/p_test.TestP calls os.Getwd (p/a_test.go:9), whose result depends on the " +
		"package's directory"}
	if !slices.Equal(refused, want) {
		t.Fatalf("refused %q, want %q", refused, want)
	}
}

func TestBareWordEqualToADirectoryIsNotAPath(t *testing.T) {
	t.Parallel()
	const word = `_ = strings.ToUpper("io")`
	if differ, refused := readMoveLines(t, word, word, "io/x.txt"); len(differ)+len(refused) > 0 {
		t.Fatalf("a bare word: differ %q, refused %q; want neither", differ, refused)
	}
	differ, _ := pathMoveLines(t, "q", `"io/x.txt"`, `"io/x.txt"`, "p/io/x.txt")
	if len(differ) == 0 || differ[0] != "q/q_test.TestP differs from p/p_test.TestP moved" {
		t.Fatalf("a tracked path left unchanged: differ %q; want TestP differs", differ)
	}
}
