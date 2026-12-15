package main

import "testing"

// The effect cases move TestA and setErr, whose start-up sets CEP_Y, from p to q in package p's and q's own test
// files: the move changes which test binary sets CEP_Y.

// setErrFile is a test file of package pkg holding setErr and TestA, which wants setErr nil.
func setErrFile(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nvar setErr = os.Setenv(\"CEP_Y\", \"1\")\n\n" +
		"func TestA(t *testing.T) {\n\tif setErr != nil {\n\t\tt.Fatal(setErr)\n\t}\n}\n"
}

// envTestFile is a test file of package pkg holding the test name, which wants CEP_Y to be want.
func envTestFile(pkg, name, want string) string {
	return "package " + pkg + "\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc " + name + "(t *testing.T) {\n" +
		"\tif v := os.Getenv(\"CEP_Y\"); v != \"" + want + "\" {\n\t\tt.Fatal(v)\n\t}\n}\n"
}

// Run with go test, the destination case passes before the move and, moved, TestQ reads CEP_Y as 1 where it read it
// unset; the source case's TestB reads it unset where it read 1. The rule refuses the effect itself, so a move that
// takes it along with its whole binary, which no test could observe, is refused too.
func TestMovingAVariableWithAnEffectIsRefused(t *testing.T) {
	t.Parallel()
	q, b := envTestFile("q", "TestQ", ""), envTestFile("p", "TestB", "1")
	for _, c := range []struct {
		name          string
		before, after []string
	}{
		{"a test in the destination", []string{"q/q_test.go", q}, []string{"q/q_test.go", q}},
		{"a test staying in the source", []string{"p/b_test.go", b}, []string{"p/b_test.go", b}},
		{"its whole binary", nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantStartupRefused(t, src(append(c.before, "p/a_test.go", setErrFile("p"))...),
				src(append(c.after, "q/a_test.go", setErrFile("q"))...),
				effectOf("before", "p/a_test.go", "setErr", "calls os.Setenv: …"),
				effectOf("after", "q/a_test.go", "setErr", "calls os.Setenv: …"))
		})
	}
}

// next is the effect of a variable initialised by a call of c.Next (counterProd).
const next = "calls example.com/m/c.Next: writes example.com/m/c.n"
