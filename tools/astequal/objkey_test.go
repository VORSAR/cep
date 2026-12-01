package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"testing"
)

// checkedModule type-checks module's side of the pairs and fails the test on a type error.
func checkedModule(t *testing.T, pairs ...string) *typeCheckedSide {
	t.Helper()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, pairs...), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	return c
}

// goMap is a map holding one go[] entry per "pkg", "object" pair, each renamed to z.
func goMap(pairs ...string) *renameMap {
	m := &renameMap{}
	for i := 0; i < len(pairs); i += 2 {
		m.goNames = append(m.goNames, goRename{pkg: pairs[i], object: pairs[i+1], path: parseObjectPath(pairs[i+1]), to: "z"})
	}
	return m
}

// wantDeclaredAt resolves one entry and checks that it is the object declared at file:line:col of pkg (the
// position identified by hand), with that position in its id.
func wantDeclaredAt(t *testing.T, c *typeCheckedSide, pkg, object, at string) {
	t.Helper()
	targets, refused := c.resolveTargets(goMap(pkg, object))
	if len(refused) != 0 || len(targets) != 1 {
		t.Fatalf("%s.%s: got targets %v, refused %q; want one target", pkg, object, targets, refused)
	}
	tg := targets[0]
	if got := c.fset.Position(tg.obj.Pos()).String(); got != at {
		t.Errorf("%s.%s: declared at %s, want %s", pkg, object, got, at)
	}
	if want := tg.obj.Pkg().Path() + "@" + at; tg.id != want {
		t.Errorf("%s.%s: id %s, want %s", pkg, object, tg.id, want)
	}
}

// wantRefused resolves the entries and checks the refusal lines, in entry order, and that nothing resolved.
func wantRefused(t *testing.T, c *typeCheckedSide, want []string, pairs ...string) {
	t.Helper()
	targets, refused := c.resolveTargets(goMap(pairs...))
	if len(targets) != 0 || !slices.Equal(refused, want) {
		t.Errorf("got targets %v, refused %q; want refused %q", targets, refused, want)
	}
}

const pkgP = "example.com/m/p"

func TestResolvePackageLevelNames(t *testing.T) {
	t.Parallel()
	c := checkedModule(t,
		"p/a.go", "package p\n\ntype T int\n\nfunc F() {}\n\nvar V = 1\n\nconst C = 2\n",
		"p/a_test.go", "package p\n\nvar W = T(1)\n",
	)
	for object, at := range map[string]string{
		"T": "p/a.go:3:6", "F": "p/a.go:5:6", "V": "p/a.go:7:5", "C": "p/a.go:9:7", "W": "p/a_test.go:3:5",
	} {
		wantDeclaredAt(t, c, pkgP, object, at)
	}
}

func TestResolveFieldsMethodsAndInterfaceMethods(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\ntype E struct{ X int }\n\nfunc (E) Promoted() {}\n\n"+
		"type S struct {\n\tE\n\tName string\n}\n\nfunc (s S) Value() string { return s.Name }\n\n"+
		"func (s *S) Ptr() {}\n\ntype I interface {\n\tDo()\n}\n")
	for object, at := range map[string]string{
		"S.E": "p/a.go:8:2", "S.Name": "p/a.go:9:2", "S.Value": "p/a.go:12:12", "S.Ptr": "p/a.go:14:13",
		"I.Do": "p/a.go:17:2", "E.Promoted": "p/a.go:5:10", "E.X": "p/a.go:3:16",
	} {
		wantDeclaredAt(t, c, pkgP, object, at)
	}
	wantRefused(t, c, []string{
		"go[0]: example.com/m/p has no object S.Promoted", "go[1]: example.com/m/p has no object S.X",
	}, pkgP, "S.Promoted", pkgP, "S.X")
}

func TestResolveNestedAnonymousStructField(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\ntype T struct {\n\touter struct {\n\t\tinner int\n\t}\n}\n")
	wantDeclaredAt(t, c, pkgP, "T.outer", "p/a.go:4:2")
	wantDeclaredAt(t, c, pkgP, "T.outer.inner", "p/a.go:5:3")
	wantRefused(t, c, []string{
		"go[0]: example.com/m/p has no object T.outer.missing", "go[1]: example.com/m/p has no object T.outer.inner.x",
	}, pkgP, "T.outer.missing", pkgP, "T.outer.inner.x")
}

func TestResolveExternalTestPackageObject(t *testing.T) {
	t.Parallel()
	c := checkedModule(t,
		"p/a.go", "package p\n\nfunc F() {}\n",
		"p/a_test.go", "package p_test\n\nimport \"example.com/m/p\"\n\nvar H = p.F\n\nfunc helper() {}\n",
	)
	wantDeclaredAt(t, c, pkgP+"_test", "helper", "p/a_test.go:7:6")
	wantDeclaredAt(t, c, pkgP+"_test", "H", "p/a_test.go:5:5")
	wantRefused(t, c, []string{"go[0]: example.com/m/p has no object helper"}, pkgP, "helper")
}

// localsSource declares a receiver, parameters, a result, a closure's parameter and two sibling-scope x's.
const localsSource = "package p\n\ntype T struct{}\n\nfunc (r T) M() T { return r }\n\n" +
	"func F(a int) (res int) {\n\tf := func(c int) int { return c }\n\t{\n\t\tx := 1\n\t\tres += f(x)\n\t}\n" +
	"\t{\n\t\tx := 2\n\t\tres += x + a\n\t}\n\treturn res\n}\n"

func TestResolveLocalsInSourceOrder(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", localsSource)
	for object, at := range map[string]string{
		"T.M#r": "p/a.go:5:7", "F#a": "p/a.go:7:8", "F#res": "p/a.go:7:16", "F#f": "p/a.go:8:2",
		"F#c": "p/a.go:8:12", "F#x@1": "p/a.go:10:3", "F#x@2": "p/a.go:14:3", "F#a@1": "p/a.go:7:8",
	} {
		wantDeclaredAt(t, c, pkgP, object, at)
	}
}

func TestResolveAmbiguousLocalRefused(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", localsSource)
	wantRefused(t, c, []string{"go[0]: F#x names 2 objects; add @1 … @2"}, pkgP, "F#x")
}

func TestResolveMethodLocal(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\ntype T struct{}\n\nfunc (T) M() int {\n\tv := 3\n\treturn v\n}\n\n"+
		"func M() int {\n\tv := 4\n\treturn v\n}\n\nfunc (t *T) N() (w int) { return }\n")
	wantDeclaredAt(t, c, pkgP, "T.M#v", "p/a.go:6:2")
	wantDeclaredAt(t, c, pkgP, "M#v", "p/a.go:11:2")
	wantDeclaredAt(t, c, pkgP, "T.N#w", "p/a.go:15:18")
	wantDeclaredAt(t, c, pkgP, "T.N#t", "p/a.go:15:7")
	wantRefused(t, c, []string{"go[0]: example.com/m/p has no object T.M#w"}, pkgP, "T.M#w")
}

func TestResolveLocalTypeMember(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\nfunc encode() int {\n\ttype field struct {\n\t\tname string\n\t}\n"+
		"\tfs := []field{{name: \"a\"}}\n\treturn len(fs)\n}\n\nfunc two() int {\n\t{\n\t\ttype field struct{ name int }\n"+
		"\t\t_ = field{}\n\t}\n\ttype field struct {\n\t\tname string\n\t}\n\treturn len(field{}.name)\n}\n")
	wantDeclaredAt(t, c, pkgP, "encode#field.name", "p/a.go:5:3")
	wantDeclaredAt(t, c, pkgP, "two#field@1.name", "p/a.go:13:22")
	wantDeclaredAt(t, c, pkgP, "two#field@2.name", "p/a.go:17:3")
	wantRefused(t, c, []string{
		"go[0]: two#field.name names 2 objects; add @1 … @2",
		"go[1]: example.com/m/p has no object encode#fs.name",
		"go[2]: example.com/m/p has no object encode#field.nope",
	}, pkgP, "two#field.name", pkgP, "encode#fs.name", pkgP, "encode#field.nope")
}

func TestResolveTypeSwitchClausesAreOneObjectEach(t *testing.T) {
	t.Parallel()
	c := checkedModule(t,
		"p/a.go", "package p\n\nfunc F(x any) int {\n\tswitch v := x.(type) {\n\tcase int:\n\t\treturn v\n"+
			"\tcase string:\n\t\treturn len(v)\n\tdefault:\n\t\t_ = v\n\t\treturn 0\n\t}\n}\n",
		"p/a_test.go", "package p\n\nvar _ = F(1)\n",
	)
	// The clauses' case/default keywords: a.go 5:2, 7:2 and 9:2.
	want := []string{pkgP + "@p/a.go:5:2", pkgP + "@p/a.go:7:2", pkgP + "@p/a.go:9:2"}
	for k, id := range want {
		targets, refused := c.resolveTargets(goMap(pkgP, fmt.Sprintf("F#v@%d", k+1)))
		if len(refused) != 0 || len(targets) != 1 || targets[0].id != id {
			t.Fatalf("F#v@%d: got targets %v, refused %q; want id %s", k+1, targets, refused, id)
		}
	}
	wantDeclaredAt(t, c, pkgP, "F#x", "p/a.go:3:8")
	wantRefused(t, c, []string{
		"go[0]: F#v names 3 objects; add @1 … @3", "go[1]: example.com/m/p has no object F#v@4",
	}, pkgP, "F#v", pkgP, "F#v@4")
	for _, cu := range c.units {
		var ids []string
		for n, obj := range cu.info.Implicits {
			if _, ok := n.(*ast.CaseClause); ok {
				ids = append(ids, c.objectID(obj))
			}
		}
		if slices.Sort(ids); !slices.Equal(ids, want) {
			t.Errorf("%s: clause ids %q, want %q", cu.unit.variant, ids, want)
		}
	}
}

func TestResolveNoSuchObjectRefused(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", localsSource)
	wantRefused(t, c, []string{
		"go[0]: example.com/m/nope has no object F",
		"go[1]: example.com/m/p has no object Nope",
		"go[2]: example.com/m/p has no object T.nope",
		"go[3]: example.com/m/p has no object F#x@3",
		"go[4]: example.com/m/p has no object G#x",
		"go[5]: example.com/m/p has no object F.nope",
		"go[6]: example.com/m/p has no object T.F#a",
		"go[7]: example.com/m/p has no object a.b.c#x",
		"go[8]: example.com/m/p has no object F#a.b",
		"go[9]: example.com/m/p has no object F#y",
	}, "example.com/m/nope", "F", pkgP, "Nope", pkgP, "T.nope", pkgP, "F#x@3", pkgP, "G#x", pkgP, "F.nope",
		pkgP, "T.F#a", pkgP, "a.b.c#x", pkgP, "F#a.b", pkgP, "F#y")
}

func TestResolveLabelRefused(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\nfunc F() {\nL:\n\tfor {\n\t\tbreak L\n\t}\n}\n")
	wantRefused(t, c, []string{"go[0]: example.com/m/p.F#L is a label"}, pkgP, "F#L")
}

func TestResolveGenericRefused(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\nfunc G[T any](t T) T { return t }\n\n"+
		"type B[T any] struct{ f T }\n\nfunc (b B[T]) M() T { return b.f }\n\nfunc (b *B[T]) N() {}\n")
	const why = " is a generic type or function, or a member of one"
	wantRefused(t, c, []string{
		"go[0]: example.com/m/p.G" + why, "go[1]: example.com/m/p.B" + why,
		"go[2]: example.com/m/p.B.M" + why, "go[3]: example.com/m/p.B.f" + why, "go[4]: example.com/m/p.B.N" + why,
	}, pkgP, "G", pkgP, "B", pkgP, "B.M", pkgP, "B.f", pkgP, "B.N")
	// A local of a generic method resolves from its FuncDecl's generic receiver.
	wantDeclaredAt(t, c, pkgP, "B.M#b", "p/a.go:7:7")
}

func TestResolveAliasRefused(t *testing.T) {
	t.Parallel()
	c := checkedModule(t, "p/a.go", "package p\n\ntype S struct{ f int }\n\ntype A = S\n")
	wantRefused(t, c, []string{
		"go[0]: example.com/m/p.A is a type alias", "go[1]: example.com/m/p.A.f is a type alias",
	}, pkgP, "A", pkgP, "A.f")
}
