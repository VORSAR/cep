package main

import (
	"fmt"
	"strings"
	"testing"
)

// heldTypeCase is a move of TestA from p to q with copies of the test types it uses, which q's test file holdsIn
// already declares as held; from is p's declaration of them. refused is a part of the refusal, "" for a move the proof
// accepts.
type heldTypeCase struct {
	name, from, held, testA string
	copies                  []string // the names copied, each from p to q
	more                    map[string]string
	refused                 string
	heldBefore              string // what q declares before the move, when that is not held
}

func runHeldTypeCases(t *testing.T, cases []heldTypeCase) {
	t.Helper()
	const imports = "\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\n"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			copies := make([]string, 0, len(tc.copies))
			for _, name := range tc.copies {
				copies = append(copies, fmt.Sprintf(`{"from": "p/p.%s", "to": "q/q.%s"}`, name, name))
			}
			more := map[string]string{"p/h_test.go": "package p\n\n" + tc.from, "q/h_test.go": "package q\n\n" + tc.held}
			for name, text := range tc.more {
				more[name] = text
			}
			beforeOnly := map[string]string{"p/a_test.go": "package p" + imports + tc.testA}
			if tc.heldBefore != "" {
				beforeOnly["q/h_test.go"] = "package q\n\n" + tc.heldBefore
			}
			before, after := fuzzSides(more, beforeOnly, map[string]string{"q/a_test.go": "package q" + imports + tc.testA})
			dir, from, to := kindRepo(t, before, after, `{"schema": 2, "commit": "test(q): TestA moves to q", "moves": `+
				`[{"from": "p", "to": "q", "decls": ["p/p.TestA"], "qualifiers": {}, "copies": [`+strings.Join(copies, ", ")+
				"]}]}\n")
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
	resType   = "type res struct{ n int }\n\nvar keep = res{2}\n"
	resString = "\nfunc (r res) String() string { return \"res\" }\n"
	// printsRes passes when res has a String method.
	printsRes = "func TestA(t *testing.T) {\n\tif got := fmt.Sprint(res{1}); got != \"res\" {\n\t\tt.Fatal(got)\n\t}\n}\n"
	embedsRes = "type res struct{ base }\n\nvar keep = res{}\n"
	printsNew = "func TestA(t *testing.T) {\n\tif got := fmt.Sprint(res{}); got != \"res\" {\n\t\tt.Fatal(got)\n\t}\n}\n"
)

// A method is a declaration of its own, so a type the destination already has can be equal to the copied one, word for
// word, and still answer an interface, fmt or errors.Is another way.
func TestMoveOntoATypeWithOtherMethodsIsRefused(t *testing.T) {
	t.Parallel()
	const extra = "moves[0]: copies[0]: example.com/m/q.res.String is a method of q/q.res, and p/p.res has none like it"
	runHeldTypeCases(t, []heldTypeCase{
		{name: "a method more", from: resType, held: resType + resString, testA: printsRes, copies: []string{"res"},
			refused: extra},
		{name: "on the pointer alone", from: resType, held: resType + strings.Replace(resString, "r res", "r *res", 1),
			testA: printsRes, copies: []string{"res"}, refused: extra},
		{name: "of a generic type", from: "type res[T any] struct{ n T }\n\nvar keep = res[int]{2}\n",
			held: "type res[T any] struct{ n T }\n\nvar keep = res[int]{2}\n" +
				strings.Replace(resString, "r res", "r res[T]", 1),
			testA: strings.Replace(printsRes, "res{1}", "res[int]{1}", 1), copies: []string{"res"}, refused: extra},
		{name: "promoted from an embedded type", from: "type base struct{}\n\n" + embedsRes,
			held: "type base struct{}\n\nfunc (base) String() string { return \"res\" }\n\n" + embedsRes, testA: printsNew,
			copies: []string{"res", "base"}, refused: "moves[0]: copies[0]: example.com/m/q.base.String is a method of q/q.res"},
		{name: "of the type an alias names", from: "type inner struct{ n int }\n\ntype res = inner\n\nvar keep = res{2}\n",
			held: "type inner struct{ n int }\n\nfunc (inner) String() string { return \"res\" }\n\ntype res = inner\n\n" +
				"var keep = res{2}\n", testA: printsRes, copies: []string{"res", "inner"},
			refused: "moves[0]: copies[0]: example.com/m/q.inner.String is a method of q/q.res"},
		{name: "in a file for another build", from: resType, held: resType, testA: printsRes, copies: []string{"res"},
			more:    map[string]string{"q/h_race_test.go": "//go:build race\n\npackage q\n" + resString},
			refused: "moves[0]: copies[0]: q/h_race_test.go:5 gives q/q.res the method String in another build"},
		{name: "in a file of the source for another build", from: resType, held: resType, testA: printsRes,
			copies: []string{"res"}, more: map[string]string{"p/h_race_test.go": "//go:build race\n\npackage p\n" + resString},
			refused: "moves[0]: copies[0]: p/h_race_test.go:5 gives p/p.res the method String in another build"},
	})
}

// The tests the destination already has print its type too, so a copy that brings the type a method changes what they
// do, though the type and the method are equal to the source's.
func TestMoveGivingATypeOfTheDestinationAMethodIsRefused(t *testing.T) {
	t.Parallel()
	const gained = "moves[0]: copies[0]: example.com/m/q.res.String is a method of q/q.res after the move, and q/q.res " +
		"before it has none like it"
	const buffered = "type res struct{ bytes.Buffer }\n\nvar keep = res{}\n"
	const buffer = "import \"bytes\"\n\n"
	onPointer := strings.Replace(resString, "r res", "r *res", 1)
	runHeldTypeCases(t, []heldTypeCase{
		{name: "on the value", from: resType + resString, held: resType + resString, heldBefore: resType, testA: printsRes,
			copies: []string{"res", "res.String"}, refused: gained},
		{name: "on the value, in place of the pointer's", from: resType + resString, held: resType + resString,
			heldBefore: resType + onPointer, testA: printsRes, copies: []string{"res", "res.String"}, refused: gained},
		{name: "in place of a library type's", from: buffer + buffered + onPointer, held: buffer + buffered + onPointer,
			heldBefore: buffer + buffered, testA: strings.Replace(printsNew, "res{}", "&res{}", 1),
			copies: []string{"res", "res.String"}, refused: gained},
		{name: "in place of an embedded type's", from: "type base struct{}\n\nfunc (base) String() string { return \"\" }\n\n" +
			embedsRes + resString, held: "type base struct{}\n\nfunc (base) String() string { return \"\" }\n\n" + embedsRes +
			resString, heldBefore: "type base struct{}\n\nfunc (base) String() string { return \"\" }\n\n" + embedsRes,
			testA: printsNew, copies: []string{"base", "base.String", "res", "res.String"},
			refused: "moves[0]: copies[2]: example.com/m/q.res.String is a method of q/q.res after the move"},
	})
}

// A type the destination has with the same methods is the copy it claims to be.
func TestMoveOntoATypeWithTheSameMethodsIsEqual(t *testing.T) {
	t.Parallel()
	runHeldTypeCases(t, []heldTypeCase{
		{name: "a method each", from: resType + resString, held: resType + resString, testA: printsRes,
			copies: []string{"res", "res.String"}},
		{name: "a promoted method each", from: "type base struct{}\n\nfunc (*base) String() string { return \"res\" }\n\n" +
			embedsRes, held: "type base struct{}\n\nfunc (*base) String() string { return \"res\" }\n\n" + embedsRes,
			testA:  strings.Replace(printsNew, "res{}", "&res{}", 1),
			copies: []string{"res", "base", "base.String"}},
		{name: "a library's type embedded", from: "type res struct{ error }\n\nvar keep = res{}\n",
			held: "type res struct{ error }\n\nvar keep = res{}\n", testA: strings.Replace(printsNew, "fmt.Sprint(res{})",
				"fmt.Sprint(res{fmt.Errorf(\"res\")})", 1), copies: []string{"res"}},
		{name: "no method", from: resType, held: resType, testA: strings.Replace(printsRes, `"res"`, `"{1}"`, 1),
			copies: []string{"res"}},
	})
}
