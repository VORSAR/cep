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

// moveSetErr moves TestA and setErr from p to q.
var moveSetErr = &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.TestA",
	"p/p.setErr"}}}}

// Run with go test, the destination case passes before the move and, moved, TestQ reads CEP_Y as 1 where it read it
// unset; the source case's TestB reads it unset where it read 1.
func TestMovingAVariableWithAnEffectThatATestObservesIsRefused(t *testing.T) {
	t.Parallel()
	t.Run("a test in the destination", func(t *testing.T) {
		t.Parallel()
		q := envTestFile("q", "TestQ", "")
		refusedOnly(t, varMoveOutcome(t, moveSetErr,
			[]string{"p/a_test.go", setErrFile("p"), "q/q_test.go", q},
			[]string{"q/q_test.go", q, "q/a_test.go", setErrFile("q")}),
			arrivingEffect("q.setErr", "calls os.Setenv", "TestQ"))
	})
	t.Run("a test staying in the source", func(t *testing.T) {
		t.Parallel()
		b := envTestFile("p", "TestB", "1")
		refusedOnly(t, varMoveOutcome(t, moveSetErr,
			[]string{"p/a_test.go", setErrFile("p"), "p/b_test.go", b},
			[]string{"p/b_test.go", b, "q/a_test.go", setErrFile("q")}),
			departingEffect("p.setErr", "calls os.Setenv", "TestB"))
	})
}

// effectRule ends each refusal of a moved start-up effect a test may observe.
const effectRule = "; a variable with a start-up effect moves only when no test stays in its source's binary and " +
	"none runs in its destination's before the move"

// arrivingEffect is the refusal of the variable v arriving in q with effect while q's binary already runs test.
func arrivingEffect(v, effect, test string) string {
	return "start-up p -> q: the arriving " + v + " has a start-up effect (" + effect + ") and q's test binary " +
		"already runs " + test + effectRule
}

// departingEffect is the refusal of the variable v departing p with effect while p's binary still runs test.
func departingEffect(v, effect, test string) string {
	return "start-up p -> q: the departing " + v + " had a start-up effect (" + effect + ") and p's test binary " +
		"still runs " + test + effectRule
}

// next is the effect of a variable initialised by a call of c.Next (counterProd).
const next = "calls example.com/m/c.Next"

func TestMovingAVariableWithAnEffectWithItsWholeBinaryIsEqual(t *testing.T) {
	t.Parallel()
	noOutcome(t, varMoveOutcome(t, moveSetErr,
		[]string{"p/a_test.go", setErrFile("p")},
		[]string{"q/a_test.go", setErrFile("q")}))
}
