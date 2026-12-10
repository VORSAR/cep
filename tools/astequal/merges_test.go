package main

import (
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"
)

// kindOutcome type-checks the before and after file lists, takes every path whose text differs or that one side
// lacks as changed, and proves m over them with compareKindSides.
func kindOutcome(t *testing.T, m *renameMap, before, after []string) renameOutcome {
	t.Helper()
	fset := token.NewFileSet()
	b, a := module(t, fset, before...), module(t, fset, after...)
	b.changed, a.changed = nil, nil
	var changed []string
	for _, p := range slices.Sorted(maps.Keys(maps.Collect(func(yield func(string, bool) bool) {
		for name := range b.files {
			yield(name, true)
		}
		for name := range a.files {
			yield(name, true)
		}
	}))) {
		if string(b.files[p]) != string(a.files[p]) {
			changed = append(changed, p)
		}
	}
	for _, p := range changed {
		if _, held := b.files[p]; held {
			b.changed = append(b.changed, p)
		}
		if _, held := a.files[p]; held {
			a.changed = append(a.changed, p)
		}
	}
	o, err := compareKindSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// exitOf is the exit code an outcome prints with: 2 refused, 1 differing, 0 equal.
func exitOf(o renameOutcome) int {
	switch {
	case len(o.refused) > 0:
		return 2
	case len(o.differ) > 0:
		return 1
	}
	return 0
}

// wantOutcome fails unless o exits with code and, when want is not empty, its refusals (exit 2), differing lines
// (exit 1) or printed lines (exit 0) hold want's lines.
func wantOutcome(t *testing.T, o renameOutcome, code int, want ...string) {
	t.Helper()
	lines := map[int][]string{0: o.printed, 1: o.differ, 2: o.refused}[code]
	if exitOf(o) != code {
		t.Fatalf("exit %d (refused %q, differ %q, printed %q); want %d", exitOf(o), o.refused, o.differ, o.printed, code)
	}
	for _, w := range want {
		if !slices.Contains(lines, w) {
			t.Errorf("lines %q lack %q", lines, w)
		}
	}
}

// mergeMap merges p/p.strValue into p/p.strV.
var mergeMap = &renameMap{schema: 2, merges: []testMerge{{keep: "p/p.strV", drop: []string{"p/p.strValue"}}}}

// mergeBefore is directory p with two equal helpers, strV and strValue, each called by one test.
func mergeBefore(strValueBody string) []string {
	return []string{"p/p.go", "package p\n\nfunc Prod() string { return \"x\" }\n",
		"p/a_test.go", `package p

import "testing"

func strV(t *testing.T, s string) string {
	t.Helper()
	return s + Prod()
}

func TestA(t *testing.T) {
	if strV(t, "a") != "ax" {
		t.Fatal("a")
	}
}
`,
		"p/b_test.go", `package p

import "testing"

func strValue(t *testing.T, s string) string {
	t.Helper()
	return ` + strValueBody + `
}

func TestB(t *testing.T) {
	if strValue(t, "b") != "bx" {
		t.Fatal("b")
	}
}
`}
}

// mergeAfter is mergeBefore with strValue gone and TestB calling strV; b_test.go holds bDecls before TestB.
func mergeAfter(bDecls, call string) []string {
	return []string{"p/p.go", "package p\n\nfunc Prod() string { return \"x\" }\n",
		"p/a_test.go", `package p

import "testing"

func strV(t *testing.T, s string) string {
	t.Helper()
	return s + Prod()
}

func TestA(t *testing.T) {
	if strV(t, "a") != "ax" {
		t.Fatal("a")
	}
}
`,
		"p/b_test.go", `package p

import "testing"
` + bDecls + `
func TestB(t *testing.T) {
	if ` + call + `(t, "b") != "bx" {
		t.Fatal("b")
	}
}
`}
}

func TestMergeOfEqualCopiesIsEqual(t *testing.T) {
	t.Parallel()
	wantOutcome(t, kindOutcome(t, mergeMap, mergeBefore("s + Prod()"), mergeAfter("", "strV")), 0)
}

func TestMergeWhoseKeptCopyDiffersDiffers(t *testing.T) {
	t.Parallel()
	wantOutcome(t, kindOutcome(t, mergeMap, mergeBefore("Prod() + s"), mergeAfter("", "strV")), 1,
		"merges[0]: p/p.strValue differs from p/p.strV")
}

func TestMergeLeavingADroppedCopyDiffers(t *testing.T) {
	t.Parallel()
	left := "\nfunc strValue(t *testing.T, s string) string {\n\tt.Helper()\n\treturn s + Prod()\n}\n"
	wantOutcome(t, kindOutcome(t, mergeMap, mergeBefore("s + Prod()"), mergeAfter(left, "strV")), 1,
		"merges[0]: p/p.strValue is still declared after the merge")
}

func TestMergeChangingTheKeptCopyDiffers(t *testing.T) {
	t.Parallel()
	after := mergeAfter("", "strV")
	after[3] = strings.Replace(after[3], "return s + Prod()", "return s + Prod() + \"\"", 1)
	wantOutcome(t, kindOutcome(t, mergeMap, mergeBefore("s + Prod()"), after), 1,
		"merges[0]: p/p.strV changed in a merge commit")
}

func TestMergeOntoANameACallerShadowsIsRefused(t *testing.T) {
	t.Parallel()
	before := mergeBefore("s + Prod()")
	before[5] = strings.Replace(before[5], "func TestB(t *testing.T) {\n",
		"func TestB(t *testing.T) {\n\tstrV := 1\n\t_ = strV\n", 1)
	wantOutcome(t, kindOutcome(t, mergeMap, before, mergeAfter("", "strV")), 2,
		`merges[0]: "strV" is declared at p/b_test.go:11 in a scope enclosing a use of p/p.strValue`)
}

func TestMergeOfATypeIsRefused(t *testing.T) {
	t.Parallel()
	files := []string{"p/a_test.go", "package p\n\ntype a struct{}\n\ntype b struct{}\n"}
	m := &renameMap{schema: 2, merges: []testMerge{{keep: "p/p.a", drop: []string{"p/p.b"}}}}
	after := []string{"p/a_test.go", "package p\n\ntype a struct{}\n"}
	wantOutcome(t, kindOutcome(t, m, files, after), 2, "merges[0]: p/p.b is a type; merge it in a rename commit")
}

func TestMergeDeletingAFileOfDropsOnlyIsNotRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	before := slices.Concat(mergeBefore("s + Prod()"), []string{"p/c_test.go",
		"package p\n\nfunc strValue2(s string) string { return s }\n"})
	before = append(before, "p/d_test.go", "package p\n\nfunc strV2(s string) string { return s }\n\n"+
		"var _ = strValue2(strV2(\"\"))\n")
	after := slices.Concat(mergeAfter("", "strV"), []string{"p/d_test.go",
		"package p\n\nfunc strV2(s string) string { return s }\n\nvar _ = strV2(strV2(\"\"))\n"})
	m := &renameMap{schema: 2, merges: []testMerge{
		{keep: "p/p.strV", drop: []string{"p/p.strValue"}},
		{keep: "p/p.strV2", drop: []string{"p/p.strValue2"}},
	}}
	wantOutcome(t, kindOutcome(t, m, before, after), 0)
}
