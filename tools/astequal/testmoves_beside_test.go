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

// A constant's value and type may come from its place in its group: iota counts the specs before it, and one with no
// expression repeats the one above. Run with go test, a test that ranges over rounds fails before such a move and runs
// no round after it.
func TestMoveChangingAConstantsValueDiffers(t *testing.T) {
	t.Parallel()
	const test = "func TestA(t *testing.T) {\n\tfor range rounds {\n\t\tt.Fatal(\"ran\")\n\t}\n}\n\n"
	const uses = "func TestU(t *testing.T) { _, _ = first, rounds }\n"
	for _, c := range []struct {
		name, before, after string
		equal               bool
	}{
		{"iota out of its group", "const (\n\tfirst = 0\n\trounds = iota\n)\n\n", "const rounds = iota\n\n", false},
		{"iota at its place in another group", "const (\n\tfirst = 0\n\trounds = iota\n)\n\n",
			"const (\n\tother = 5\n\trounds = iota\n)\n\nvar _ = other\n\n", true},
		{"a repeated expression", "const (\n\tfirst = 2\n\trounds\n)\n\n",
			"const (\n\tother = 0\n\trounds\n)\n\nvar _ = other\n\n", false},
		{"a repeated type", "const (\n\tfirst uint8 = 2\n\trounds\n)\n\n",
			"const (\n\tother uint16 = 2\n\trounds\n)\n\nvar _ = other\n\n", false},
		{"a value of its own", "const (\n\tfirst = 0\n\trounds = 1\n)\n\n", "const rounds = 1\n\n", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines := syntaxMove(t, test, test, nil, c.before+uses, c.after, "rounds")
			want := "q/q_test.rounds differs from p/p_test.rounds moved"
			if found := slices.Contains(lines, want); found == c.equal || c.equal && slices.ContainsFunc(lines,
				func(l string) bool { return strings.Contains(l, "rounds") }) {
				t.Errorf("lines %q, want %q among them: %t", lines, want, !c.equal)
			}
		})
	}
}

// Two constants with one text have two values at two places, and a kept one may take another when its group changes.
func TestMergeOfConstantsWithOtherValuesDiffers(t *testing.T) {
	t.Parallel()
	const other = "merges[0]: p/p.one differs from p/p.rounds in what stands beside it"
	for _, c := range []struct{ name, before, after, want string }{
		{"iota at another place", "const one = 1 - iota\n\nconst (\n\tkept = 3\n\trounds = 1 - iota\n)\n",
			"const (\n\tkept = 3\n\trounds = 1 - iota\n)\n", other},
		{"iota at one place in two groups", "const one = 1 - iota\n\nconst (\n\trounds = 1 - iota\n\tkept = 3\n)\n",
			"const (\n\trounds = 1 - iota\n\tkept = 3\n)\n", ""},
		{"another type", "const (\n\tbase uint8 = 1\n\tone\n)\n\nconst (\n\tkept uint16 = 1\n\trounds\n)\n\nvar _ = base\n",
			"const base uint8 = 1\n\nconst (\n\tkept uint16 = 1\n\trounds\n)\n\nvar _ = base\n", other},
		{"the kept one leaves its group", "const (\n\tkept = 3\n\trounds = 1 - iota\n)\n\nconst (\n\tpad = 0\n\tone = 1 - iota\n)\n\n" +
			"var _ = pad\n", "const kept = 3\n\nconst rounds = 1 - iota\n\nconst pad = 0\n\nvar _ = pad\n",
			"merges[0]: p/p.rounds changed in a merge commit"},
		{"one value at two places", "const one = 0 * iota\n\nconst (\n\tkept = 3\n\trounds = 0 * iota\n)\n",
			"const (\n\tkept = 3\n\trounds = 0 * iota\n)\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			file := func(consts, first string) []string {
				return []string{"p/p.go", "package p\n", "p/a_test.go", reshapeHeader + "\n" + consts +
					"\nvar _ = kept\n\nfunc TestA(t *testing.T) { _, _ = " + first + ", rounds }\n"}
			}
			o := kindOutcome(t, &renameMap{schema: 2, merges: []testMerge{{keep: "p/p.rounds", drop: []string{"p/p.one"}}}},
				file(c.before, "one"), file(c.after, "rounds"))
			if c.want == "" {
				noOutcome(t, o)
				return
			}
			wantOutcome(t, o, 1, c.want)
		})
	}
}
