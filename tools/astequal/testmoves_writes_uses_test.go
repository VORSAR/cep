package main

import "testing"

// Each target of an assignment or a range holds the value on its own: the field one of them is says nothing of the
// next.
func TestMoveOfATestGivingSeveralTargetsASharedVariableIsRefused(t *testing.T) {
	t.Parallel()
	const box, read = "type box struct{ n int }\nvar tbl = &box{1}\n", "_ = tbl.n"
	const two = box + "func two() (*box, *box) { return tbl, tbl }\n"
	const keys = "type box struct{ n int }\nvar tbl = map[*box]*box{{1}: {1}}\n"
	wantSharedCases(t, []sharedCase{
		{"two results, the first a field", two, "var h struct{ a *box }; var y *box\n\th.a, y = two(); y.n = 2",
			"_, _ = two()", "p.tbl", "writes through y"},
		{"a range, the key a field", keys, "var h struct{ a *box }; var y *box\n\tfor h.a, y = range tbl { y.n = 2 }",
			"_ = len(tbl)", "p.tbl", "writes through y"},
		{"two fields", two, "var h struct{ a *box }; var k struct{ b *box }\n\th.a, k.b = two(); k.b.n = 2", "_, _ = two()",
			"p.tbl", "writes through k.b"},
		{"a field beside the one that holds it", box, "var h struct{ a, b *box }; h.a, h.b = tbl, &box{1}; h.b.n = 2", read, "", ""},
	})
}
