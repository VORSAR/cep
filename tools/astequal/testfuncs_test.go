package main

import (
	"go/token"
	"slices"
	"testing"
)

// testFunctionVerdict type-checks the pairs, resolves the renames (object, to pairs of package pkg) and returns
// scopeRefusals with every target's new spelling taken from its entry.
func testFunctionVerdict(t *testing.T, pkg string, renames []string, pairs ...string) []string {
	t.Helper()
	c := checkedModule(t, pairs...)
	m := &renameMap{}
	for i := 0; i < len(renames); i += 2 {
		object := renames[i]
		m.goNames = append(m.goNames, goRename{pkg: pkg, object: object, path: parseObjectPath(object), to: renames[i+1]})
	}
	targets, refused := c.resolveTargets(m)
	if len(refused) != 0 {
		t.Fatalf("resolve refused %q", refused)
	}
	return scopeRefusals(c, m, targets, newSpellings(targets, m))
}

// testFunctionPackage is a package p with one plain function, the base every test file below sits beside.
const testFunctionPackage = "package p\n\nfunc F() {}\n"

// An external test file's test renamed to a name go test does not read is refused: go test finds tests by name.
func TestScopeTestFunctionRenameRefused(t *testing.T) {
	t.Parallel()
	got := testFunctionVerdict(t, pkgP+"_test", []string{"TestTheThing", "CheckTheThing"},
		"p/a.go", testFunctionPackage,
		"p/x_test.go", "package p_test\n\nimport \"testing\"\n\nfunc TestTheThing(t *testing.T) {}\n")
	wantScopeRefusals(t, got, []string{"go[0]: example.com/m/p_test.TestTheThing: TestTheThing → CheckTheThing " +
		"renames a test function (go test finds tests by name)"})
}

// A helper renamed to a test name would become a test.
func TestScopeHelperRenamedToTestRefused(t *testing.T) {
	t.Parallel()
	got := testFunctionVerdict(t, pkgP, []string{"checkThing", "TestThing"},
		"p/a.go", testFunctionPackage, "p/a_test.go", "package p\n\nfunc checkThing() {}\n")
	wantScopeRefusals(t, got, []string{"go[0]: example.com/m/p.checkThing: checkThing → TestThing " +
		"renames a test function (go test finds tests by name)"})
}

func TestScopeBenchmarkFuzzExampleMainRenameRefused(t *testing.T) {
	t.Parallel()
	got := testFunctionVerdict(t, pkgP+"_test",
		[]string{"BenchmarkX", "MeasureX", "FuzzX", "ProbeX", "ExampleX", "DemoX", "TestMain", "SetupMain",
			"Test", "Verify", "Test_under", "Verify_under"},
		"p/a.go", testFunctionPackage,
		"p/x_test.go", "package p_test\n\nimport \"testing\"\n\n"+
			"func BenchmarkX(b *testing.B) {}\n\nfunc FuzzX(f *testing.F) {}\n\nfunc ExampleX() {}\n\n"+
			"func TestMain(m *testing.M) {}\n\nfunc Test(t *testing.T) {}\n\nfunc Test_under(t *testing.T) {}\n")
	const why = " renames a test function (go test finds tests by name)"
	wantScopeRefusals(t, got, []string{
		"go[0]: example.com/m/p_test.BenchmarkX: BenchmarkX → MeasureX" + why,
		"go[1]: example.com/m/p_test.FuzzX: FuzzX → ProbeX" + why,
		"go[2]: example.com/m/p_test.ExampleX: ExampleX → DemoX" + why,
		"go[3]: example.com/m/p_test.TestMain: TestMain → SetupMain" + why,
		"go[4]: example.com/m/p_test.Test: Test → Verify" + why,
		"go[5]: example.com/m/p_test.Test_under: Test_under → Verify_under" + why,
	})
}

// Neighbours that still prove: a name with a lower-case rune after the prefix, a non-test file's function and a
// method are not test functions.
func TestScopeNotTestFunctionRenameAllowed(t *testing.T) {
	t.Parallel()
	got := testFunctionVerdict(t, pkgP, []string{"Testify", "Verify", "TestX", "CheckX", "suite.TestY", "CheckY"},
		"p/a.go", "package p\n\nfunc TestX() {}\n",
		"p/a_test.go", "package p\n\nimport \"testing\"\n\nfunc Testify() {}\n\ntype suite struct{}\n\n"+
			"func (s *suite) TestY(t *testing.T) {}\n")
	wantScopeRefusals(t, got, nil)
}

// testRenameVerdict runs compareRenamed under a map of the given schema over two sides of package p_test; renames
// are object, to pairs.
func testRenameVerdict(t *testing.T, schema int, renames []string, before, after string) verdict {
	t.Helper()
	m := &renameMap{schema: schema}
	for i := 0; i < len(renames); i += 2 {
		m.goNames = append(m.goNames, goRename{pkg: pkgP + "_test", object: renames[i],
			path: parseObjectPath(renames[i]), to: renames[i+1]})
	}
	fset := token.NewFileSet()
	v, err := compareRenamed(module(t, fset, "p/a.go", testFunctionPackage, "p/x_test.go", before),
		module(t, fset, "p/a.go", testFunctionPackage, "p/x_test.go", after), m, fset)
	if err != nil {
		t.Fatalf("compareRenamed: %v", err)
	}
	return v
}

// testRenameSource is an external test file holding the named function with body.
func testRenameSource(name, body string) string {
	return "package p_test\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {" + body + "}\n"
}

func TestV2TestRenameOfTheSameKindIsCompared(t *testing.T) {
	t.Parallel()
	v := testRenameVerdict(t, 2, []string{"TestOld", "TestNew"}, testRenameSource("TestOld", " t.Log(1) "),
		testRenameSource("TestNew", " t.Log(1) "))
	if renamedExit(v) != 0 {
		t.Fatalf("exit %d, refused %q, differ %q; want 0", renamedExit(v), v.refused, v.differ)
	}
}

func TestV2TestRenameWithABodyChangeDiffers(t *testing.T) {
	t.Parallel()
	v := testRenameVerdict(t, 2, []string{"TestOld", "TestNew"}, testRenameSource("TestOld", " t.Log(1) "),
		testRenameSource("TestNew", " t.Log(2) "))
	if renamedExit(v) != 1 {
		t.Fatalf("exit %d, refused %q, differ %q; want 1", renamedExit(v), v.refused, v.differ)
	}
}

func TestV1MapStillRefusesATestRename(t *testing.T) {
	t.Parallel()
	v := testRenameVerdict(t, 1, []string{"TestOld", "TestNew"}, testRenameSource("TestOld", ""),
		testRenameSource("TestNew", ""))
	want := []string{"go[0]: example.com/m/p_test.TestOld: TestOld → TestNew renames a test function " +
		"(go test finds tests by name)"}
	if !slices.Equal(v.refused, want) {
		t.Fatalf("refused %q, want %q", v.refused, want)
	}
}

// v2TestRenameRefusals are the scope refusals of a schema-2 map renaming objects of an external test file.
func v2TestRenameRefusals(t *testing.T, renames []string, file string) []string {
	t.Helper()
	c := checkedModule(t, "p/a.go", testFunctionPackage, "p/x_test.go", file)
	m := &renameMap{schema: 2}
	for i := 0; i < len(renames); i += 2 {
		m.goNames = append(m.goNames, goRename{pkg: pkgP + "_test", object: renames[i],
			path: parseObjectPath(renames[i]), to: renames[i+1]})
	}
	targets, refused := c.resolveTargets(m)
	if len(refused) != 0 {
		t.Fatalf("resolve refused %q", refused)
	}
	return scopeRefusals(c, m, targets, newSpellings(targets, m))
}

func TestV2RenameOutOfTheTestNamespaceIsRefused(t *testing.T) {
	t.Parallel()
	got := v2TestRenameRefusals(t, []string{"TestX", "checkX", "helper", "TestHelper"},
		testRenameSource("TestX", "")+"\nfunc helper() {}\n")
	const why = " makes a test out of a helper or a helper out of a test (go test finds tests by name)"
	wantScopeRefusals(t, got, []string{
		"go[0]: example.com/m/p_test.TestX: TestX → checkX" + why,
		"go[1]: example.com/m/p_test.helper: helper → TestHelper" + why,
	})
}

func TestV2RenameAcrossTestKindsIsRefused(t *testing.T) {
	t.Parallel()
	got := v2TestRenameRefusals(t, []string{"TestX", "BenchmarkX", "TestY", "TestMain"},
		testRenameSource("TestX", "")+"\nfunc TestY(t *testing.T) {}\n")
	wantScopeRefusals(t, got, []string{
		"go[0]: example.com/m/p_test.TestX: TestX → BenchmarkX changes what kind of test it is",
		"go[1]: example.com/m/p_test.TestY: TestY → TestMain changes what kind of test it is",
	})
}

func TestV2TestMainAndExamplesAreNotRenamed(t *testing.T) {
	t.Parallel()
	got := v2TestRenameRefusals(t, []string{"TestMain", "TestMainX", "ExampleNew", "ExampleNewApp"},
		"package p_test\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {}\n\nfunc ExampleNew() {}\n")
	const why = " is not renamed (TestMain and examples keep their names)"
	wantScopeRefusals(t, got, []string{
		"go[0]: example.com/m/p_test.TestMain: TestMain" + why,
		"go[1]: example.com/m/p_test.ExampleNew: ExampleNew" + why,
	})
}
