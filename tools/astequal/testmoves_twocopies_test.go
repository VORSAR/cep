package main

import (
	"slices"
	"strings"
	"testing"
)

// limitDecls are a test type with a method, and a helper that gives a value of it.
const limitDecls = "\ntype limit struct{ n int }\n\nfunc (l limit) String() string { return \"limit\" }\n\n" +
	"func lim() limit { return limit{n: 1} }\n"

// limitTest is the test function name reading lim.
func limitTest(name string) string {
	return "\nfunc " + name + "(t *testing.T) {\n\tif lim().n != 1 {\n\t\tt.Fatal(lim())\n\t}\n}\n"
}

// testPackage is an in-package test file of package pkg holding decls.
func testPackage(pkg string, decls ...string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n" + strings.Join(decls, "")
}

// limitMove moves test from the package from to the package to, copying limit, its method and lim.
func limitMove(from, to, test string) testMove {
	mv := testMove{from: from, to: to, decls: []string{from + "/" + from + "." + test}}
	for _, name := range []string{"limit", "limit.String", "lim"} {
		mv.copies = append(mv.copies, pathMove{from: from + "/" + from + "." + name, to: to + "/" + to + "." + name})
	}
	return mv
}

// Two moves may each take a copy of the same declarations along, into two packages or into one: each moved test is
// read with the copy that lies beside it.
func TestTwoMovesThatCopyTheSameDeclarationsAreEqual(t *testing.T) {
	t.Parallel()
	keep := func(pkg string, tests ...string) []string {
		return []string{pkg + "/" + pkg + "_test.go", testPackage(pkg, append([]string{limitDecls}, tests...)...)}
	}
	stays := func(pkg string) []string { return []string{pkg + "/stay_test.go", testFileOf(pkg, "TestStays")} }
	for _, c := range []struct {
		name          string
		moves         []testMove
		before, after []string
	}{
		{"into two packages", []testMove{limitMove("p", "q", "TestA"), limitMove("p", "r", "TestB")},
			slices.Concat(keep("p", limitTest("TestA"), limitTest("TestB"), limitTest("TestKeep")), stays("q"), stays("r")),
			slices.Concat(keep("p", limitTest("TestKeep")), stays("q"), stays("r"), keep("q", limitTest("TestA")),
				keep("r", limitTest("TestB")))},
		{"into one package", []testMove{limitMove("p", "q", "TestA"), limitMove("p", "q", "TestB")},
			slices.Concat(keep("p", limitTest("TestA"), limitTest("TestB"), limitTest("TestKeep")), stays("q")),
			slices.Concat(keep("p", limitTest("TestKeep")), stays("q"), keep("q", limitTest("TestA"), limitTest("TestB")))},
		{"from two packages into one", []testMove{limitMove("p", "q", "TestA"), limitMove("r", "q", "TestB")},
			slices.Concat(keep("p", limitTest("TestA"), limitTest("TestKeep")), keep("r", limitTest("TestB"),
				limitTest("TestKeep")), stays("q")),
			slices.Concat(keep("p", limitTest("TestKeep")), keep("r", limitTest("TestKeep")), stays("q"), keep("q",
				limitTest("TestA"), limitTest("TestB")))},
	} {
		o := kindOutcome(t, &renameMap{schema: 2, moves: c.moves}, c.before, c.after)
		if exitOf(o) != 0 {
			t.Errorf("%s: exit %d, differ %q, refused %q; want 0", c.name, exitOf(o), o.differ, o.refused)
		}
	}
}

// A copy that is not equal differs, and a test read with its neighbour's copy differs too.
func TestTwoMovesOneOfWhoseCopiesChangesDiffer(t *testing.T) {
	t.Parallel()
	stays := []string{"q/stay_test.go", testFileOf("q", "TestStays"), "r/stay_test.go", testFileOf("r", "TestStays")}
	before := slices.Concat(stays, []string{"p/p_test.go", testPackage("p", limitDecls, limitTest("TestA"),
		limitTest("TestB"), limitTest("TestKeep"))})
	after := func(q, r string) []string {
		return slices.Concat(stays, []string{"p/p_test.go", testPackage("p", limitDecls, limitTest("TestKeep")),
			"q/q_test.go", testPackage("q", q, limitTest("TestA")), "r/r_test.go", testPackage("r", r, limitTest("TestB"))})
	}
	changed := strings.Replace(limitDecls, "n: 1", "n: 1 + 0", 1)
	m := &renameMap{schema: 2, moves: []testMove{limitMove("p", "q", "TestA"), limitMove("p", "r", "TestB")}}
	for want, sides := range map[string][]string{"q/q.lim differs from p/p.lim moved": after(changed, limitDecls),
		"r/r.lim differs from p/p.lim moved": after(limitDecls, changed)} {
		o := kindOutcome(t, m, before, sides)
		if exitOf(o) != 1 || !slices.Contains(o.differ, want) || len(o.differ) != 2 {
			t.Errorf("exit %d, differ %q, refused %q; want 1 with %q and its first difference", exitOf(o), o.differ,
				o.refused, want)
		}
	}
}
