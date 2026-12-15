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
	var cases []startupCase
	for _, c := range []struct {
		name          string
		before, after []string
	}{
		{"a test in the destination", []string{"q/q_test.go", q}, []string{"q/q_test.go", q}},
		{"a test staying in the source", []string{"p/b_test.go", b}, []string{"p/b_test.go", b}},
		{"its whole binary", nil, nil},
	} {
		cases = append(cases, startupCase{c.name, src(append(c.before, "p/a_test.go", setErrFile("p"))...),
			src(append(c.after, "q/a_test.go", setErrFile("q"))...),
			[]string{effectOf("before", "p/a_test.go", "setErr", "calls os.Setenv: …"),
				effectOf("after", "q/a_test.go", "setErr", "calls os.Setenv: …")}})
	}
	wantStartupRefused(t, cases...)
}

// next is the effect of a variable initialised by a call of c.Next (counterProd).
const next = "calls example.com/m/c.Next: writes example.com/m/c.n"

// effectRule ends each refusal of a moved flag registration.
const effectRule = "; a variable with a start-up effect moves only when no test stays in its source's binary and " +
	"none runs in its destination's before the move"

// registeringFile is a test file of package pkg holding TestA, which reads the flag variable n registered by call.
func registeringFile(pkg, call string) string {
	return "package " + pkg + "\n\nimport (\n\t\"flag\"\n\t\"testing\"\n)\n\nvar n = " + call + "\n\n" +
		"func TestA(t *testing.T) { _ = *n }\n"
}

// Registering a flag is the one effect the start-up rule allows: a test binary run with the flag, or a test that looks
// it up, sees the registration move.
func TestMovingAFlagVariableBesideOtherTestsIsRefused(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA", "p/p.n"}}}}
	q, b := []string{"q/q_test.go", emptyTest("q", "TestQ")}, []string{"p/b_test.go", emptyTest("p", "TestB")}
	var cases []startupCase
	for _, c := range []struct{ call, fn string }{
		{`flag.Bool("cepn", false, "usage")`, "flag.Bool"},
		{`flag.Uint64("cepn", 1, "usage")`, "flag.Uint64"},
		{`flag.CommandLine.Bool("cepn", false, "usage")`, "(*flag.FlagSet).Bool"},
		{`(flag.Int("cepn", 1, "usage"))`, "flag.Int"},
	} {
		moved := func(both []string) (before, after []string) {
			return append([]string{"p/a_test.go", registeringFile("p", c.call)}, both...),
				append([]string{"q/a_test.go", registeringFile("q", c.call)}, both...)
		}
		before, after := moved(q)
		cases = append(cases, startupCase{name: c.call, before: src(before...), after: src(after...)}) // the rule allows it
		refusedOnly(t, varMoveOutcome(t, m, before, after), "start-up p -> q: the arriving q.n has a start-up effect (calls "+
			c.fn+") and q's test binary already runs TestQ"+effectRule)
		before, after = moved(b)
		refusedOnly(t, varMoveOutcome(t, m, before, after), "start-up p -> q: the departing p.n had a start-up effect (calls "+
			c.fn+") and p's test binary still runs TestB"+effectRule)
		before, after = moved(nil)
		noOutcome(t, varMoveOutcome(t, m, before, after))
	}
	wantStartupRefused(t, cases...)
}
