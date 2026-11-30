package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
)

// modulePath is the module path module's sides use.
const modulePath = "example.com/m"

// module builds one side of the module example.com/m from alternating path, source pairs, naming its units as
// go list -test does. Per directory d with package name n: the plain unit example.com/m/d (its non-test files);
// with in-package _test.go files, the variant "example.com/m/d [example.com/m/d.test]" (plain and in-package test
// files); with package n_test files, the unit "example.com/m/d_test [example.com/m/d.test]", whose importMap steers
// example.com/m/d to the in-package test variant (to the plain unit when there is none). Files are sorted by name;
// external is the source importer over fset, the file set the caller hands to checkSide; changed is every path.
func module(t *testing.T, fset *token.FileSet, pairs ...string) side {
	t.Helper()
	if len(pairs)%2 != 0 {
		t.Fatalf("module: %d arguments, want path, source pairs", len(pairs))
	}
	s := side{files: map[string][]byte{}, external: importer.ForCompiler(fset, "source", nil), module: modulePath}
	type dirFiles struct{ plain, inTest, extTest []string }
	dirs := map[string]*dirFiles{}
	for i := 0; i < len(pairs); i += 2 {
		name, src := pairs[i], pairs[i+1]
		s.files[name] = []byte(src)
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.PackageClauseOnly)
		if err != nil {
			t.Fatalf("module: %v", err)
		}
		d := dirs[path.Dir(name)]
		if d == nil {
			d = &dirFiles{}
			dirs[path.Dir(name)] = d
		}
		switch {
		case !strings.HasSuffix(name, "_test.go"):
			d.plain = append(d.plain, name)
		case strings.HasSuffix(f.Name.Name, "_test"):
			d.extTest = append(d.extTest, name)
		default:
			d.inTest = append(d.inTest, name)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		d, p := dirs[dir], modulePath+"/"+dir
		testVariant := p + " [" + p + ".test]"
		if len(d.plain) > 0 {
			s.units = append(s.units, unit{path: p, variant: p, files: slices.Sorted(slices.Values(d.plain))})
		}
		under := p
		if len(d.inTest) > 0 {
			under = testVariant
			files := slices.Sorted(slices.Values(append(slices.Clone(d.plain), d.inTest...)))
			s.units = append(s.units, unit{path: p, variant: testVariant, files: files})
		}
		if len(d.extTest) > 0 {
			s.units = append(s.units, unit{
				path: p + "_test", variant: p + "_test [" + p + ".test]",
				files: slices.Sorted(slices.Values(d.extTest)), importMap: map[string]string{p: under},
			})
		}
	}
	s.changed = slices.Sorted(maps.Keys(s.files))
	return s
}

// idents returns every identifier spelled name in the unit's files with the object it defines or uses.
func idents(t *testing.T, c *checkedSide, cu checkedUnit, name string) []types.Object {
	t.Helper()
	var objs []types.Object
	for _, f := range cu.unit.files {
		ast.Inspect(c.files[f], func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || id.Name != name {
				return true
			}
			obj := cu.info.Defs[id]
			if obj == nil {
				obj = cu.info.Uses[id]
			}
			if obj == nil {
				t.Fatalf("%s: %s at %s has no object", cu.unit.variant, name, c.fset.Position(id.Pos()))
			}
			objs = append(objs, obj)
			return true
		})
	}
	return objs
}

func TestCheckSideMergesOneDeclarationAcrossUnits(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	s := module(t, fset,
		"p/a.go", "package p\n\ntype T struct{ Pending int }\n\nfunc F(t T) int { return t.Pending }\n",
		"p/a_test.go", "package p\n\nvar _ = T{}.Pending\n",
		"p/b_test.go", "package p_test\n\nimport \"example.com/m/p\"\n\nvar _ = p.T{}.Pending\n",
		"q/q.go", "package q\n\nimport \"example.com/m/p\"\n\nfunc G(t p.T) int { return t.Pending }\n",
	)
	wantVariants := []string{
		"example.com/m/p", "example.com/m/p [example.com/m/p.test]",
		"example.com/m/p_test [example.com/m/p.test]", "example.com/m/q",
	}
	var variants []string
	for _, u := range s.units {
		variants = append(variants, u.variant)
	}
	if !slices.Equal(variants, wantVariants) {
		t.Fatalf("module's units: got %q, want %q", variants, wantVariants)
	}
	slices.Reverse(s.units) // importers first: checkSide must order the units itself
	c, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	const want = "example.com/m/p@p/a.go:3:16"
	wantCount := map[string]int{ // the declaration and every use each unit's files spell
		"example.com/m/p": 2, "example.com/m/p [example.com/m/p.test]": 3,
		"example.com/m/p_test [example.com/m/p.test]": 1, "example.com/m/q": 1,
	}
	got := map[string]int{}
	for _, cu := range c.units {
		for _, obj := range idents(t, c, cu, "Pending") {
			got[cu.unit.variant]++
			if id := c.objectID(obj); id != want {
				t.Errorf("%s: Pending's id %q, want %q", cu.unit.variant, id, want)
			}
		}
	}
	if !maps.Equal(got, wantCount) {
		t.Errorf("Pending identifiers per unit: got %v, want %v", got, wantCount)
	}
}

func TestCheckSideTypeErrorReturned(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	s := module(t, fset, "p/a.go", "package p\n\nvar x int = \"s\"\n")
	_, err := checkSide(s, fset)
	const want = "type-check example.com/m/p: p/a.go:3:13: "
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("checkSide: got %v, want an error starting %q", err, want)
	}
}

func TestCheckSideMissingFileReturned(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	s := module(t, fset, "p/a.go", "package p\n", "p/b.go", "package p\n")
	delete(s.files, "p/b.go")
	_, err := checkSide(s, fset)
	const want = "type-check example.com/m/p: p/b.go is not in the side"
	if err == nil || err.Error() != want {
		t.Fatalf("checkSide: got %v, want %q", err, want)
	}
}

func TestCheckSideImportCycleReturned(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	s := side{
		files: map[string][]byte{
			"a/a.go": []byte("package a\n\nimport _ \"example.com/m/b\"\n"),
			"b/b.go": []byte("package b\n\nimport _ \"example.com/m/a\"\n"),
		},
		units: []unit{
			{path: "example.com/m/a", variant: "example.com/m/a", files: []string{"a/a.go"}},
			{path: "example.com/m/b", variant: "example.com/m/b", files: []string{"b/b.go"}},
		},
		external: importer.ForCompiler(fset, "source", nil),
		module:   modulePath,
	}
	_, err := checkSide(s, fset)
	const want = "import cycle: example.com/m/a -> example.com/m/b -> example.com/m/a"
	if err == nil || err.Error() != want {
		t.Fatalf("checkSide: got %v, want %q", err, want)
	}
}

func TestCheckSideExternalTestPackageSeesTestVariant(t *testing.T) {
	t.Parallel()
	pairs := []string{
		"p/a.go", "package p\n\nvar X = 1\n",
		"p/a_test.go", "package p\n\nvar Y = X\n",
		"p/b_test.go", "package p_test\n\nimport \"example.com/m/p\"\n\nvar _ = p.Y\n",
	}
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, pairs...), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	const want = "example.com/m/p@p/a_test.go:3:5"
	var seen int
	for _, cu := range c.units {
		if cu.unit.variant != "example.com/m/p_test [example.com/m/p.test]" {
			continue
		}
		for _, obj := range idents(t, c, cu, "Y") {
			seen++
			if id := c.objectID(obj); id != want {
				t.Errorf("p.Y's id %q, want %q", id, want)
			}
		}
	}
	if seen != 1 {
		t.Fatalf("p_test spells Y %d times, want 1", seen)
	}

	fset = token.NewFileSet()
	s := module(t, fset, pairs...)
	s.units[2].importMap = nil // the plain package has no Y
	_, err = checkSide(s, fset)
	const prefix = "type-check example.com/m/p_test [example.com/m/p.test]: p/b_test.go:5:"
	if err == nil || !strings.HasPrefix(err.Error(), prefix) || !strings.Contains(err.Error(), "p.Y") {
		t.Fatalf("checkSide without the importMap: got %v, want an error starting %q naming p.Y", err, prefix)
	}
}

func TestObjectIDOfStandardLibraryObject(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	s := module(t, fset, "p/a.go", `package p

import (
	"fmt"
	"image"
	"strings"
)

func F(err error) { fmt.Println(err.Error(), image.Point{}.X, new(strings.Builder).Len()) }
`)
	c, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	want := map[string]string{
		"Println": "fmt.Println",
		"error":   "universe.error",
		"Error":   "universe.error.Error",
		"X":       "image.image.Point.X",
		"Len":     "strings.*strings.Builder.Len",
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		objs := idents(t, c, c.units[0], name)
		if len(objs) != 1 {
			t.Fatalf("%s: %d identifiers, want 1", name, len(objs))
		}
		if id := c.objectID(objs[0]); id != want[name] {
			t.Errorf("%s's id %q, want %q", name, id, want[name])
		}
	}
}
