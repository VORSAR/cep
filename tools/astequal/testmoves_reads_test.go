package main

import (
	"go/token"
	"path"
	"slices"
	"testing"
)

// readMoveLines moves TestP from p to q, where TestP's body statement is before and after (it may use os and
// strings), with the tracked files tracked at both sides, and returns proveTestMoves' differ and refused lines.
func readMoveLines(t *testing.T, before, after string, tracked ...string) (differ, refused []string) {
	t.Helper()
	file := func(pkg, stmt string) string {
		return "package " + pkg + "\n\nimport (\n\t\"os\"\n\t\"strings\"\n\t\"testing\"\n)\n\n" +
			"func TestP(t *testing.T) {\n\t_, _ = os.Args, strings.ToUpper\n\t" + stmt + "\n}\n"
	}
	fset := token.NewFileSet()
	var both []string
	for _, f := range tracked {
		both = append(both, f, "x\n")
	}
	b := module(t, fset, slices.Concat([]string{"p/p.go", moveProd, "p/a_test.go", file("p_test", before)}, both)...)
	a := module(t, fset, slices.Concat([]string{"p/p.go", moveProd, "q/a_test.go", file(path.Base("q")+"_test", after)},
		both)...)
	b.changed = []string{"p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestP"}}}}
	_, _, differ, refused = proveTestMoves(bc, ac, b, a, m)
	return differ, refused
}

func TestMoveReadingABareFileNameReadsItFromItsPackageDirectory(t *testing.T) {
	t.Parallel()
	for _, call := range []string{`_, _ = os.ReadFile("golden.txt")`, `_, _ = os.Open("golden.txt")`,
		`_, _ = os.Stat("golden.txt")`, `_, _ = os.Lstat("golden.txt")`, `_, _ = os.ReadDir("golden")`} {
		differ, refused := readMoveLines(t, call, call, "p/golden.txt", "q/golden.txt", "p/golden/a", "q/golden/a")
		if len(refused) > 0 || len(differ) == 0 || differ[0] != "q/q_test.TestP differs from p/p_test.TestP moved" {
			t.Errorf("%s: differ %q, refused %q; want TestP differs", call, differ, refused)
		}
	}
}

func TestBareWordNotReadAsAFileStaysEqual(t *testing.T) {
	t.Parallel()
	const word = `_ = strings.ToUpper("golden.txt")`
	if differ, refused := readMoveLines(t, word, word, "p/golden.txt", "q/golden.txt"); len(differ)+len(refused) > 0 {
		t.Fatalf("differ %q, refused %q; want neither", differ, refused)
	}
}
