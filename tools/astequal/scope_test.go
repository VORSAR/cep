package main

import (
	"slices"
	"testing"
)

// scopeVerdict type-checks the pairs, resolves the renames (object, to pairs of package example.com/m/p) and returns
// scopeRefusals with every target's new spelling taken from its entry.
func scopeVerdict(t *testing.T, renames []string, pairs ...string) []string {
	t.Helper()
	c := checkedModule(t, pairs...)
	m := &renameMap{}
	for i := 0; i < len(renames); i += 2 {
		object := renames[i]
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: object, path: parseObjectPath(object), to: renames[i+1]})
	}
	targets, refused := c.resolveTargets(m)
	if len(refused) != 0 {
		t.Fatalf("resolve refused %q", refused)
	}
	spellings := map[string]string{}
	for _, tg := range targets {
		spellings[tg.id] = m.goNames[tg.entry].to
	}
	return scopeRefusals(c, m, targets, spellings)
}

// wantScopeRefusals checks the refusal lines, in order.
func wantScopeRefusals(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("scopeRefusals: got %q, want %q", got, want)
	}
}

func TestScopeCaptureRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"F#x", "y"},
		"p/a.go", "package p\n\nfunc F() {\n\tx := 1\n\t{\n\t\ty := 2\n\t\t_ = x + y\n\t}\n}\n")
	wantScopeRefusals(t, got, []string{`go[0]: "y" is declared at p/a.go:6 in a scope inside example.com/m/p.F#x`})
}

func TestScopeShadowsPackageNameRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"F#v", "helper"},
		"p/a.go", "package p\n\nfunc helper() int { return 1 }\n\nfunc F() int {\n\tv := 2\n\treturn v + helper()\n}\n")
	wantScopeRefusals(t, got,
		[]string{`go[0]: "helper" is declared at p/a.go:3 in a scope enclosing example.com/m/p.F#v`})
}

func TestScopeOntoExistingRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"a", "b", "F#x", "y"},
		"p/a.go", "package p\n\nvar a = 1\n\nvar b = 2\n\nfunc F(x, y int) int { return x + y }\n")
	wantScopeRefusals(t, got, []string{
		`go[0]: "b" is declared at p/a.go:5 in the same scope as example.com/m/p.a`,
		`go[1]: "y" is declared at p/a.go:7 in the same scope as example.com/m/p.F#x`,
	})
}

func TestScopeOntoPredeclaredRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"a", "len"}, "p/a.go", "package p\n\nvar a = 1\n")
	wantScopeRefusals(t, got, []string{`go[0]: "len" is predeclared`})
}

// eventShape is internal/event's skipSpace shape: a package function skipSpace, so renaming a package-level object
// to skipSpace collides in the same scope, and renaming a local to it collides in an enclosing scope.
const eventShape = "package p\n\nfunc skipSpace(s string) string { return s }\n\n" +
	"func parse(s string) string { return skipSpace(s) }\n\nfunc G(n string) string { return n }\n"

func TestScopeOntoPackageFunctionRefused(t *testing.T) {
	t.Parallel()
	wantScopeRefusals(t, scopeVerdict(t, []string{"parse", "skipSpace"}, "p/a.go", eventShape),
		[]string{`go[0]: "skipSpace" is declared at p/a.go:3 in the same scope as example.com/m/p.parse`})
	wantScopeRefusals(t, scopeVerdict(t, []string{"G#n", "skipSpace"}, "p/a.go", eventShape),
		[]string{`go[0]: "skipSpace" is declared at p/a.go:3 in a scope enclosing example.com/m/p.G#n`})
}

func TestScopeOntoTestClosureRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"fault", "typeFault"},
		"p/a.go", "package p\n\nfunc fault() string { return \"f\" }\n",
		"p/a_test.go", "package p\n\nfunc closureUser() {\n\ttypeFault := func() string { return fault() }\n\t_ = typeFault()\n}\n")
	wantScopeRefusals(t, got,
		[]string{`go[0]: "typeFault" is declared at p/a_test.go:4 in a scope inside example.com/m/p.fault`})
}

func TestScopeOntoInnerBlockLocalRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"pragmaRest#src", "toks"},
		"p/a.go", "package p\n\nfunc relex(s string) ([]string, error) { return []string{s}, nil }\n\n"+
			"func pragmaRest(src string) int {\n\tif rest := src; rest != \"\" {\n\t\ttoks, err := relex(rest)\n"+
			"\t\tif err != nil {\n\t\t\treturn 0\n\t\t}\n\t\treturn len(toks)\n\t}\n\treturn 0\n}\n")
	wantScopeRefusals(t, got,
		[]string{`go[0]: "toks" is declared at p/a.go:7 in a scope inside example.com/m/p.pragmaRest#src`})
}

// memberShape holds a struct with two fields and a method.
const memberShape = "package p\n\ntype T struct {\n\ta int\n\tc int\n}\n\nfunc (T) b() {}\n"

func TestScopeFieldOntoExistingMemberRefused(t *testing.T) {
	t.Parallel()
	wantScopeRefusals(t, scopeVerdict(t, []string{"T.a", "b"}, "p/a.go", memberShape),
		[]string{`go[0]: T.b already exists (p/a.go:8)`})
	wantScopeRefusals(t, scopeVerdict(t, []string{"T.b", "c"}, "p/a.go", memberShape),
		[]string{`go[0]: T.c already exists (p/a.go:5)`})
	got := scopeVerdict(t, []string{"T.a", "n"},
		"p/a.go", "package p\n\ntype Inner struct{ n int }\n\ntype T struct {\n\tInner\n\ta int\n}\n")
	wantScopeRefusals(t, got, []string{`go[0]: T.n already exists (p/a.go:3)`})
}

func TestScopeFieldOntoPromotedNameRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"T.a", "n"},
		"p/a.go", "package p\n\ntype T struct{ a int }\n\ntype E struct {\n\tT\n\tn int\n}\n")
	wantScopeRefusals(t, got, []string{`go[0]: E.n at p/a.go:7 would hide the promoted example.com/m/p.T.a`})
}

func TestScopeFieldOntoDeeperPromotedNameRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"T.a", "n"},
		"p/a.go", "package p\n\ntype T struct{ a int }\n\ntype Deep struct{ n int }\n\ntype D struct{ Deep }\n\n"+
			"type E struct {\n\tT\n\tD\n}\n")
	wantScopeRefusals(t, got, []string{`go[0]: E.n at p/a.go:5 would hide the promoted example.com/m/p.T.a`})
}

func TestScopeNamedByExampleRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"F", "G"},
		"p/a.go", "package p\n\nfunc F() {}\n",
		"p/a_test.go", "package p\n\nfunc ExampleF() { F() }\n\nfunc ExampleT_G() {}\n")
	wantScopeRefusals(t, got, []string{
		`go[0]: ExampleF at p/a_test.go:3 names F; a test rename is S1.1c-13's`,
		`go[0]: ExampleT_G at p/a_test.go:5 names G; a test rename is S1.1c-13's`,
	})
}

func TestScopeFieldOntoUnrelatedLocalSpellingAllowed(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"T.f", "tables"},
		"p/a.go", "package p\n\ntype T struct{ f int }\n\nfunc G() int {\n\ttables := 1\n\treturn tables\n}\n")
	wantScopeRefusals(t, got, nil)
}

func TestScopeLocalOntoOtherFunctionsLocalAllowed(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"F#y", "tables"},
		"p/a.go", "package p\n\nfunc F() int {\n\ty := 1\n\treturn y\n}\n\nfunc G() int {\n\ttables := 2\n\treturn tables\n}\n")
	wantScopeRefusals(t, got, nil)
}

func TestScopeFieldNoPromotedCollisionAllowed(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"T.a", "n", "I.Do", "Run"},
		"p/a.go", "package p\n\ntype T struct{ a int }\n\ntype E struct {\n\t*T\n\tm int\n}\n\n"+
			"type U struct{ n int }\n\ntype I interface{ Do() }\n\ntype W struct{ I }\n\nfunc (U) Run() {}\n")
	wantScopeRefusals(t, got, nil)
}

func TestScopeSwapAllowed(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"a", "b", "b", "a", "F#x", "y", "F#y", "x"},
		"p/a.go", "package p\n\nvar a = 1\n\nvar b = 2\n\nfunc F(x, y int) int { return a - b + x - y }\n")
	wantScopeRefusals(t, got, nil)
}

func TestScopeChainAllowed(t *testing.T) {
	t.Parallel()
	const chain = "package p\n\nvar nullErr = 1\n\nvar nullFault = 2\n"
	wantScopeRefusals(t, scopeVerdict(t, []string{"nullErr", "nullFault", "nullFault", "nullFaultX"}, "p/a.go", chain), nil)
	wantScopeRefusals(t, scopeVerdict(t, []string{"nullErr", "nullFault"}, "p/a.go", chain),
		[]string{`go[0]: "nullFault" is declared at p/a.go:5 in the same scope as example.com/m/p.nullErr`})
}

func TestScopeNotNamedByExampleAllowed(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"F", "G"},
		"p/a.go", "package p\n\nfunc F() {}\n",
		"p/a_test.go", "package p\n\nfunc ExampleFG() { F() }\n\nfunc Example_other() {}\n\nfunc Examples() {}\n")
	wantScopeRefusals(t, got, nil)
}

// scopeVerdictAt type-checks the pairs and returns scopeRefusals for one entry (object → to of package
// example.com/m/p) whose target is the object declared at file:line:col, for a key the resolver does not take: a
// member of a type literal inside a function, <Decl>#<k>.<M>.
func scopeVerdictAt(t *testing.T, object, to, at string, pairs ...string) []string {
	t.Helper()
	c := checkedModule(t, pairs...)
	m := &renameMap{goNames: []goRename{{pkg: pkgP, object: object, path: parseObjectPath(object), to: to}}}
	obj := declaredObjectAt(t, c, at)
	targets := []target{{entry: 0, id: c.objectID(obj), obj: obj}}
	return scopeRefusals(c, m, targets, newSpellings(targets, m))
}

// anonymousStructShape declares an anonymous struct inside F, its fields a (p/a.go:4:16) and b.
const anonymousStructShape = "package p\n\nfunc F() int {\n\tvar x struct{ a, b int }\n\treturn x.a + x.b\n}\n"

func TestScopeAnonymousStructFieldOntoSiblingRefused(t *testing.T) {
	t.Parallel()
	wantScopeRefusals(t, scopeVerdictAt(t, "F#1.a", "b", "p/a.go:4:16", "p/a.go", anonymousStructShape),
		[]string{"go[0]: struct{a int; b int}.b already exists (p/a.go:4)"})
	got := scopeVerdictAt(t, "G#1.M", "N", "p/a.go:3:21",
		"p/a.go", "package p\n\nfunc G(y interface{ M(); N() }) { y.M() }\n")
	wantScopeRefusals(t, got, []string{"go[0]: interface{M(); N()}.N already exists (p/a.go:3)"})
}

func TestScopeAnonymousStructFieldAllowed(t *testing.T) {
	t.Parallel()
	wantScopeRefusals(t, scopeVerdictAt(t, "F#1.a", "c", "p/a.go:4:16", "p/a.go", anonymousStructShape), nil)
}

func TestScopeNestedAnonymousStructFieldOntoSiblingRefused(t *testing.T) {
	t.Parallel()
	got := scopeVerdict(t, []string{"T.outer.inner", "other"},
		"p/a.go", "package p\n\ntype T struct{ outer struct{ inner, other int } }\n")
	wantScopeRefusals(t, got, []string{"go[0]: struct{inner int; other int}.other already exists (p/a.go:3)"})
}
