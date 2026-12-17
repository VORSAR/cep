package main

import (
	"go/build"
	"go/token"
	"maps"
	"os"
	"os/exec"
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

// listedSide is builtSide with its tree loaded for the start-up judge, as the start-up precondition loads it: by the
// prover the test holds (proverOf), so both its sides share the standard library.
func listedSide(t *testing.T, fset *token.FileSet, pairs []string) side {
	t.Helper()
	s, dir := builtSide(t, fset, pairs)
	var err error
	if s.startup, err = proverOf(t).judge.LoadListed(dir, s.listing); err != nil {
		t.Fatalf("loading the tree for the start-up judge: %v", err)
	}
	return s
}

// builtSide writes the path, source pairs as a module in a new directory dir (writeModule) and builds the side from go
// list there (listRevisionSide), every pair tracked and every test file changed.
func builtSide(t *testing.T, fset *token.FileSet, pairs []string) (s side, dir string) {
	t.Helper()
	dir, files := writeModule(t, pairs)
	s, err := proverOf(t).listRevisionSide(dir, "the fixture", fset)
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
	return s, dir
}

// writeModule writes the path, source pairs as a module in a new directory, with a go.mod of no requirement when the
// pairs hold none, and returns the directory and the files written.
func writeModule(t *testing.T, pairs []string) (dir string, files map[string]string) {
	t.Helper()
	dir = t.TempDir()
	files = map[string]string{"go.mod": "module " + modulePath + "\n\ngo 1.27\n"}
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
	return dir, files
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
			"os.Setenv: calls syscall.Setenv: calls the function value syscall.copyenv); a move may change the packages "+
			"a test binary imports only when none it adds or removes has start-up work")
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

// decodesPNG is TestA of package pkg, which wants package image to know the PNG signature: image/png registers the
// format with package image in an init function, so the test passes only in a binary that links image/png.
func decodesPNG(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"errors\"\n\t\"image\"\n\t\"strings\"\n\t\"testing\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\t_, _, err := image.Decode(strings.NewReader(\"\\x89PNG\\r\\n\\x1a\\n\"))\n" +
		"\tif errors.Is(err, image.ErrFormat) {\n\t\tt.Fatal(err)\n\t}\n}\n"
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
// ImportMap resolves it: net/http is refused for its init functions, and httpguts, which imports a vendored package
// and sets only tables of constants, is not refused. The one source not read is that of net on Linux, where a build
// with cgo compiles files of it that go list leaves out; on macOS net has none.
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
	netOfCgo := false
	for _, r := range o.refused {
		isNet := strings.Contains(r, " net, whose start-up is not read: cgo (cgo_linux.go, ")
		netOfCgo = netOfCgo || isNet
		if strings.Contains(r, "is not read") && !isNet || strings.Contains(r, "/httpguts,") {
			t.Errorf("refused %q; want every package but net on Linux read, and httpguts with no start-up work", r)
		}
	}
	if onLinux := build.Default.GOOS == "linux"; netOfCgo != onLinux {
		t.Errorf("net refused for its cgo files: %v, on %s", netOfCgo, build.Default.GOOS)
	}
}

// initTraced are the packages the test binary of the module directory dir's package pkg initialises, in the order its
// own trace (GODEBUG=inittrace=1) names them: those with variables to set or init functions to run.
func initTraced(t *testing.T, dir, pkg string) []string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pkg.test")
	if _, err := goOutput(dir, "test", "-c", "-o", bin, pkg); err != nil {
		t.Fatalf("go test -c: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), bin, "-test.run=^$")
	cmd.Env = append(cmd.Environ(), "GODEBUG=inittrace=1")
	var trace strings.Builder
	cmd.Stderr = &trace
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v", bin, err)
	}
	var order []string
	for line := range strings.Lines(trace.String()) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "init" && f[1] != "main" {
			order = append(order, f[1])
		}
	}
	return order
}

// The order read from the archives is the one the linked test binary reports when it runs: q, which imports only os,
// first of the fixture's packages, then z, whose path sorts last, then the external test package that imports both.
func TestInitOrderIsTheOneTheTestBinaryRuns(t *testing.T) {
	t.Parallel()
	pairs := append(libModule(zSetsMode), "q/q.go", modeProd, "q/z_test.go", callsZ("q_test", "TestZ"), "q/v_test.go",
		"package q_test\n\nimport \"example.com/m/q\"\n\nvar mode = map[string]string{\"q\": q.Mode}\n")
	dir, _ := writeModule(t, pairs)
	s, err := proverOf(t).listRevisionSide(dir, "the fixture", token.NewFileSet())
	if err != nil {
		t.Fatalf("listRevisionSide: %v", err)
	}
	order, err := binaryInitOrder(s, "q")
	if err != nil {
		t.Fatalf("binaryInitOrder: %v", err)
	}
	want := initTraced(t, dir, "./q")
	got := slices.DeleteFunc(slices.Clone(order), func(pkg string) bool { return !slices.Contains(want, pkg) })
	if !slices.Equal(got, want) {
		t.Errorf("order %q; want, as the binary runs them, %q", got, want)
	}
	own := slices.DeleteFunc(order, func(pkg string) bool { return !strings.Contains(pkg, "example") })
	if want := []string{"example.com/m/q", "z.example/z", "example.com/m/q_test"}; !slices.Equal(own, want) {
		t.Errorf("the fixture's packages initialise in the order %q; want %q", own, want)
	}
}

// libModule are the files of z.example/z, a module the fixture's requires from its own directory z: a package outside
// the module whose import path sorts after the module's. zProd is its production file.
func libModule(zProd string) []string {
	return []string{"go.mod", "module " + modulePath + "\n\ngo 1.27\n\nrequire z.example/z v0.0.0\n\n" +
		"replace z.example/z => ./z\n", "z/go.mod", "module z.example/z\n\ngo 1.27\n", "z/z.go", zProd}
}

// zSetsMode sets CEP_MODE in an init function.
const zSetsMode = "package z\n\nimport \"os\"\n\nfunc init() { _ = os.Setenv(\"CEP_MODE\", \"x\") }\n\n" +
	"func F() int { return 1 }\n"

// callsZ is the test function name of package pkg calling z.F.
func callsZ(pkg, name string) string {
	return "package " + pkg + "\n\nimport (\n\t\"testing\"\n\n\t\"z.example/z\"\n)\n\n" +
		"func " + name + "(t *testing.T) {\n\tif z.F() != 1 {\n\t\tt.Fatal(\"F\")\n\t}\n}\n"
}

// modeProdOf is modeProd in package pkg.
func modeProdOf(pkg string) string { return strings.Replace(modeProd, "package q", "package "+pkg, 1) }

// unsetMode is pkg's in-package test, which wants Mode unset. It makes pkg import testing, so pkg initialises after
// testing and everything testing imports at both sides, and before a package that sorts after testing.
func unsetMode(pkg string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nfunc TestMode(t *testing.T) {\n\tif Mode != \"\" {\n" +
		"\t\tt.Fatal(Mode)\n\t}\n}\n"
}

// orderMove is the move of decl from one directory to another over sides whose only difference is the moved test's
// file, before at from/a_test.go and after at to/a2_test.go.
func orderMove(t *testing.T, from, to string, decl, before, after string, both []string) renameOutcome {
	t.Helper()
	m := &renameMap{schema: 2, moves: []testMove{{from: from, to: to, decls: []string{decl}}}}
	fset := token.NewFileSet()
	o, err := compareKindSides(listedSide(t, fset, append([]string{from + "/a_test.go", before}, both...)),
		listedSide(t, fset, append([]string{to + "/a2_test.go", after}, both...)), m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// Run with go test, TestMode passes before the move and fails after it with Mode x. q's binary links z at both sides,
// through q's external test file: z's path sorts after q's, so q initialises first. The moved in-package test makes
// q itself import z, so z's init function now runs before q's variables.
func TestMoveMakingALibraryInitialiseBeforeThePackageUnderTestIsRefused(t *testing.T) {
	t.Parallel()
	both := append(libModule(zSetsMode), "p/p.go", "package p\n", "p/b_test.go", callsZ("p", "TestB"), "q/q.go",
		modeProd, "q/q_test.go", unsetMode("q"), "q/z_test.go", callsZ("q_test", "TestZ"))
	refusedOnly(t, orderMove(t, "p", "q", "p/p.TestA", callsZ("p", "TestA"), callsZ("q", "TestA"), both),
		"order q: the test binary now initialises z.example/z, whose start-up runs an init function, before "+
			"example.com/m/q, not after it; a move may change the order a test binary initialises its packages in only "+
			"when none it reorders has start-up work")
}

// The same in the source: the in-package import of z leaves p with the moved test, and p's variables now initialise
// before z's init function runs, not after it.
func TestMoveMakingALibraryInitialiseAfterThePackageUnderTestIsRefused(t *testing.T) {
	t.Parallel()
	both := append(libModule(zSetsMode), "p/p.go", modeProdOf("p"), "p/q_test.go", unsetMode("p"), "p/z_test.go",
		callsZ("p_test", "TestZ"), "q/q.go", "package q\n", "q/b_test.go", callsZ("q", "TestB"))
	refusedOnly(t, orderMove(t, "p", "q", "p/p.TestA", callsZ("p", "TestA"), callsZ("q", "TestA"), both),
		"order p: the test binary now initialises z.example/z, whose start-up runs an init function, after "+
			"example.com/m/p, not before it; a move may change the order a test binary initialises its packages in only "+
			"when none it reorders has start-up work")
}

// Within one directory: TestA leaves package p for p_test, so p no longer imports z and initialises before it.
func TestMoveToTheExternalTestPackageReorderingALibraryIsRefused(t *testing.T) {
	t.Parallel()
	both := append(libModule(zSetsMode), "p/p.go", modeProdOf("p"), "p/q_test.go", unsetMode("p"))
	refusedOnly(t, orderMove(t, "p", "p", "p/p.TestA", callsZ("p", "TestA"), callsZ("p_test", "TestA"), both),
		"order p: the test binary now initialises z.example/z, whose start-up runs an init function, after "+
			"example.com/m/p, not before it; a move may change the order a test binary initialises its packages in only "+
			"when none it reorders has start-up work")
}

// z has start-up code, a map the compiler fills when the binary starts, and no start-up work: where it initialises
// changes nothing.
func TestMoveReorderingALibraryWithNoStartUpWorkIsEqual(t *testing.T) {
	t.Parallel()
	both := append(libModule("package z\n\nvar one = map[string]int{\"a\": 1}\n\nfunc F() int { return one[\"a\"] }\n"),
		"p/p.go", "package p\n", "p/b_test.go", callsZ("p", "TestB"), "q/q.go", modeProd, "q/q_test.go", unsetMode("q"),
		"q/z_test.go", callsZ("q_test", "TestZ"))
	noOutcome(t, orderMove(t, "p", "q", "p/p.TestA", callsZ("p", "TestA"), callsZ("q", "TestA"), both))
}

// q's own in-package test imports z at both sides: z initialises before q before the move and after it.
func TestMoveKeepingALibraryBeforeThePackageUnderTestIsEqual(t *testing.T) {
	t.Parallel()
	both := append(libModule(zSetsMode), "p/p.go", "package p\n", "p/b_test.go", callsZ("p", "TestB"), "q/q.go",
		modeProd, "q/z_test.go", callsZ("q", "TestZ"))
	noOutcome(t, orderMove(t, "p", "q", "p/p.TestA", callsZ("p", "TestA"), callsZ("q", "TestA"), both))
}

// cgoSetsMode is package pkg's cgo file, whose init function sets CEP_MODE. go list, run without cgo, ignores it; a
// build with cgo, as go test -race needs on Linux, compiles it.
func cgoSetsMode(pkg string) string {
	return "package " + pkg + "\n\n// int one(void) { return 1; }\nimport \"C\"\n\nimport \"os\"\n\n" +
		"func init() { _ = os.Setenv(\"CEP_MODE\", \"x\"); _ = C.one() }\n"
}

// plainF is the Go file of package pkg beside its cgo file: read alone, it has no start-up work.
func plainF(pkg string) string { return "package " + pkg + "\n\nfunc F() int { return 1 }\n" }

// Run with go test and cgo, TestQ passes before the move and fails after it with Mode x: a's cgo file holds an init
// function, which now runs in q's binary.
func TestMoveBringingAPackageWithACgoFileIsRefused(t *testing.T) {
	t.Parallel()
	both := []string{"a/a.go", plainF("a"), "a/c.go", cgoSetsMode("a"), "p/p.go", "package p\n", "q/q.go", modeProd,
		"q/q_test.go", modeTest}
	refusedOnly(t, listedMoveOutcome(t, append([]string{"p/a_test.go", callsA("p_test")}, both...),
		append([]string{"q/a_test.go", callsA("q_test")}, both...)),
		"imports q: the test binary now imports example.com/m/a, whose start-up is not read: cgo (c.go); a move may "+
			"change the packages a test binary imports only when none it adds or removes has start-up work")
}

// The same with the cgo file in a package outside the module.
func TestMoveBringingALibraryWithACgoFileIsRefused(t *testing.T) {
	t.Parallel()
	both := append(libModule(plainF("z")), "z/c.go", cgoSetsMode("z"), "p/p.go", "package p\n", "q/q.go", modeProd,
		"q/q_test.go", modeTest)
	refusedOnly(t, listedMoveOutcome(t, append([]string{"p/a_test.go", callsZ("p_test", "TestA")}, both...),
		append([]string{"q/a_test.go", callsZ("q_test", "TestA")}, both...)),
		"imports q: the test binary now imports z.example/z, whose start-up is not read: cgo (c.go); a move may "+
			"change the packages a test binary imports only when none it adds or removes has start-up work")
}

// No build here compiles z's cgo file for another system, and no binary that imports z its test file for cgo builds.
func TestMoveBringingALibraryWhoseCgoFilesAreNotBuiltIsEqual(t *testing.T) {
	t.Parallel()
	both := append(libModule(plainF("z")), "z/c.go", "//go:build plan9\n\n"+cgoSetsMode("z"), "z/c_test.go",
		"//go:build cgo\n\npackage z\n\nvar one = F()\n", "p/p.go", "package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest)
	noOutcome(t, listedMoveOutcome(t, append([]string{"p/a_test.go", callsZ("p_test", "TestA")}, both...),
		append([]string{"q/a_test.go", callsZ("q_test", "TestA")}, both...)))
}

// Run with go test -race, TestQ passes before the move and fails after it with Mode x: the race build of z, which the
// gate runs too, has an init function that go list, run without -race, leaves out. What the race build leaves out, and
// what no build of the gate compiles, is nothing more than the build without it has.
func TestMoveBringingALibraryWhoseRaceBuildHasMoreIsRefused(t *testing.T) {
	t.Parallel()
	setsMode := strings.Replace(zSetsMode, "func F", "func G", 1)
	for _, c := range []struct {
		name, constraint, source string
		refused                  bool
	}{
		{"a file of the race build", "race", setsMode, true},
		{"a file of the race build with cgo", "race && cgo", setsMode, true},
		{"a file the race build leaves out", "!race", "package z\n\nfunc G() int { return 2 }\n", false},
		{"a file of another build", "race && plan9", setsMode, false},
		{"a file of a build with another tag", "race && long", setsMode, false},
	} {
		both := append(libModule(plainF("z")), "z/r.go", "//go:build "+c.constraint+"\n\n"+c.source, "p/p.go",
			"package p\n", "q/q.go", modeProd, "q/q_test.go", modeTest)
		o := listedMoveOutcome(t, append([]string{"p/a_test.go", callsZ("p_test", "TestA")}, both...),
			append([]string{"q/a_test.go", callsZ("q_test", "TestA")}, both...))
		var want []string
		if c.refused {
			want = []string{"imports q: the test binary now imports z.example/z, whose start-up is not read: -race " +
				"(r.go); a move may change the packages a test binary imports only when none it adds or removes has " +
				"start-up work"}
		}
		if !slices.Equal(o.refused, want) || len(o.differ) > 0 {
			t.Errorf("%s: refused %q, differ %q; want refused %q", c.name, o.refused, o.differ, want)
		}
	}
}

// callsZAndA is TestA of package pkg calling z.example/z and its package a, both with an init function.
func callsZAndA(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"testing\"\n\n\t\"z.example/z\"\n\t\"z.example/z/a\"\n)\n\n" +
		"func TestA(t *testing.T) {\n\tif z.F() != a.F() {\n\t\tt.Fatal(\"F\")\n\t}\n}\n"
}

// The moved test's binary links z and z/a at both sides, p's before and q's, which is new, after. z comes first by
// its path, until z itself imports z/a: the two init functions then run in the other order.
func TestMoveBetweenBinariesInitialisingLibrariesInAnotherOrderIsRefused(t *testing.T) {
	t.Parallel()
	both := []string{"z/a/a.go", strings.Replace(zSetsMode, "package z", "package a", 1), "p/p.go", "package p\n",
		"q/q.go", "package q\n"}
	importsA := strings.Replace(zSetsMode, "import \"os\"", "import (\n\t\"os\"\n\n\t_ \"z.example/z/a\"\n)", 1)
	at, rule := "moves[0]: the moved tests leave p's binary for q's: the test binary now initialises ",
		" it; a move may change the order a test binary initialises its packages in only when none it reorders has "+
			"start-up work"
	refusedOnly(t, listedMoveOutcome(t,
		slices.Concat([]string{"p/a_test.go", callsZAndA("p_test")}, both, libModule(zSetsMode)),
		slices.Concat([]string{"q/a_test.go", callsZAndA("q_test")}, both, libModule(importsA))),
		at+"z.example/z, whose start-up runs an init function, after z.example/z/a, not before"+rule,
		at+"z.example/z/a, whose start-up runs an init function, before z.example/z, not after"+rule)
}

// p links package q, and q's binary its in-package test variant, which imports testing: testing and what it imports
// initialise before q there and after it in p's binary. Only the order of the packages outside the module counts
// between two binaries.
func TestMoveBetweenBinariesInitialisingAModulePackageElsewhereIsEqual(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n", "q/q.go", "package q\n\nvar one = map[string]int{\"a\": 1}\n\n" +
		"func F() int { return one[\"a\"] }\n", "q/b_test.go", "package q\n\nimport \"testing\"\n\n" +
		"func TestB(t *testing.T) {}\n"}
	usesQ := func(pkg string) string { return strings.ReplaceAll(callsA(pkg), "m/a\"", "m/q\"") }
	noOutcome(t, listedMoveOutcome(t,
		append([]string{"p/a_test.go", strings.Replace(usesQ("p_test"), "a.F()", "q.F()", 1)}, both...),
		append([]string{"q/a_test.go", strings.Replace(usesQ("q_test"), "a.F()", "q.F()", 1)}, both...)))
}
