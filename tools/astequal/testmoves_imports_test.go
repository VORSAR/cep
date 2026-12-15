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

// listedMoveOutcome proves the TestA move from p_test to q_test over sides holding the before and after path, source
// pairs, every test file changed, each built as the adapter builds a revision (listedSide).
func listedMoveOutcome(t *testing.T, before, after []string) renameOutcome {
	t.Helper()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p_test.TestA"}}}}
	fset := token.NewFileSet()
	o, err := compareKindSides(listedSide(t, fset, before), listedSide(t, fset, after), m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// listedSide writes the path, source pairs as a module in a new directory and builds the side from go list there
// (listRevisionSide), every pair tracked and every test file changed.
func listedSide(t *testing.T, fset *token.FileSet, pairs []string) side {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"go.mod": "module " + modulePath + "\n\ngo 1.27\n"}
	for i := 0; i < len(pairs); i += 2 {
		files[pairs[i]] = pairs[i+1]
	}
	for name, src := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := listRevisionSide(dir, "the fixture", fset)
	if err != nil {
		t.Fatalf("listRevisionSide: %v", err)
	}
	s.tracked = map[string]bool{}
	for name := range maps.Keys(files) {
		s.tracked[name] = true
		if strings.HasSuffix(name, "_test.go") {
			s.changed = append(s.changed, name)
		}
	}
	slices.Sort(s.changed)
	return s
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

// listTest is TestA of package pkg using container/list, which testing does not link.
func listTest(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"container/list\"\n\t\"testing\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\tif list.New().Len() != 0 {\n\t\tt.Fatal(\"Len\")\n\t}\n}\n"
}

// container/list has no init function and no variable: read from its source, it has no start-up work.
func TestMoveBringingAStandardPackageWithNoStartUpWorkIsEqual(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest}
	noOutcome(t, listedMoveOutcome(t, append([]string{"p/a_test.go", listTest("p_test")}, both...),
		append([]string{"q/a_test.go", listTest("q_test")}, both...)))
}

// build is a module function whose start-up the judge follows: it returns memory it made and writes nothing shared.
func TestMoveBringingAPackageWhoseVariableCallsAnEffectFreeFunctionIsEqual(t *testing.T) {
	t.Parallel()
	noOutcome(t, importMove(t, "package a\n\nvar table = build()\n\nfunc build() []int { return []int{1} }\n\n"+
		"func F() int { return table[0] }\n"))
}

// image/png registers its format with package image in an init function, which another test of the binary observes
// through image.Decode.
func TestMoveBringingAStandardPackageWithAnInitIsRefused(t *testing.T) {
	t.Parallel()
	pngTest := func(pkg string) string {
		return "package " + pkg + "\n\nimport (\n\t\"image/png\"\n\t\"testing\"\n)\n\n" +
			"func TestA(t *testing.T) {\n\tif png.BestSpeed != -2 {\n\t\tt.Fatal(\"BestSpeed\")\n\t}\n}\n"
	}
	both := []string{"p/p.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest}
	o := listedMoveOutcome(t, append([]string{"p/a_test.go", pngTest("p_test")}, both...),
		append([]string{"q/a_test.go", pngTest("q_test")}, both...))
	want := "imports q: the test binary now imports image/png, whose start-up runs an init function; a move may " +
		"change the packages a test binary imports only when none it adds or removes has start-up work"
	if len(o.differ) > 0 || !slices.Contains(o.refused, want) {
		t.Fatalf("differ %q, refused %q; want refused to hold %q", o.differ, o.refused, want)
	}
}

// decodesPNG is TestA of package pkg, which wants image.Decode to know the png format: image/png registers it with
// package image in an init function, so the test passes only in a binary that links image/png.
func decodesPNG(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"bytes\"\n\t\"image\"\n\t\"testing\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\tif _, _, err := image.Decode(bytes.NewReader(nil)); err != image.ErrFormat {\n" +
		"\t\tt.Fatal(err)\n\t}\n}\n"
}

// pngProd is a production file of package pkg that links image/png into every binary holding pkg.
func pngProd(pkg string) string { return "package " + pkg + "\n\nimport _ \"image/png\"\n" }

// Run with go test, the moved TestA passes in p's binary, which links image/png through p's production file, and
// fails in q's, which does not: the moved test's own binary loses a package with start-up work. q keeps TestQ, so q's
// binary exists at both sides and its own set is unchanged.
func TestMoveIntoABinaryLackingAPackageWithStartUpWorkIsRefused(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", pngProd("p"), "p/b_test.go", "package p\n", "q/q.go", "package q\n",
		"q/q_test.go", "package q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) {}\n"}
	refusedOnly(t, listedMoveOutcome(t, append([]string{"p/a_test.go", decodesPNG("p_test")}, both...),
		append([]string{"q/a_test.go", decodesPNG("q_test")}, both...)),
		"moves[0]: the moved tests' test binary no longer links image/png (p's binary before, q's after), whose "+
			"start-up runs an init function; a moved test's binary must link the same packages with start-up work "+
			"before and after")
}

// The same move into a directory with no test before: q's binary is new, and the moved test's binary still loses
// image/png.
func TestMoveIntoANewBinaryLackingAPackageWithStartUpWorkIsRefused(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", pngProd("p"), "p/b_test.go", "package p\n", "q/q.go", "package q\n"}
	refusedOnly(t, listedMoveOutcome(t, append([]string{"p/a_test.go", decodesPNG("p_test")}, both...),
		append([]string{"q/a_test.go", decodesPNG("q_test")}, both...)),
		"moves[0]: the moved tests' test binary no longer links image/png (p's binary before, q's after), whose "+
			"start-up runs an init function; a moved test's binary must link the same packages with start-up work "+
			"before and after")
}

// The mirror: the moved test's before binary lacks image/png and its after binary, q's, links it; p's binary
// disappears with the move.
func TestMoveIntoABinaryGainingAPackageWithStartUpWorkIsRefused(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "q/q.go", pngProd("q"),
		"q/q_test.go", "package q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) {}\n"}
	refusedOnly(t, listedMoveOutcome(t, append([]string{"p/a_test.go", slicesTest("p_test")}, both...),
		append([]string{"q/a_test.go", slicesTest("q_test")}, both...)),
		"moves[0]: the moved tests' test binary now links image/png (p's binary before, q's after), whose "+
			"start-up runs an init function; a moved test's binary must link the same packages with start-up work "+
			"before and after")
}

// Both binaries link image/png: the moved test sees the same start-up work before and after.
func TestMoveBetweenBinariesLinkingTheSamePackagesWithStartUpWorkIsEqual(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", pngProd("p"), "p/b_test.go", "package p\n", "q/q.go", pngProd("q"),
		"q/q_test.go", "package q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) {}\n"}
	noOutcome(t, listedMoveOutcome(t, append([]string{"p/a_test.go", decodesPNG("p_test")}, both...),
		append([]string{"q/a_test.go", decodesPNG("q_test")}, both...)))
}

// tlsTest is TestA of package pkg using crypto/tls and net/http, standard packages that import vendored
// golang.org/x packages through their ImportMap.
func tlsTest(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"crypto/tls\"\n\t\"net/http\"\n\t\"testing\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\tif tls.VersionTLS12 == 0 || http.MethodGet == \"\" {\n\t\tt.Fatal(\"const\")\n\t}\n}\n"
}

// Every package the move brings into q's binary is read from its source, a vendored import resolved as go list's
// ImportMap resolves it: net/http is refused for its init functions, httpguts, which imports a vendored package and
// sets only tables of constants, is not refused, and no refusal says a source could not be read.
func TestMoveBringingStandardPackagesWithVendoredImportsReadsThem(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "p/b_test.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest}
	o := listedMoveOutcome(t, append([]string{"p/a_test.go", tlsTest("p_test")}, both...),
		append([]string{"q/a_test.go", tlsTest("q_test")}, both...))
	want := "imports q: the test binary now imports net/http, whose start-up runs an init function; a move may " +
		"change the packages a test binary imports only when none it adds or removes has start-up work"
	if !slices.Contains(o.refused, want) {
		t.Errorf("differ %q, refused %q; want refused to hold %q", o.differ, o.refused, want)
	}
	for _, r := range o.refused {
		if strings.Contains(r, "is not read") || strings.Contains(r, "/httpguts,") {
			t.Errorf("refused %q; want every package read, and httpguts judged to have no start-up work", r)
		}
	}
}
