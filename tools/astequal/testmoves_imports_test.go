package main

import (
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
	both := []string{"a/a.go", aProd, "p/p.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest}
	return listedMoveOutcome(t, append([]string{"p/a_test.go", callsA("p_test")}, both...),
		append([]string{"q/a_test.go", callsA("q_test")}, both...))
}

// listedMoveOutcome proves the TestA move from p_test to q_test over module sides holding the before and after
// path, source pairs, every test file changed, with the packages each side's test binaries link as the go command
// lists them (listedDeps).
func listedMoveOutcome(t *testing.T, before, after []string) renameOutcome {
	t.Helper()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA"}}}}
	fset := token.NewFileSet()
	b, a := module(t, fset, before...), module(t, fset, after...)
	b.binaryDeps, a.binaryDeps = listedDeps(t, b), listedDeps(t, a)
	notTest := func(name string) bool { return !strings.HasSuffix(name, "_test.go") }
	b.changed, a.changed = slices.DeleteFunc(b.changed, notTest), slices.DeleteFunc(a.changed, notTest)
	o, err := compareKindSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// listedDeps writes the side s as a module in a new directory and returns the packages each of its test binaries
// links, as go list -deps -test names them (testBinaryDeps).
func listedDeps(t *testing.T, s side) map[string]map[string]bool {
	t.Helper()
	dir := t.TempDir()
	files := map[string][]byte{"go.mod": []byte("module " + modulePath + "\n\ngo 1.27\n")}
	maps.Copy(files, s.files)
	for name, src := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := goListEntries(dir, "the fixture")
	if err != nil {
		t.Fatalf("goListEntries: %v", err)
	}
	return testBinaryDeps(entries, modulePath)
}

// slicesTest is TestA of package pkg calling slices.Contains: testing links slices into every test binary.
func slicesTest(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"slices\"\n\t\"testing\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\tif !slices.Contains([]int{1}, 1) {\n\t\tt.Fatal(\"Contains\")\n\t}\n}\n"
}

// Before the go command listed each test binary's packages, the move was refused: slices, which the moved test
// imports, was missing from the packages q's test files import through testing's export data.
func TestMoveBringingAPackageTestingAlreadyLinksIsEqual(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest}
	noOutcome(t, listedMoveOutcome(t, append([]string{"p/a_test.go", slicesTest("p_test")}, both...),
		append([]string{"q/a_test.go", slicesTest("q_test")}, both...)))
}

// A test file that imports nothing leaves its binary linking testing all the same.
func TestMoveLeavingATestFileThatImportsNothingIsEqual(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "p/v_test.go", "package p\n\nvar v = 1\n", "q/q.go", modeProd,
		"q/q_test.go", modeTest}
	noOutcome(t, listedMoveOutcome(t, append([]string{"p/a_test.go", slicesTest("p_test")}, both...),
		append([]string{"q/a_test.go", slicesTest("q_test")}, both...)))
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
