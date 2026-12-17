package startupfx

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"weak"
)

// replacedModule writes into root a module whose package p sets W by a call of z.Set, z a library the module takes from
// its own directory z; set is the body of z.Set.
func replacedModule(t *testing.T, root, set string) {
	t.Helper()
	for name, text := range map[string]string{
		"go.mod":   "module example.com/m\n\ngo 1.27\n\nrequire z.example/z v0.0.0\n\nreplace z.example/z => ./z\n",
		"p/p.go":   "package p\n\nimport \"z.example/z\"\n\n// W is what z gives.\nvar W = z.Set()\n",
		"z/go.mod": "module z.example/z\n\ngo 1.27\n",
		"z/z.go":   "package z\n\nvar s int\n\n// Set gives a number.\nfunc Set() int { " + set + " }\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A directory may hold one tree after another, so a library a module takes from its own tree is read again for each:
// neither an effect nor the lack of one is carried from the tree before.
func TestLoaderReadsALibraryOfTheTreeAgainForTheNextTreeInItsPlace(t *testing.T) {
	t.Parallel()
	const pure, writes = "return 1", "s++; return s"
	const refused = "p/p.go:6: W has a start-up effect: calls z.example/z.Set: writes z.example/z.s"
	l, root := NewLoader(), t.TempDir()
	for i, set := range []string{writes, pure, writes} {
		replacedModule(t, root, set)
		tree, err := l.Load(root)
		if err != nil {
			t.Fatalf("tree %d: %v", i, err)
		}
		want := []string{refused}
		if set == pure {
			want = nil
		}
		if got := findingLines(tree.Findings()); !slices.Equal(got, want) {
			t.Errorf("tree %d, where z.Set is %q: findings %q, want %q", i, set, got, want)
		}
	}
}

// packagesOf loads root with l and gives weak pointers to the module's package p and to the standard library's package
// os, neither held by anything but l once it returns.
func packagesOf(t *testing.T, l *Loader, root string) (own, standard weak.Pointer[pkg]) {
	t.Helper()
	tree, err := l.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Findings()) == 0 {
		t.Fatal("no finding, want the planted one: the tree was not judged")
	}
	byPath := tree.programs["."].byPath
	return weak.Make(byPath["example.com/m/p"]), weak.Make(byPath["os"])
}

// A Loader that loads many trees keeps the standard library, the control here, and nothing of a tree once the tree is
// done with.
func TestLoaderKeepsNothingOfATreeDoneWith(t *testing.T) {
	t.Parallel()
	const collections = 100
	l := NewLoader()
	own, standard := packagesOf(t, l, fixtureRoot(t, "plantedsetenv"))
	if own == standard || standard.Value() == nil {
		t.Fatal("the tree's package or the standard library's was not loaded")
	}
	for range collections {
		if own.Value() == nil {
			break
		}
		runtime.GC()
		runtime.Gosched()
	}
	if own.Value() != nil {
		t.Errorf("the module's package is still held after %d collections", collections)
	}
	if standard.Value() == nil {
		t.Error("the standard library's package os is not kept")
	}
	runtime.KeepAlive(l)
}
