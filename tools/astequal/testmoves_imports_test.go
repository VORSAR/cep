package main

import "testing"

// The import cases move TestA, which calls a.F, from p_test to q_test; q's binary did not import package a before.

// modeProd is package q's production file: Mode is CEP_MODE when q starts.
const modeProd = "package q\n\nimport \"os\"\n\nvar Mode = os.Getenv(\"CEP_MODE\")\n"

// callsA is TestA of package pkg calling a.F.
func callsA(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\tif a.F() != 1 {\n\t\tt.Fatal(\"F\")\n\t}\n}\n"
}

// modeTest is q's staying test, which wants CEP_MODE unset when q started.
const modeTest = "package q_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\n" +
	"func TestQ(t *testing.T) {\n\tif q.Mode != \"\" {\n\t\tt.Fatal(q.Mode)\n\t}\n}\n"

// importMove is the TestA move from p to q beside package a's production file aProd.
func importMove(t *testing.T, aProd string) renameOutcome {
	t.Helper()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA"}}}}
	both := []string{"a/a.go", aProd, "p/p.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest}
	return varMoveOutcome(t, m, append([]string{"p/a_test.go", callsA("p_test")}, both...),
		append([]string{"q/a_test.go", callsA("q_test")}, both...))
}

// Run with go test, the case passes before the move and, moved, TestQ reads Mode as x: a's init now runs in q's binary
// before q's.
func TestMoveBringingAPackageWithAnInitIntoABinaryIsRefused(t *testing.T) {
	t.Parallel()
	refusedOnly(t, importMove(t, "package a\n\nimport \"os\"\n\nfunc init() { _ = os.Setenv(\"CEP_MODE\", \"x\") }\n\n"+
		"func F() int { return 1 }\n"),
		"imports q: the test binary now imports example.com/m/a, whose start-up runs an init function; a move may "+
			"change the packages a test binary imports only when none it adds or removes has start-up work")
}

func TestMoveBringingAPackageWithAnEffectfulVariableIntoABinaryIsRefused(t *testing.T) {
	t.Parallel()
	refusedOnly(t, importMove(t, "package a\n\nimport \"os\"\n\nvar setErr = os.Setenv(\"CEP_MODE\", \"x\")\n\n"+
		"func F() int { return 1 }\n"),
		"imports q: the test binary now imports example.com/m/a, whose start-up sets setErr with an effect (calls "+
			"os.Setenv); a move may change the packages a test binary imports only when none it adds or removes has "+
			"start-up work")
}

func TestMoveBringingAPackageWithNoStartUpWorkIntoABinaryIsEqual(t *testing.T) {
	t.Parallel()
	noOutcome(t, importMove(t, "package a\n\nvar one = 1\n\nfunc F() int { return one }\n"))
}
