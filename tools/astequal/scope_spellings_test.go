package main

import (
	"go/token"
	"slices"
	"testing"
)

// deeperShape: E embeds p.T (whose field the entry renames to N) and D, through which Deep's field is promoted.
func deeperShape(deepField string) string {
	return "package q\n\nimport \"example.com/m/p\"\n\ntype Deep struct{ " + deepField + " int }\n\n" +
		"type D struct{ Deep }\n\ntype E struct {\n\tp.T\n\tD\n}\n\nfunc F(e E) int { return e." + deepField + " }\n"
}

// deepFieldPackage is package p's T, its field spelled as given.
func deepFieldPackage(field string) string {
	return "package p\n\ntype T struct{ " + field + " int }\n"
}

func TestRenamedFieldNoPromotedCollisionEqual(t *testing.T) {
	t.Parallel()
	q := deeperShape("M") + "\ntype U struct{ N int }\n"
	wantCompareAndScanEqual(t, goRenamesOfP("T.A", "N"), []string{"p/a.go", deepFieldPackage("A"), "q/q.go", q},
		[]string{"p/a.go", deepFieldPackage("N"), "q/q.go", q})
}

// TestRenamedCaptureInUnchangedPackageUnequal runs the compare without scopeRefusals (rule 5 off): package q, which
// the diff does not list, spells e.N, that the renamed p.T.N now captures from Deep.N.
func TestRenamedCaptureInUnchangedPackageUnequal(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	q := deeperShape("N")
	before := module(t, fset, "p/a.go", deepFieldPackage("A"), "q/q.go", q)
	after := module(t, fset, "p/a.go", deepFieldPackage("N"), "q/q.go", q)
	before.changed, after.changed = []string{"p/a.go"}, []string{"p/a.go"}
	m := goRenamesOfP("T.A", "N")
	if v, err := compareRenamed(before, after, m, fset); err != nil || renamedExit(v) != 2 {
		t.Fatalf("with rule 5: exit %d, err %v, refused %q; want exit 2", renamedExit(v), err, v.refused)
	}
	bc, err := checkSide(before, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(after, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	targets, refused := bc.resolveTargets(m)
	if len(refused) != 0 {
		t.Fatalf("resolve refused %q", refused)
	}
	v := compareRewritten(typedSides{before, after, bc, ac}, targets, newSpellings(targets, m))
	want := []string{"q: func example.com/m/q.F differs",
		"q/q.go:14:28: N resolves to example.com/m/p.T.N, before example.com/m/q.Deep.N"}
	if renamedExit(v) != 1 || !slices.Equal(v.differ, want) {
		t.Errorf("without rule 5: exit %d, differ %q; want exit 1 with %q", renamedExit(v), v.differ, want)
	}
}

func TestRenamedFieldOntoUnrelatedLocalSpellingEqual(t *testing.T) {
	t.Parallel()
	const src = "package p\n\ntype T struct{ f int }\n\nfunc H(t T) int { return t.f }\n\n" +
		"func G() int {\n\ttables := 1\n\treturn tables\n}\n"
	wantRenamesOfPEqual(t, []string{"T.f", "tables"}, src, swapped(src, "{ f int", "{ tables int", "t.f", "t.tables"))
}

func TestRenamedLocalOntoOtherFunctionsLocalEqual(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nfunc F() int {\n\ty := 1\n\treturn y\n}\n\nfunc G() int {\n\ttables := 2\n\treturn tables\n}\n"
	wantRenamesOfPEqual(t, []string{"F#y", "tables"}, src, swapped(src, "y := 1", "tables := 1", "return y", "return tables"))
}

func TestRenamedNotNamedByExampleEqual(t *testing.T) {
	t.Parallel()
	sources := []string{"p/a.go", "package p\n\nfunc F() {}\n",
		"p/a_test.go", "package p\n\nfunc ExampleFG() { F() }\n\nfunc Example_other() { F() }\n\nfunc Examples() {}\n"}
	wantCompareAndScanEqual(t, goRenamesOfP("F", "G"), sources, respelled(sources, "F", "G"))
}
