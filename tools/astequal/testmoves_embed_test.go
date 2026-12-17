package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// embedLines moves TestA and the named declarations of p/a_test.go, whose text body is, from package p to q as it is,
// and returns the lines that differ or are refused. p and q each declare T, Box and I, which are not the same; r's are
// shared.
func embedLines(t *testing.T, body string, decls ...string) []string {
	t.Helper()
	own := func(pkg string) string {
		return "package " + pkg + "\n\ntype T struct{ " + strings.ToUpper(pkg) + " int }\n\ntype Box[E any] struct{ V E }\n\n" +
			"type I interface{ M() }\n"
	}
	file := func(pkg string) string {
		imports := "\t\"testing\"\n"
		if strings.Contains(body, "r.") {
			imports += "\n\t\"example.com/m/r\"\n"
		}
		return "package " + pkg + "\n\nimport (\n" + imports + ")\n\n" + body + "\n"
	}
	both := []string{"p/p.go", own("p"), "q/q.go", own("q"), "r/r.go", own("r"), "p/b_test.go", emptyTest("p", "TestB"),
		"q/b_test.go", emptyTest("q", "TestB")}
	fset := token.NewFileSet()
	b := module(t, fset, append([]string{"p/a_test.go", file("p")}, both...)...)
	a := module(t, fset, append([]string{"q/a_test.go", file("q")}, both...)...)
	b.changed, a.changed = []string{"p/a_test.go", "q/a_test.go"}, []string{"p/a_test.go", "q/a_test.go"}
	mv := testMove{from: "p", to: "q", decls: []string{"p/p.TestA"}}
	for _, d := range decls {
		mv.decls = append(mv.decls, "p/p."+d)
	}
	o, err := compareKindSides(b, a, &renameMap{schema: 2, moves: []testMove{mv}}, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return slices.Concat(o.differ, o.refused)
}

// An embedded type's name declares a field and uses a type: the field moves with its struct, the type does not. Run
// with go test, a test that asks whether the moved type has a method of p's T fails before such a move and passes in q,
// whose T has none.
func TestMoveEmbeddingATypeOfItsPackageDiffers(t *testing.T) {
	t.Parallel()
	const use = "\n\nfunc TestA(t *testing.T) { var e env; _ = e }"
	const fake = "type fake struct{ n int }\n\n"
	for _, c := range []struct {
		name, body string // PKG is "" for the package's own types, "r." for the shared ones
		decls      []string
		want       string
	}{
		{"a struct's", "type env struct{ PKGT }" + use, []string{"env"}, "q/q.env differs from p/p.env moved"},
		{"by pointer", "type env struct{ *PKGT }" + use, []string{"env"}, "q/q.env differs from p/p.env moved"},
		{"a generic type's", "type env struct{ PKGBox[int] }" + use, []string{"env"}, "q/q.env differs from p/p.env moved"},
		{"an interface's", "type env interface{ PKGI }" + use, []string{"env"}, "moves[0]: decls[1]: example.com/m/p.I.M is " +
			"a method of p/p.env, and q/q.env has none like it"},
		{"an anonymous struct's", "func TestA(t *testing.T) { _ = struct{ PKGT }{} }", nil,
			"q/q.TestA differs from p/p.TestA moved"},
		{"a nested struct's", "type env struct{ in struct{ PKGT } }" + use, []string{"env"},
			"q/q.env differs from p/p.env moved"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if lines := embedLines(t, strings.ReplaceAll(c.body, "PKG", ""), c.decls...); !slices.Contains(lines, c.want) {
				t.Errorf("its own: lines %q, want one to be %q", lines, c.want)
			}
			if lines := embedLines(t, strings.ReplaceAll(c.body, "PKG", "r."), c.decls...); len(lines) > 0 {
				t.Errorf("a shared type: lines %q, want none", lines)
			}
		})
	}
	if lines := embedLines(t, fake+"type env struct{ *fake }"+use, "env", "fake"); len(lines) > 0 {
		t.Errorf("a type that moves too: lines %q, want none", lines)
	}
}

// A type switch's symbol names one object per clause, all of which move with the test.
func TestMoveOfATypeSwitchIsEqual(t *testing.T) {
	t.Parallel()
	if lines := embedLines(t, "func TestA(t *testing.T) {\n\tvar x any = 1\n\tswitch v := x.(type) {\n\tcase int:\n\t\t_ = v + 1\n"+
		"\tcase string:\n\t\t_ = v + \"a\"\n\t}\n}"); len(lines) > 0 {
		t.Errorf("lines %q, want none", lines)
	}
}

// A file that only embeds a type uses it: the reads of a package's objects and of an object's files see it.
func TestAnEmbeddedTypeIsUsed(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, "p/p.go", "package p\n\ntype T struct{}\n", "q/q.go",
		"package q\n\nimport \"example.com/m/p\"\n\ntype E struct{ *p.T }\n\ntype Box[V any] struct{ v V }\n\n"+
			"func (b Box[V]) Get() V { return b.v }\n"), fset)
	if err != nil {
		t.Fatal(err)
	}
	typ := c.units[0].pkg.Scope().Lookup("T")
	if files := referencingFiles(c, c.objectID(typ)); !files["q/q.go"] || !files["p/p.go"] {
		t.Errorf("referencingFiles %v, want both files", files)
	}
	if !slices.Contains(sortedObjects(c.units[1]), typ) {
		t.Errorf("sortedObjects of q lack p.T")
	}
	for _, cu := range c.units {
		for id := range cu.info.Defs {
			if roles := len(namedObjects(cu.info, id)); roles > 1 != isEmbeddedField(id, c.files[cu.unit.files[0]]) {
				t.Errorf("%s names %d objects; only an embedded field's name has two", id.Name, roles)
			}
		}
	}
}

// isEmbeddedField reports id as the name of an embedded field of f.
func isEmbeddedField(id *ast.Ident, f *ast.File) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		field, ok := n.(*ast.Field)
		found = found || ok && len(field.Names) == 0 && baseTypeIdent(field.Type) == id
		return !found
	})
	return found
}
