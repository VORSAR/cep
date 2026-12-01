package main

import (
	"go/ast"
	"go/types"
	"iter"
	"maps"
	"slices"
	"strings"
	"testing"
)

// keyedModule type-checks the pairs and builds the side's keyer; renames, triples of pkg, object and to, are the
// go[] entries the before side applies (none on an after side).
func keyedModule(t *testing.T, renames []string, pairs ...string) (*typeCheckedSide, *symbolicKeyer) {
	t.Helper()
	c := checkedModule(t, pairs...)
	m := &renameMap{}
	for i := 0; i < len(renames); i += 3 {
		m.goNames = append(m.goNames, goRename{
			pkg: renames[i], object: renames[i+1], path: parseObjectPath(renames[i+1]), to: renames[i+2],
		})
	}
	targets, refused := c.resolveTargets(m)
	if len(refused) != 0 {
		t.Fatalf("resolve: refused %q", refused)
	}
	return c, newSymbolicKeyer(c, newSpellings(targets, m))
}

// declaredObjectAt is the object declared at file:line:col (a type switch clause's object at its clause's keyword).
func declaredObjectAt(t *testing.T, c *typeCheckedSide, at string) types.Object {
	t.Helper()
	for _, cu := range c.units {
		for obj := range joinedObjects(cu.info) {
			if strings.HasSuffix(c.objectID(obj), "@"+at) {
				return obj
			}
		}
	}
	t.Fatalf("no object declared at %s", at)
	return nil
}

// joinedObjects yields every object info defines or records implicitly.
func joinedObjects(info *types.Info) iter.Seq[types.Object] {
	return func(yield func(types.Object) bool) {
		for _, obj := range info.Defs {
			if obj != nil && !yield(obj) {
				return
			}
		}
		for _, obj := range info.Implicits {
			if !yield(obj) {
				return
			}
		}
	}
}

// wantKeysAt checks the key of the object declared at each position (positions and keys written by hand).
func wantKeysAt(t *testing.T, c *typeCheckedSide, k *symbolicKeyer, want map[string]string) {
	t.Helper()
	for _, at := range slices.Sorted(maps.Keys(want)) {
		if got := k.key(declaredObjectAt(t, c, at)); got != want[at] {
			t.Errorf("key of the object declared at %s: %q, want %q", at, got, want[at])
		}
	}
}

// useKeys is the key of every identifier that uses an object in file, in source order.
func useKeys(c *typeCheckedSide, k *symbolicKeyer, file string) []string {
	info := c.typeInfoOfFile(file)
	var keys []string
	ast.Inspect(c.files[file], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] != nil {
			keys = append(keys, k.key(info.Uses[id]))
		}
		return true
	})
	return keys
}

const keyP = pkgP + "."

func TestKeyPackageLevelAndMembers(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil, "p/a.go", "package p\n\ntype E struct{ X int }\n\nfunc (E) Promoted() {}\n\n"+
		"type S struct{ E; Name string }\n\nfunc (s S) Value() string { return s.Name }\n\n"+
		"type I interface{ Do() }\n\nvar V = 1\n")
	wantKeysAt(t, c, k, map[string]string{
		"p/a.go:3:6": keyP + "E", "p/a.go:3:16": keyP + "E.X", "p/a.go:5:10": keyP + "E.Promoted",
		"p/a.go:7:6": keyP + "S", "p/a.go:7:16": keyP + "S.E", "p/a.go:7:19": keyP + "S.Name",
		"p/a.go:9:7": keyP + "S.Value#s@1", "p/a.go:9:12": keyP + "S.Value",
		"p/a.go:11:6": keyP + "I", "p/a.go:11:19": keyP + "I.Do", "p/a.go:13:5": keyP + "V",
	})
}

func TestKeyNestedAnonymousField(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil, "p/a.go", "package p\n\ntype T struct{ outer struct{ inner int } }\n")
	wantKeysAt(t, c, k, map[string]string{"p/a.go:3:16": keyP + "T.outer", "p/a.go:3:30": keyP + "T.outer.inner"})
}

func TestKeyAnonymousTypeLiteralInFunc(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil, "p/a.go",
		"package p\n\nfunc F() { var a struct{ f int }; var b interface{ M() }; _, _ = a, b }\n")
	wantKeysAt(t, c, k, map[string]string{
		"p/a.go:3:16": keyP + "F#a@1", "p/a.go:3:26": keyP + "F#1.f", "p/a.go:3:39": keyP + "F#b@1",
		"p/a.go:3:52": keyP + "F#2.M",
	})
}

func TestKeyLocalTypeMember(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil, "p/a.go", "package p\n\nfunc encode() int {\n\ttype field struct {\n\t\tname string\n\t}\n"+
		"\tfs := []field{{name: \"a\"}}\n\treturn len(fs)\n}\n\nfunc two() int {\n\t{\n\t\ttype field struct{ name int }\n"+
		"\t\t_ = field{}\n\t}\n\ttype field struct {\n\t\tname string\n\t}\n\treturn len(field{}.name)\n}\n")
	wantKeysAt(t, c, k, map[string]string{
		"p/a.go:4:7": keyP + "encode#field@1", "p/a.go:5:3": keyP + "encode#field@1.name",
		"p/a.go:7:2": keyP + "encode#fs@1", "p/a.go:13:22": keyP + "two#field@1.name",
		"p/a.go:17:3": keyP + "two#field@2.name",
	})
}

// siblingLocals is the note's second worked example: two locals spelled x in sibling scopes (x at 7:3 and 11:3).
const siblingLocals = "package p\n\nfunc use(int) {}\n\nfunc F() {\n\t{\n\t\tx := 1\n\t\tuse(x)\n\t}\n\t{\n\t\t%s := 2\n\t\tuse(%s)\n\t}\n}\n"

func TestKeyLocalOrdinalsCountNewSpellings(t *testing.T) {
	t.Parallel()
	before := strings.ReplaceAll(siblingLocals, "%s", "x")
	after := strings.ReplaceAll(siblingLocals, "%s", "y")
	c, k := keyedModule(t, nil, "p/a.go", before)
	wantKeysAt(t, c, k, map[string]string{"p/a.go:7:3": keyP + "F#x@1", "p/a.go:11:3": keyP + "F#x@2"})
	want := map[string]string{"p/a.go:7:3": keyP + "F#x@1", "p/a.go:11:3": keyP + "F#y@1"}
	c, k = keyedModule(t, []string{pkgP, "F#x@2", "y"}, "p/a.go", before)
	wantKeysAt(t, c, k, want)
	c, k = keyedModule(t, nil, "p/a.go", after)
	wantKeysAt(t, c, k, want)
}

func TestKeySwap(t *testing.T) {
	t.Parallel()
	const swap = "package p\n\nvar %s = 1\n\nvar %s = 2\n\nfunc f() int { return %s - %s }\n"
	c, k := keyedModule(t, []string{pkgP, "a", "b", pkgP, "b", "a"}, "p/a.go", swapSource(swap, "a", "b"))
	ca, ka := keyedModule(t, nil, "p/a.go", swapSource(swap, "b", "a"))
	want := map[string]string{"p/a.go:3:5": keyP + "b", "p/a.go:5:5": keyP + "a", "p/a.go:7:6": keyP + "f"}
	wantKeysAt(t, c, k, want)
	wantKeysAt(t, ca, ka, want)
	wantUses := []string{"universe.int", keyP + "b", keyP + "a"}
	if got := useKeys(c, k, "p/a.go"); !slices.Equal(got, wantUses) {
		t.Errorf("before side's uses %q, want %q", got, wantUses)
	}
	if got := useKeys(ca, ka, "p/a.go"); !slices.Equal(got, wantUses) {
		t.Errorf("after side's uses %q, want %q", got, wantUses)
	}
}

// swapSource fills the swap source: first declared = 1, second = 2, f returning first - second.
func swapSource(format, first, second string) string {
	return strings.NewReplacer("var %s = 1", "var "+first+" = 1", "var %s = 2", "var "+second+" = 2",
		"%s - %s", first+" - "+second).Replace(format)
}

func TestKeyRenamedTypeCarriesItsMembers(t *testing.T) {
	t.Parallel()
	const src = "package p\n\ntype T struct{ f int }\n\nfunc (t T) M() int { x := t.f; return x }\n"
	want := map[string]string{
		"p/a.go:3:6": keyP + "U", "p/a.go:3:16": keyP + "U.f", "p/a.go:5:7": keyP + "U.M#t@1",
		"p/a.go:5:12": keyP + "U.M", "p/a.go:5:22": keyP + "U.M#x@1",
	}
	c, k := keyedModule(t, []string{pkgP, "T", "U"}, "p/a.go", src)
	wantKeysAt(t, c, k, want)
	c, k = keyedModule(t, nil, "p/a.go", strings.ReplaceAll(src, " T", " U"))
	wantKeysAt(t, c, k, want)
}

func TestKeyRenamedFuncCarriesItsLocals(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, []string{pkgP, "F", "G"}, "p/a.go", "package p\n\nfunc F(a int) int { b := a; return b }\n")
	wantKeysAt(t, c, k, map[string]string{
		"p/a.go:3:6": keyP + "G", "p/a.go:3:8": keyP + "G#a@1", "p/a.go:3:21": keyP + "G#b@1",
	})
}

func TestKeyInitAndBlankFuncsNumbered(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil,
		"p/b.go", "package p\n\nfunc init() { y := 2; _ = y }\n\nfunc _() { z := 3; _ = z }\n",
		"p/a.go", "package p\n\nfunc init() { x := 1; _ = x }\n\nfunc _() {}\n",
	)
	wantKeysAt(t, c, k, map[string]string{
		"p/a.go:3:6": keyP + "init@1", "p/a.go:3:15": keyP + "init@1#x@1", "p/a.go:5:6": keyP + "_@1",
		"p/b.go:3:6": keyP + "init@2", "p/b.go:3:15": keyP + "init@2#y@1", "p/b.go:5:6": keyP + "_@2",
		"p/b.go:5:12": keyP + "_@2#z@1",
	})
}

func TestKeyLabelImportUniverseAndStdlib(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil, "p/a.go", "package p\n\nimport str \"strings\"\n\n"+
		"func F() int {\nL:\n\tfor {\n\t\tbreak L\n\t}\n\treturn len(str.ToUpper(\"a\"))\n}\n")
	wantKeysAt(t, c, k, map[string]string{"p/a.go:6:1": keyP + "F:L"})
	for name, want := range map[string]string{
		"str": `import "strings" str`, "len": "universe.len", "ToUpper": "strings.ToUpper", "L": keyP + "F:L",
	} {
		for _, obj := range idents(t, c, c.units[0], name) {
			if got := k.key(obj); got != want {
				t.Errorf("%s: key %q, want %q", name, got, want)
			}
		}
	}
}

// typeSwitchSource declares v in a type switch with three clauses (case at 5:2, 7:2; default at 9:2).
const typeSwitchSource = "package p\n\nfunc F(x any) int {\n\tswitch v := x.(type) {\n\tcase int:\n\t\treturn v\n" +
	"\tcase string:\n\t\treturn len(v)\n\tdefault:\n\t\t_ = v\n\t\treturn 0\n\t}\n}\n"

func TestKeyTypeSwitchClausesAndSymbol(t *testing.T) {
	t.Parallel()
	c, k := keyedModule(t, nil, "p/a.go", typeSwitchSource)
	wantKeysAt(t, c, k, map[string]string{
		"p/a.go:3:8": keyP + "F#x@1", "p/a.go:5:2": keyP + "F#v@1", "p/a.go:7:2": keyP + "F#v@2",
		"p/a.go:9:2": keyP + "F#v@3",
	})
	var symbol *ast.Ident
	ast.Inspect(c.files["p/a.go"], func(n ast.Node) bool {
		if sw, ok := n.(*ast.TypeSwitchStmt); ok {
			symbol = sw.Assign.(*ast.AssignStmt).Lhs[0].(*ast.Ident)
		}
		return symbol == nil
	})
	want := keyP + "F#v@1|" + keyP + "F#v@2|" + keyP + "F#v@3"
	if got := k.typeSwitchSymbolKey(symbol); got != want {
		t.Errorf("the type switch symbol's key %q, want %q", got, want)
	}
	if got := k.typeSwitchSymbolKey(ast.NewIdent("v")); got != "" {
		t.Errorf("an identifier that is no type switch symbol: key %q, want \"\"", got)
	}
}
