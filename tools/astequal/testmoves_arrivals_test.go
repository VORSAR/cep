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

// Run with go test, the first two cases pass before the move and, moved, TestA reads m as 10 where it read 20, or as
// 20 where it read 10: w initialises on the other side of m. The rule refuses the writer wherever m lands, the third
// case's same writers before it included.
func TestArrivalThatReadsAVariableAStartUpWritesIsRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	for _, c := range []struct{ name, want, mAt, swAt, mTo, swTo string }{
		{"the writer lands after it", "20", "z_test.go", "s_test.go", "z_test.go", "zz_test.go"},
		{"the writer lands before it", "10", "a_test.go", "s_test.go", "a_test.go", "0_test.go"},
		{"the same writers before it", "20", "z_test.go", "s_test.go", "z_test.go", "s_test.go"},
	} {
		both := []string{"p/" + c.swAt, sw("p"), "q/" + c.swTo, sw("q"), "p/b_test.go", emptyTest("p", "TestB"),
			"q/q_test.go", emptyTest("q", "TestQ")}
		var want []string
		for _, sideName := range []string{"before", "after"} {
			want = append(want,
				effectOf(sideName, "p/"+c.swAt, "w", "calls example.com/m/p.setS: writes example.com/m/p.s"),
				effectOf(sideName, "q/"+c.swTo, "w", "calls example.com/m/q.setS: writes example.com/m/q.s"))
		}
		cases = append(cases, startupCase{c.name, src(append([]string{"p/" + c.mAt, mFile("p", c.want)}, both...)...),
			src(append([]string{"q/" + c.mTo, mFile("q", c.want)}, both...)...), want})
	}
	wantStartupRefused(t, cases...)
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
