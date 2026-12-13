package main

import "testing"

// The arrival cases move TestA and m, which reads s, from p to q; both packages hold s and w, whose start-up writes
// s through setS, and the commit leaves them unchanged.

// sw is a test file of package pkg holding s, w and setS.
func sw(pkg string) string {
	return "package " + pkg + "\n\nvar s = 1\n\nvar w = setS()\n\nfunc setS() int {\n\ts = 2\n\treturn 0\n}\n"
}

// mFile is a test file of package pkg holding m, which reads s, and TestA, which wants m to be want.
func mFile(pkg, want string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nvar m = s * 10\n\nfunc TestA(t *testing.T) {\n" +
		"\tif m != " + want + " {\n\t\tt.Fatal(m)\n\t}\n}\n"
}

// arrivalOf moves TestA and m from p's mAt to q's mTo beside s and w in p's swAt and q's swTo.
func arrivalOf(t *testing.T, want, mAt, swAt, mTo, swTo string) renameOutcome {
	t.Helper()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA", "p/p.m"},
		copies: []pathMove{{from: "p/p.s", to: "q/q.s"}}}}}
	both := []string{"p/" + swAt, sw("p"), "q/" + swTo, sw("q"), "p/b_test.go", emptyTest("p", "TestB"),
		"q/q_test.go", emptyTest("q", "TestQ")}
	return varMoveOutcome(t, m, append([]string{"p/" + mAt, mFile("p", want)}, both...),
		append([]string{"q/" + mTo, mFile("q", want)}, both...))
}

// Run with go test, each case passes before the move and, moved, TestA reads m as 10 where it read 20, or as 20 where
// it read 10.
func TestArrivalThatReadsAVariableAStartUpWritesIsRefusedWhenItsWritersChange(t *testing.T) {
	t.Parallel()
	const rule = "; an arriving variable that reads what a start-up writes must have the same writers initialise " +
		"before it"
	refusedOnly(t, arrivalOf(t, "20", "z_test.go", "s_test.go", "z_test.go", "zz_test.go"),
		"order p -> q: the arriving q.m reads a variable a start-up writes, and other writers initialise before it: "+
			"before [§.w writes §.s]; after []"+rule)
	refusedOnly(t, arrivalOf(t, "10", "a_test.go", "s_test.go", "a_test.go", "0_test.go"),
		"order p -> q: the arriving q.m reads a variable a start-up writes, and other writers initialise before it: "+
			"before []; after [§.w writes §.s]"+rule)
}

func TestArrivalThatReadsAVariableAStartUpWritesWithTheSameWritersIsEqual(t *testing.T) {
	t.Parallel()
	noOutcome(t, arrivalOf(t, "20", "z_test.go", "s_test.go", "z_test.go", "s_test.go"))
}

func TestArrivalThatReadsOnlyAVariableNoStartUpWritesMayLandAnywhere(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA", "p/p.m"},
		copies: []pathMove{{from: "p/p.s", to: "q/q.s"}}}}}
	s := "package PKG\n\nvar s = 1\n\nvar w = s + 1\n"
	both := []string{"p/s_test.go", replacePkg(s, "p"), "q/zz_test.go", replacePkg(s, "q"),
		"p/b_test.go", emptyTest("p", "TestB"), "q/q_test.go", emptyTest("q", "TestQ")}
	noOutcome(t, varMoveOutcome(t, m, append([]string{"p/z_test.go", mFile("p", "10")}, both...),
		append([]string{"q/a_test.go", mFile("q", "10")}, both...)))
}

// replacePkg is src with its PKG placeholder replaced by pkg.
func replacePkg(src, pkg string) string {
	return "package " + pkg + src[len("package PKG"):]
}

// emptyTest is a test file of package pkg holding the empty test name, which keeps pkg's test binary importing
// testing.
func emptyTest(pkg, name string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {}\n"
}
