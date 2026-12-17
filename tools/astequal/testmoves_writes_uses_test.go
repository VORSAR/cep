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

// A loop over an iterator runs it, as a call does and a library given it: one that a call made keeps where it is.
func TestMoveOfATestRunningASharedIteratorIsRefused(t *testing.T) {
	t.Parallel()
	const iterators = "func counter() iter.Seq[int] { n := 0; return func(yield func(int) bool) { n++; yield(n) } }\n" +
		"var next = counter()\n"
	const read, how = "_ = next != nil; _ = counter()", "runs a function that a call made"
	wantSharedCases(t, []sharedCase{
		{"a loop", iterators, "for range next {}", read, "p.next", how},
		{"a loop over its values", iterators, "for n := range next { _ = n }", read, "p.next", how},
		{"a local", iterators, "it := next; for range it {}", read, "p.next", how},
		{"a library's loop", iterators, "_ = slices.Collect(next)", read, "p.next", how},
		{"iter.Pull", iterators, "pull, stop := iter.Pull(next); defer stop(); _, _ = pull()", read, "p.next",
			"calls iter.Pull on next"},
		{"one the test makes", iterators, "for range counter() {}", read, "", ""},
		{"a function declared as one", "func three(yield func(int) bool) { _ = yield(1) && yield(2) }\nvar next = three\n",
			"for range next {}; _ = slices.Collect(next)", "for range next {}; for range three {}", "", ""},
	})
}
