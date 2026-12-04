package main

import (
	"go/ast"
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
// external is exportImporter over fset, the file set the caller hands to checkSide, so an imported object's position
// is in that file set and in no file of the side; changed and tracked are every path. A path not ending .go is a file
// of the side and no unit's.
func module(t *testing.T, fset *token.FileSet, pairs ...string) side {
	t.Helper()
	if len(pairs)%2 != 0 {
		t.Fatalf("module: %d arguments, want path, source pairs", len(pairs))
	}
	s := side{
		files: map[string][]byte{}, tracked: map[string]bool{}, external: exportImporter(fset),
		module: modulePath,
	}
	type dirFiles struct{ plain, inTest, extTest []string }
	dirs := map[string]*dirFiles{}
	for i := 0; i < len(pairs); i += 2 {
		name, src := pairs[i], pairs[i+1]
		s.files[name], s.tracked[name] = []byte(src), true
		if !strings.HasSuffix(name, ".go") {
			continue
		}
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
func idents(t *testing.T, c *typeCheckedSide, cu typeCheckedUnit, name string) []types.Object {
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
		external: exportImporter(fset),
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

// renamedVerdict runs compareRenamed over two module sides on one file set; renames are object, to pairs of package
// example.com/m/p.
func renamedVerdict(t *testing.T, renames, before, after []string) (verdict, error) {
	t.Helper()
	m := &renameMap{}
	for i := 0; i < len(renames); i += 2 {
		object := renames[i]
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: object, path: parseObjectPath(object), to: renames[i+1]})
	}
	fset := token.NewFileSet()
	return compareRenamed(module(t, fset, before...), module(t, fset, after...), m, fset)
}

// renamedExit is the exit class of a verdict: 2 when refused, else 1 when it differs, else 0.
func renamedExit(v verdict) int {
	switch {
	case len(v.refused) > 0:
		return 2
	case len(v.differ) > 0:
		return 1
	}
	return 0
}

// wantRenamed runs compareRenamed and checks the exit class and the refused or differ lines (written by hand).
func wantRenamed(t *testing.T, renames, before, after []string, exit int, lines ...string) verdict {
	t.Helper()
	v, err := renamedVerdict(t, renames, before, after)
	if err != nil {
		t.Fatalf("compareRenamed: %v", err)
	}
	got := v.differ
	if exit == 2 {
		got = v.refused
	}
	if renamedExit(v) != exit || !slices.Equal(got, lines) {
		t.Fatalf("compareRenamed: exit %d, refused %q, differ %q; want exit %d with %q",
			renamedExit(v), v.refused, v.differ, exit, lines)
	}
	return v
}

// swapped returns the source with every old spelling replaced by its new one, in one pass.
func swapped(src string, oldNew ...string) string {
	return strings.NewReplacer(oldNew...).Replace(src)
}

const renamedKeyP = pkgP + "."

func TestRenamedConsistentWithBothTestPackagesEqual(t *testing.T) {
	t.Parallel()
	before := []string{
		"p/a.go", "package p\n\nvar Old = 1\n\nfunc F() int { return Old }\n",
		"p/a_test.go", "package p\n\nvar _ = Old\n",
		"p/b_test.go", "package p_test\n\nimport \"example.com/m/p\"\n\nvar _ = p.Old\n",
	}
	after := slices.Clone(before)
	for i := 1; i < len(after); i += 2 {
		after[i] = swapped(after[i], "Old", "New")
	}
	v := wantRenamed(t, []string{"Old", "New"}, before, after, 0)
	if v.files != 3 || v.renamed != 1 {
		t.Errorf("files %d, renamed %d; want 3, 1", v.files, v.renamed)
	}
}

// swapSide is a swap of two names: a declared 1, b declared 2, f returning the uses.
func swapSide(first, second, uses string) []string {
	return []string{"p/p.go",
		"package p\n\nvar " + first + " = 1\n\nvar " + second + " = 2\n\nfunc f() int { return " + uses + " }\n"}
}

func TestRenamedSwapEqual(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"a", "b", "b", "a"}, swapSide("a", "b", "a - b"), swapSide("b", "a", "b - a"), 0)
}

func TestRenamedSwapMissedReferenceUnequal(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"a", "b", "b", "a"}, swapSide("a", "b", "a - b"), swapSide("b", "a", "a - a"), 1,
		"p: func "+renamedKeyP+"f differs",
		"p/p.go:7:23: a resolves to "+renamedKeyP+"a, before "+renamedKeyP+"b")
}

func TestRenamedOldObjectStillPresentUnequal(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"Old", "New"}, []string{"p/a.go", "package p\n\nvar Old = 1\n"},
		[]string{"p/a.go", "package p\n\nvar Old = 1\n\nvar New = 1\n"}, 1, "p: var "+renamedKeyP+"Old differs")
}

func TestRenamedBesideBehaviourChangeUnequal(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"Old", "New"}, []string{"p/a.go", "package p\n\nfunc Old(a, b int) bool { return a < b }\n"},
		[]string{"p/a.go", "package p\n\nfunc New(a, b int) bool { return a <= b }\n"}, 1,
		"p: func "+renamedKeyP+"New differs")
}

func TestRenamedIotaSwapUnequal(t *testing.T) {
	t.Parallel()
	// A renamed to Z, and B and C swapped beside it: each keeps its key but takes the other's iota.
	wantRenamed(t, []string{"A", "Z"}, []string{"p/a.go", "package p\n\nconst (\n\tA = iota\n\tB\n\tC\n)\n"},
		[]string{"p/a.go", "package p\n\nconst (\n\tZ = iota\n\tC\n\tB\n)\n"}, 1,
		"p: const "+renamedKeyP+"B differs", "p: const "+renamedKeyP+"C differs")
	wantRenamed(t, []string{"A", "Z"}, []string{"p/a.go", "package p\n\nconst (\n\tA = iota\n\tB\n\tC\n)\n"},
		[]string{"p/a.go", "package p\n\nconst (\n\tZ = iota\n\tB\n\tC\n)\n"}, 0)
}

func TestRenamedMethodNotFunctionEqual(t *testing.T) {
	t.Parallel()
	const src = "package p\n\ntype T struct{}\n\nfunc (T) run() {}\n\nfunc run() {}\n\nfunc F(t T) { t.run(); run() }\n"
	after := swapped(src, "(T) run", "(T) step", "t.run", "t.step")
	wantRenamed(t, []string{"T.run", "step"}, []string{"p/a.go", src}, []string{"p/a.go", after}, 0)
}

// wantRenamedSelfEqual renames old to to in one file, every old spelling replaced: exit 0.
func wantRenamedSelfEqual(t *testing.T, object, old, to, src string) {
	t.Helper()
	wantRenamed(t, []string{object, to}, []string{"p/a.go", src}, []string{"p/a.go", swapped(src, old, to)}, 0)
}

func TestRenamedMethodValueAndExpressionEqual(t *testing.T) {
	t.Parallel()
	wantRenamedSelfEqual(t, "T.M", "M", "K",
		"package p\n\ntype T struct{}\n\nfunc (T) M() {}\n\nvar x T\n\nvar f, g, h = x.M, T.M, (*T).M\n")
}

func TestRenamedKeyedLiteralFieldEqual(t *testing.T) {
	t.Parallel()
	wantRenamedSelfEqual(t, "T.f", "f", "g", "package p\n\ntype T struct{ f int }\n\nvar v = T{f: 1}\n")
}

func TestRenamedUnkeyedLiteralEqual(t *testing.T) {
	t.Parallel()
	wantRenamedSelfEqual(t, "T.f", "f", "g", "package p\n\ntype T struct{ f int }\n\nvar v = T{1}\n\nvar w = v.f\n")
}

// siblingScopes holds a local in each of two sibling block scopes, the second block's local spelled second.
func siblingScopes(second string) []string {
	return []string{"p/a.go", "package p\n\nfunc use(int) {}\n\nfunc F() {\n\t{\n\t\tx := 1\n\t\tuse(x)\n\t}\n\t{\n\t\t" +
		second + " := 2\n\t\tuse(" + second + ")\n\t}\n}\n"}
}

func TestRenamedSiblingScopeOrdinalEqual(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"F#x@2", "y"}, siblingScopes("x"), siblingScopes("y"), 0)
}

func TestRenamedAmbiguousLocalRefused(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"F#x", "y"}, siblingScopes("x"), siblingScopes("y"), 2,
		"go[0]: F#x names 2 objects; add @1 … @2")
}

func TestRenamedChainEqual(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nvar nullErr = 1\n\nvar nullFault = 2\n\nvar s = nullErr + nullFault\n"
	after := swapped(src, "nullErr", "nullFault", "nullFault", "nullFaultX")
	wantRenamed(t, []string{"nullErr", "nullFault", "nullFault", "nullFaultX"},
		[]string{"p/a.go", src}, []string{"p/a.go", after}, 0)
}

func TestRenamedNoSuchObjectRefused(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"Missing", "X"}, []string{"p/a.go", "package p\n\nvar Old = 1\n"},
		[]string{"p/a.go", "package p\n\nvar X = 1\n"}, 2, "go[0]: example.com/m/p has no object Missing")
}

func TestRenamedObjectFoundEqual(t *testing.T) {
	t.Parallel()
	wantRenamedSelfEqual(t, "Old", "Old", "X", "package p\n\nvar Old = 1\n")
}

func TestRenamedTypeErrorRefused(t *testing.T) {
	t.Parallel()
	_, err := renamedVerdict(t, []string{"Old", "New"}, []string{"p/a.go", "package p\n\nvar Old = 1\n"},
		[]string{"p/a.go", "package p\n\nvar New int = \"s\"\n"})
	const want = "type-check example.com/m/p: p/a.go:3:15: "
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("compareRenamed: got %v, want an error starting %q", err, want)
	}
}

// localTypes is a function declaring a type T with a field f; with two, a block declares the first.
func localTypes(field string, two bool) []string {
	body := "\ttype T struct{ " + field + " int }\n\treturn T{" + field + ": 1}." + field + "\n"
	if two {
		body = "\t{\n\t\ttype T struct{ f int }\n\t\t_ = T{}.f\n\t}\n" + body
	}
	return []string{"p/a.go", "package p\n\nfunc F() int {\n" + body + "}\n"}
}

func TestRenamedLocalTypeMemberEqual(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"F#T.f", "g"}, localTypes("f", false), localTypes("g", false), 0)
}

func TestRenamedLocalTypeMemberAmbiguousRefused(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"F#T.f", "g"}, localTypes("f", true), localTypes("g", true), 2,
		"go[0]: F#T.f names 2 objects; add @1 … @2")
}

func TestRenamedCaptureRefused(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nfunc F() {\n\tx := 1\n\t{\n\t\ty := 2\n\t\t_ = x + y\n\t}\n}\n"
	wantRenamed(t, []string{"F#x", "y"}, []string{"p/a.go", src}, []string{"p/a.go", src + "\nvar _ = 0\n"}, 2,
		`go[0]: "y" is declared at p/a.go:6 in a scope inside example.com/m/p.F#x`)
}

func TestRenamedShadowsPackageNameRefused(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nfunc helper() int { return 1 }\n\nfunc F() int {\n\tv := 2\n\treturn v + helper()\n}\n"
	wantRenamed(t, []string{"F#v", "helper"}, []string{"p/a.go", src}, []string{"p/a.go", src + "\nvar _ = 0\n"}, 2,
		`go[0]: "helper" is declared at p/a.go:3 in a scope enclosing example.com/m/p.F#v`)
}

func TestRenamedOntoExistingRefused(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nvar a = 1\n\nvar b = 2\n"
	wantRenamed(t, []string{"a", "b"}, []string{"p/a.go", src}, []string{"p/a.go", src + "\nvar c = 3\n"}, 2,
		`go[0]: "b" is declared at p/a.go:5 in the same scope as example.com/m/p.a`)
}

func TestRenamedOntoPredeclaredRefused(t *testing.T) {
	t.Parallel()
	wantRenamed(t, []string{"a", "len"}, []string{"p/a.go", "package p\n\nvar a = 1\n"},
		[]string{"p/a.go", "package p\n\nvar b = 1\n"}, 2, `go[0]: "len" is predeclared`)
}

func TestRenamedUnchangedImporterComparedEqual(t *testing.T) {
	t.Parallel()
	// q imports p and only p/a.go is listed as changed: q is compared because it imports the package declaring the
	// renamed fields. Its use renamed with them is equal; left as it was, its binding changes and it differs.
	const p, q = "package p\n\ntype T struct {\n\tA int\n\tB int\n}\n",
		"package q\n\nimport \"example.com/m/p\"\n\nfunc G(t p.T) int { return t.A }\n"
	before := []string{"p/a.go", p, "q/q.go", q}
	fset := token.NewFileSet()
	renames := &renameMap{goNames: []goRename{
		{pkg: pkgP, object: "T.A", path: parseObjectPath("T.A"), to: "B"},
		{pkg: pkgP, object: "T.B", path: parseObjectPath("T.B"), to: "A"},
	}}
	for _, tc := range []struct {
		use  string
		want []string
	}{
		{"t.B", nil},
		{"t.A", []string{"q: func example.com/m/q.G differs",
			"q/q.go:5:30: A resolves to " + renamedKeyP + "T.A, before " + renamedKeyP + "T.B"}},
	} {
		after := module(t, fset, "p/a.go", swapped(p, "A int", "B int", "B int", "A int"),
			"q/q.go", swapped(q, "t.A", tc.use))
		b := module(t, fset, before...)
		b.changed, after.changed = []string{"p/a.go"}, []string{"p/a.go"}
		v, err := compareRenamed(b, after, renames, fset)
		if err != nil || len(v.refused) != 0 || !slices.Equal(v.differ, tc.want) || v.files != 2 {
			t.Errorf("use %s: err %v, refused %q, differ %q, files %d; want differ %q over 2 files",
				tc.use, err, v.refused, v.differ, v.files, tc.want)
		}
	}
}

func TestRenamedNothingComparedRefused(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nvar Old = 1\n"
	wantRenamed(t, []string{"Old", "New"}, []string{"p/a.go", src}, []string{"p/a.go", src}, 2,
		"the map renames Go objects but no .go file differs between the sides; nothing was compared")
}
