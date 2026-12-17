package main

import (
	"strings"
	"testing"
)

// methodCase is a move of TestA from p's external test package to q's, p's and q's files being more's. refused is a
// part of the refusal, "" for a move the proof accepts.
type methodCase struct {
	name, imports, body string // of TestA
	more                map[string]string
	refused             string
}

func runMethodCases(t *testing.T, cases []methodCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			testA := func(pkg string) string {
				return "package " + pkg + "\n\nimport (\n\t\"testing\"\n" + tc.imports + ")\n\nfunc TestA(t *testing.T) {\n\t" +
					tc.body + "\n}\n"
			}
			before, after := fuzzSides(tc.more, map[string]string{"p/a_test.go": testA("p_test")},
				map[string]string{"q/a_test.go": testA("q_test")})
			dir, from, to := kindRepo(t, before, after, moveTestAMap)
			code, stdout, stderr := renamesIn(dir, kindMapPath, from, to)
			want := 0
			if tc.refused != "" {
				want = 2
			}
			if code != want || stderr != "" || !strings.Contains(stdout, tc.refused) {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit %d and %q", code, stdout, stderr, want, tc.refused)
			}
		})
	}
}

const (
	importP   = "\n\t\"example.com/m/p\"\n"
	importQ   = "\n\t\"example.com/m/q\"\n"
	prodT     = "package p\n\ntype T struct{}\n"
	asksCheck = "if c, ok := any(p.T{}).(interface{ Check() bool }); ok && !c.Check() {\n\t\tt.Fatal(\"bad\")\n\t}"
	getsCheck = "moves[0]: p/export_test.go:3 gives T the method Check in p's test binary alone, and the moved code " +
		"may see it"
)

// A method a test file gives a production type is in that package's test binary alone, so a moved test that finds it
// by an interface finds it no more, or finds one it did not.
func TestMoveOfCodeThatMaySeeATestFilesMethodIsRefused(t *testing.T) {
	t.Parallel()
	const asksQ = "if _, ok := any(q.T{}).(interface{ Check() bool }); ok {\n\t\tt.Fatal(\"bad\")\n\t}"
	runMethodCases(t, []methodCase{
		{"asked by the moved test", importP, asksCheck, map[string]string{"p/p.go": prodT,
			"p/export_test.go": "package p\n\nfunc (T) Check() bool { return false }\n"}, getsCheck},
		{"of the destination's type", importQ, asksQ, map[string]string{"q/q.go": "package q\n\ntype T struct{}\n",
			"q/export_test.go": "package q\n\nfunc (*T) Check() bool { return false }\n"},
			"moves[0]: q/export_test.go:3 gives T the method Check in q's test binary alone"},
		{"read by a library", "\t\"fmt\"\n" + importP, "if fmt.Sprint(p.T{}) != \"{}\" {\n\t\tt.Fatal(\"bad\")\n\t}",
			map[string]string{"p/p.go": prodT, "p/export_test.go": "package p\n\nfunc (T) String() string { return \"T\" }\n"},
			"gives T the method String"},
		{"of a generic type, by an alias", importP, "_ = p.G[int]{}", map[string]string{
			"p/p.go":           "package p\n\ntype G[E any] struct{}\n\ntype N struct{}\n",
			"p/export_test.go": "package p\n\nfunc (g *G[E]) Check() bool { return false }\n\ntype A = N\n\nfunc (A) Run() {}\n"},
			"p/export_test.go:7 gives N the method Run"},
		{"of a file for another build", importP, asksCheck, map[string]string{"p/p.go": prodT, "p/export_test.go": "" +
			"//go:build race\n\npackage p\n\nfunc (T) Check() bool { return false }\n"}, "p/export_test.go:5 gives T the method Check"},
		{"through a package that imports p", "\n\t\"example.com/m/r\"\n", "r.Run()", map[string]string{"p/p.go": prodT,
			"r/r.go":           "package r\n\nimport \"example.com/m/p\"\n\nfunc Run() { _ = p.T{} }\n",
			"p/export_test.go": "package p\n\nfunc (T) Check() bool { return false }\n"}, getsCheck},
		{"unexported, asked by production code", importP, "p.Run(p.T{})", map[string]string{"p/p.go": prodT +
			"\nfunc Run(x any) bool {\n\tc, ok := x.(interface{ check() bool })\n\treturn ok && c.check()\n}\n",
			"p/export_test.go": "package p\n\nfunc (T) check() bool { return false }\n"}, "gives T the method check"},
		{"unexported, in place of a promoted one", importP, "p.Run()", map[string]string{"p/p.go": "package p\n\n" +
			"type base struct{}\n\nfunc (base) check() bool { return true }\n\ntype T struct{ base }\n\n" +
			"func Run() bool { return T{}.check() }\n",
			"p/export_test.go": "package p\n\nfunc (T) check() bool { return false }\n"},
			"moves[0]: p/p.go:9 uses check, which p/export_test.go:3 declares in p's test binary alone, and the moved code may " +
				"see it"},
		{"a function in place of a built-in one", importP, "p.Run()", map[string]string{
			"p/p.go":           "package p\n\nfunc Run() int { return min(1, 2) }\n",
			"p/export_test.go": "package p\n\nfunc min(a, b int) int { return a + b }\n"}, "p/p.go:3 uses min"},
	})
}

// A file no build compiles may give a method a receiver that only the parser takes: it names no type, so the method is
// no type's.
func TestMoveBesideAMethodOfNoTypeIsEqual(t *testing.T) {
	t.Parallel()
	testA := func(pkg string) string {
		return emptyTest(pkg, "TestA") + "\ntype res struct{}\n\nfunc (res) Run() {}\n"
	}
	for _, receiver := range []string{"()", "([]int)", "(func())", "(struct{})"} {
		t.Run(receiver, func(t *testing.T) {
			t.Parallel()
			before, after := fuzzSides(map[string]string{
				"p/x_test.go": "//go:build never\n\npackage p\n\nfunc " + receiver + " Run() {}\n",
				"q/x_test.go": "//go:build never\n\npackage q\n\nfunc " + receiver + " Run() {}\n"},
				map[string]string{"p/a_test.go": testA("p")}, map[string]string{"q/a_test.go": testA("q")})
			dir, from, to := kindRepo(t, before, after, `{"schema": 2, "commit": "test(q): TestA moves to q", "moves": `+
				`[{"from": "p", "to": "q", "decls": ["p/p.TestA", "p/p.res", "p/p.res.Run"], "qualifiers": {}, "copies": []}]}`+
				"\n")
			if code, stdout, stderr := renamesIn(dir, kindMapPath, from, to); code != 0 || stderr != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0", code, stdout, stderr)
			}
		})
	}
}

// What the moved code cannot see refuses nothing.
func TestMoveOfCodeThatCannotSeeATestFilesMethodIsEqual(t *testing.T) {
	t.Parallel()
	const reachesNothing = "if 1+1 != 2 {\n\t\tt.Fatal(\"bad\")\n\t}"
	runMethodCases(t, []methodCase{
		{"an unexported method nothing asks for", importP, "_ = p.T{}", map[string]string{"p/p.go": prodT,
			"p/export_test.go": "package p\n\nfunc (T) check() bool { return false }\n"}, ""},
		{"a test that reaches no production code", "", reachesNothing, map[string]string{"p/p.go": prodT,
			"p/export_test.go": "package p\n\nfunc (T) Check() bool { return false }\n"}, ""},
		{"a method of a test file's type", importP, "_ = p.T{}", map[string]string{"p/p.go": prodT,
			"p/export_test.go": "package p\n\ntype fake struct{}\n\nfunc (fake) Check() bool { return false }\n\n" +
				"type other = fake\n\nfunc (other) Run() {}\n"}, ""},
		{"a method of the external test package's type", importP, "_ = p.T{}", map[string]string{"p/p.go": prodT,
			"p/x_test.go": "package p_test\n\ntype T struct{}\n\nfunc (T) Check() bool { return false }\n"}, ""},
	})
}
