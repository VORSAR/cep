package main

import (
	"slices"
	"strings"
	"testing"
)

// A //go: line above a declaration tells the compiler how to build it. Run with go test, TestA counts one allocation
// before such a move and none after it.
func TestMoveChangingAGoLineDiffers(t *testing.T) {
	t.Parallel()
	const test = "func TestA(t *testing.T) {\n\tif testing.AllocsPerRun(1, func() { _ = *leak() }) != 1 {\n\t\tt.Fatal()\n\t}\n}\n\n"
	const noinline, leak = "//go:noinline\n", "func leak() *int {\n\tv := 1\n\treturn &v\n}\n"
	const uses = "func TestU(t *testing.T) { _ = leak() }\n"
	for _, c := range []struct {
		name, before, after string
		equal               bool
	}{
		{"dropped", noinline + leak, leak, false},
		{"added", leak, noinline + leak, false},
		{"changed", noinline + leak, "//go:nosplit\n" + leak, false},
		{"dropped from above its doc comment", noinline + "\n// leak leaks.\n" + leak, "// leak leaks.\n" + leak, false},
		{"kept", noinline + leak, noinline + leak, true},
		{"kept under a new comment", noinline + leak, "// leak leaks.\n//\n" + noinline + leak, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			moved := syntaxMove(t, test+c.before, test+c.after, []string{"leak"}, "", "")
			copied := syntaxMove(t, test, test, nil, c.before+uses, c.after+"\n", "leak")
			for how, lines := range map[string][]string{"moved": moved, "copied": copied} {
				want := "q/q_test.leak differs from p/p_test.leak moved"
				if c.equal && len(lines) > 0 || !c.equal && !slices.Contains(lines, want) {
					t.Errorf("%s: lines %q, want %q among them: %t", how, lines, want, !c.equal)
				}
			}
		})
	}
}

func TestMergeOfCopiesWithOtherGoLinesDiffers(t *testing.T) {
	t.Parallel()
	const noinline = "//go:noinline\n"
	for _, c := range []struct{ name, keep, drop, after, want string }{
		{"the dropped copy's", "", noinline, "", "merges[0]: p/p.strValue differs from p/p.strV in what stands beside it"},
		{"the kept copy's", noinline, "", noinline, "merges[0]: p/p.strValue differs from p/p.strV in what stands beside it"},
		{"the kept copy loses its own", noinline, noinline, "", "merges[0]: p/p.strV changed in a merge commit"},
		{"both", noinline, noinline, noinline, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			above := func(files []string, name, line string) []string {
				out := slices.Clone(files)
				for i := range out {
					out[i] = strings.Replace(out[i], "func "+name+"(", line+"func "+name+"(", 1)
				}
				return out
			}
			before := above(above(mergeBefore("s + Prod()"), "strV", c.keep), "strValue", c.drop)
			o := kindOutcome(t, mergeMap, before, above(mergeAfter("", "strV"), "strV", c.after))
			if c.want == "" {
				noOutcome(t, o)
				return
			}
			wantOutcome(t, o, 1, c.want)
		})
	}
}
