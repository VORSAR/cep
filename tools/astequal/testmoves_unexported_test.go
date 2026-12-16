package main

import (
	"fmt"
	"strings"
	"testing"
)

// unexportedCase is a move of TestA from package p to another, with the declarations beside it: prod is p's
// production file after its clause, and code the moved file after its imports, in which PKG stands for how the moved
// code qualifies p's names. refused is a part of the refusal, "" for a move the proof accepts.
type unexportedCase struct {
	name, prod, code string
	beside           []string // the other names that move
	to               string   // the package the code moves to: "q" when empty, or "p_test"
	more             map[string]string
	refused          string
}

func runUnexportedCases(t *testing.T, cases []unexportedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			toPkg, toDir := "q", "q"
			if tc.to != "" {
				toPkg, toDir = tc.to, "p"
			}
			fromFile := "package p\n\nimport \"testing\"\n\n" + strings.ReplaceAll(tc.code, "PKG", "")
			toFile := "package " + toPkg + "\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\n" +
				strings.ReplaceAll(tc.code, "PKG", "p.")
			if !strings.Contains(tc.code, "PKG") {
				toFile = strings.Replace(fromFile, "package p\n", "package "+toPkg+"\n", 1)
			}
			decls := []string{`"p/p.TestA"`}
			for _, name := range tc.beside {
				decls = append(decls, fmt.Sprintf(`"p/p.%s"`, name))
			}
			more := map[string]string{"p/p.go": "package p\n\n" + tc.prod}
			for name, text := range tc.more {
				more[name] = text
			}
			before, after := fuzzSides(more, map[string]string{"p/a_test.go": fromFile},
				map[string]string{toDir + "/a_x_test.go": toFile})
			dir, from, to := kindRepo(t, before, after, fmt.Sprintf(`{"schema": 2, "commit": "test(q): TestA moves", "moves": `+
				`[{"from": "p", "to": "%s", "decls": [%s], "qualifiers": {"p": "p"}, "copies": []}]}`+"\n", toDir,
				strings.Join(decls, ", ")))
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
	// prodChecks gives T a method check that says no, and GetT a T whose type its caller does not see.
	prodChecks = "type T struct{}\n\nfunc (T) check() bool { return false }\n\nfunc GetT() any { return T{} }\n"
	// prodPair gives the caller an unnamed struct whose type it does not see, and asks for one.
	prodPair = "func GetPair() any { return struct{ a int }{1} }\n\n" +
		"func IsPair(v any) bool {\n\t_, ok := v.(struct{ a int })\n\treturn ok\n}\n"
	failed = "t.Fatal(\"bad\")\n\t}\n}\n"
)

// Two packages never mean the same unexported name, so an interface with an unexported method, or an unnamed struct
// with an unexported field, is another type in another package: an assertion that held no longer does.
func TestMoveOfCodeThatWritesATypeOfUnexportedNamesIsRefused(t *testing.T) {
	t.Parallel()
	const asks = "moves[0]: decls[0]: p/p.TestA writes an interface with the method check (p/a_test.go:6)"
	const shows = "moves[0]: decls[0]: p/p.TestA lets a struct type with the field a be seen (p/a_test.go:"
	runUnexportedCases(t, []unexportedCase{
		{name: "an asserted interface", prod: prodChecks, code: "func TestA(t *testing.T) {\n\tif c, ok := PKGGetT()." +
			"(interface{ check() bool }); ok && !c.check() {\n\t\t" + failed, refused: asks},
		{name: "in the external test package of the directory", to: "p_test", prod: prodChecks,
			code: "func TestA(t *testing.T) {\n\tif c, ok := PKGGetT().(interface{ check() bool }); ok && !c.check() {\n\t\t" +
				failed, refused: asks},
		{name: "a moved interface type", prod: prodChecks, beside: []string{"checker"},
			code: "type checker interface{ check() bool }\n\nfunc TestA(t *testing.T) {\n\tif c, ok := PKGGetT().(checker); " +
				"ok && !c.check() {\n\t\t" + failed,
			refused: "moves[0]: decls[1]: p/p.checker writes an interface with the method check (p/a_test.go:5)"},
		{name: "an asserted struct", prod: prodPair, code: "func TestA(t *testing.T) {\n\tif c, ok := PKGGetPair()." +
			"(struct{ a int }); ok && c.a != 2 {\n\t\t" + failed, refused: shows + "6)"},
		{name: "a struct asserted by an alias", prod: prodPair, beside: []string{"pair"}, code: "type pair = struct{ a int }\n\n" +
			"func TestA(t *testing.T) {\n\tif c, ok := PKGGetPair().(pair); ok && c.a != 2 {\n\t\t" + failed,
			refused: shows + "8)"},
		{name: "a type switch's case", prod: prodPair, code: "func TestA(t *testing.T) {\n\tswitch PKGGetPair().(type) {\n\t" +
			"case []int, struct{ a int }:\n\t\tt.Fatal(\"bad\")\n\t}\n}\n", refused: shows + "7)"},
		{name: "an argument", prod: prodPair, code: "func TestA(t *testing.T) {\n\tif PKGIsPair(struct{ a int }{1}) {\n\t\t" +
			failed, refused: shows + "6)"},
		{name: "a comparison", prod: prodPair, code: "func TestA(t *testing.T) {\n\tif (struct{ a int }{1}) == PKGGetPair() {\n" +
			"\t\t" + failed, refused: shows + "6)"},
		{name: "a row of a table", prod: prodPair, code: "func TestA(t *testing.T) {\n\tfor _, tc := range []struct{ a int }" +
			"{{1}} {\n\t\tvar v any = tc\n\t\tif PKGIsPair(v) {\n\t\t\tt.Fatal(\"bad\")\n\t\t}\n\t}\n}\n", refused: shows + "7)"},
		{name: "a result", prod: prodPair, code: "func TestA(t *testing.T) {\n\tpair := func() any { return struct{ a int }{1} }\n" +
			"\tif PKGIsPair(pair()) {\n\t\t" + failed, refused: shows + "6)"},
		{name: "an element", prod: prodPair, code: "func TestA(t *testing.T) {\n\tfor _, v := range []any{&struct{ a int }{1}} {\n" +
			"\t\tif PKGIsPair(v) {\n\t\t\tt.Fatal(\"bad\")\n\t\t}\n\t}\n}\n", refused: shows + "6)"},
		{name: "a type argument", prod: "func Is[T any](v T) bool {\n\t_, ok := any(v).(struct{ a int })\n\treturn ok\n}\n",
			code:    "func TestA(t *testing.T) {\n\tif PKGIs(struct{ a int }{1}) {\n\t\t" + failed,
			refused: shows + "6)"},
		{name: "a type argument written", prod: "func Is[T any](v any) bool {\n\t_, ok := v.(T)\n\treturn ok\n}\n",
			code: "func TestA(t *testing.T) {\n\tif PKGIs[struct{ a int }](1) {\n\t\t" + failed, refused: shows + "6)"},
		{name: "a part of a moved type", prod: prodPair, beside: []string{"box"}, code: "type box struct{ In struct{ a int } }\n\n" +
			"func TestA(t *testing.T) {\n\tif PKGIsPair(box{}) {\n\t\t" + failed, refused: shows + "8)"},
		{name: "a moved type's method the package asks for", beside: []string{"own", "own.check"},
			prod: "func Run(v any) bool {\n\tc, ok := v.(interface{ check() bool })\n\treturn ok && !c.check()\n}\n",
			code: "type own struct{}\n\nfunc (own) check() bool { return false }\n\nfunc TestA(t *testing.T) {\n\t" +
				"if PKGRun(own{}) {\n\t\t" + failed,
			refused: "moves[0]: decls[1]: p/p.own has the method check, which an interface of p/p (p/p.go) asks for"},
		{name: "a moved type's method the destination asks for", prod: "func Use(any) {}\n",
			beside: []string{"own", "own.check"}, code: "type own struct{}\n\nfunc (own) check() bool { return false }\n\n" +
				"func TestA(t *testing.T) {\n\tPKGUse(own{})\n}\n",
			more:    map[string]string{"q/r.go": "package q\n\ntype checker interface{ check() bool }\n"},
			refused: "moves[0]: decls[1]: p/p.own has the method check, which an interface of q/q (q/r.go) asks for"},
	})
}

// Go compares two types only where an interface holds a value: in an assertion, a comparison or reflection. A table's
// rows that enter none have their type checked by the compiler alone, in the destination as in the source.
func TestMoveOfCodeWhoseUnexportedNamesStayInItIsEqual(t *testing.T) {
	t.Parallel()
	runUnexportedCases(t, []unexportedCase{
		{name: "a table", prod: prodPair, code: "func TestA(t *testing.T) {\n\ttests := []struct {\n\t\tname string\n\t\tin any\n" +
			"\t}{{\"pair\", 1}}\n\tfor _, tc := range tests {\n\t\tt.Run(tc.name, func(t *testing.T) {\n\t\t\tif got := " +
			"PKGIsPair(tc.in); got {\n\t\t\t\tt.Fatalf(\"%s: %v\", tc.name, tc.in)\n\t\t\t}\n\t\t})\n\t}\n}\n"},
		{name: "a table of the package, passed on", prod: prodPair, beside: []string{"rows", "each"}, code: "var rows = " +
			"map[string]struct{ in, want int }{\"one\": {1, 1}}\n\nfunc each(t *testing.T, row struct{ in, want int }) {\n\t" +
			"if row.in != row.want {\n\t\tt.Fatal(row.in)\n\t}\n}\n\nfunc TestA(t *testing.T) {\n\tfor name := range rows {\n\t\t" +
			"each(t, rows[name])\n\t}\n\t_ = PKGGetPair\n}\n"},
		{name: "an interface with an exported method", prod: "type T struct{}\n\nfunc (T) Check() bool { return true }\n\n" +
			"func GetT() any { return T{} }\n", code: "func TestA(t *testing.T) {\n\tif c, ok := PKGGetT()." +
			"(interface{ Check() bool }); ok && !c.Check() {\n\t\t" + failed},
		{name: "a struct with exported fields", prod: "func GetPair() any { return struct{ A int }{1} }\n",
			code: "func TestA(t *testing.T) {\n\tif c, ok := PKGGetPair().(struct{ A int }); ok && c.A != 1 {\n\t\t" + failed},
		{name: "a production method a moved type embeds", beside: []string{"own"}, prod: prodChecks +
			"\nfunc Run(v any) bool {\n\tc, ok := v.(interface{ check() bool })\n\treturn ok && !c.check()\n}\n",
			code: "type own struct{ PKGT }\n\nfunc TestA(t *testing.T) {\n\tif !PKGRun(own{}) {\n\t\t" + failed},
		{name: "a moved type's method nothing asks for", prod: "func Use(any) {}\n", beside: []string{"own", "own.check"},
			code: "type own struct{ n int }\n\nfunc (o own) check() bool { return o.n == 0 }\n\nfunc TestA(t *testing.T) {\n\t" +
				"PKGUse(own{})\n\tif !(own{}).check() {\n\t\t" + failed},
	})
}
