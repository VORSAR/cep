package main

// Declarations whose API meaning the printed text could lose: each must still change the surface when its meaning
// changes.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pkgDir writes one Go file into a fresh package directory and gives the directory.
func pkgDir(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestBreakitIotaRepetitionKeepsTypeAndValue: every exported var and const prints with its type or value as written,
// so a const block with iota and implicit repetition prints each name with its type and its iota value, and swapping
// two repeated names, whose values change (cepio.String would no longer equal event.TString), changes the surface. A
// repeated name printed as a bare `const B` would leave the text, and the gate, unchanged by the swap.
func TestBreakitIotaRepetitionKeepsTypeAndValue(t *testing.T) {
	t.Parallel()
	before := surfaceOf(t, pkgDir(t, "package p\n\ntype T uint8\n\nconst (\n\tA T = iota\n\tB\n\tC\n)\n"))
	after := surfaceOf(t, pkgDir(t, "package p\n\ntype T uint8\n\nconst (\n\tA T = iota\n\tC\n\tB\n)\n"))
	if before == after {
		t.Errorf("swapping B and C (B 1→2, C 2→1) left the surface unchanged:\n%s\nwant B's and C's lines to carry their type and value", before)
	}
	if want := "\np B const const B T = iota // iota 1\n"; !strings.Contains(before, want) {
		t.Errorf("surface:\n%s\nwant B's line %q: its type T and its value, iota 1", before, want)
	}
}

// TestBreakitAliasOfAnUnexportedTypeShowsItsFields: an exported alias of an unexported struct exposes that struct's
// exported fields, so changing one field's type changes the API and must change the surface. Printing only
// `type Public = hidden` and skipping the unexported struct would hide the change.
func TestBreakitAliasOfAnUnexportedTypeShowsItsFields(t *testing.T) {
	t.Parallel()
	before := surfaceOf(t, pkgDir(t, "package p\n\ntype Public = hidden\n\ntype hidden struct{ X int }\n"))
	after := surfaceOf(t, pkgDir(t, "package p\n\ntype Public = hidden\n\ntype hidden struct{ X string }\n"))
	if before == after {
		t.Errorf("changing the exported field X of the type behind the exported alias Public left the surface unchanged:\n%s", before)
	}
}

// TestBreakitGenericTypeAndTagsArePrinted: an exported generic type with a method prints its type
// parameters on both; a struct tag change changes the surface.
func TestBreakitGenericTypeAndTagsArePrinted(t *testing.T) {
	t.Parallel()
	got := surfaceOf(t, pkgDir(t, "package p\n\ntype G[T any] struct{ V T }\n\nfunc (g *G[T]) Get() T { return g.V }\n"))
	for _, want := range []string{"p G type type G[T any] struct {\n\tV T\n}\n", "p G.Get func func (g *G[T]) Get() T\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("surface:\n%s\nwant it to contain %q", got, want)
		}
	}
	a := surfaceOf(t, pkgDir(t, "package p\n\ntype S struct {\n\tX int `json:\"x\"`\n}\n"))
	b := surfaceOf(t, pkgDir(t, "package p\n\ntype S struct {\n\tX int `json:\"y\"`\n}\n"))
	if a == b {
		t.Errorf("a struct tag change left the surface unchanged:\n%s", a)
	}
}
