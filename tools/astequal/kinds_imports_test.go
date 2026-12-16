package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// A removal, a body change and a merge may change what a test binary links as a move may: the tests that stay then run
// without, or after another, package's start-up.

// listedKindOutcome proves a map over sides holding the before and after path, source pairs, each built as the adapter
// builds a revision (listedSide).
func listedKindOutcome(t *testing.T, m *renameMap, before, after []string) renameOutcome {
	t.Helper()
	fset := token.NewFileSet()
	o, err := compareKindSides(listedSide(t, fset, before), listedSide(t, fset, after), m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// changesTestA lists a changed body of p's TestA.
func changesTestA() *renameMap {
	return &renameMap{schema: 2, changed: []changedTest{changedEntry(testAID)}}
}

// emptyTestA is TestA of package p with another body, which uses nothing.
const emptyTestA = "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif t.Name() == \"\" {\n\t\tt.Fatal()\n\t}\n}\n"

// wantsSHA1 is p's staying test, which passes only in a binary that links crypto/sha1: its init function registers the
// hash with package crypto.
const wantsSHA1 = "package p\n\nimport (\n\t\"crypto\"\n\t\"testing\"\n)\n\nfunc TestB(t *testing.T) {\n" +
	"\tif !crypto.SHA1.Available() {\n\t\tt.Fatal(\"not linked\")\n\t}\n}\n"

// usesSHA1 is TestA of package p, whose file alone links crypto/sha1.
const usesSHA1 = "package p\n\nimport (\n\t\"crypto/sha1\"\n\t\"testing\"\n)\n\nfunc TestA(t *testing.T) {\n" +
	"\tif len(sha1.New().Sum(nil)) != 20 {\n\t\tt.Fatal(\"Sum\")\n\t}\n}\n"

// Run with go test, TestB passes before the commit and fails after it.
func TestKindDroppingAPackageWithAnInitIsRefused(t *testing.T) {
	t.Parallel()
	before := []string{"p/p.go", "package p\n", "p/a_test.go", usesSHA1, "p/b_test.go", wantsSHA1}
	stays := []string{"p/p.go", "package p\n", "p/b_test.go", wantsSHA1, plantPath, "{}\n"}
	for _, c := range []struct {
		kind  string
		m     *renameMap
		after []string
	}{
		{"removal", removalMap(testAID), stays},
		{"body change", changesTestA(), append([]string{"p/a_test.go", emptyTestA}, stays...)},
	} {
		o := listedKindOutcome(t, c.m, before, c.after)
		want := "imports p: the test binary no longer imports crypto/sha1, whose start-up runs an init function; a " +
			c.kind + " may change the packages a test binary imports only when none it adds or removes has start-up work"
		if len(o.differ) > 0 || !slices.Contains(o.refused, want) {
			t.Errorf("%s: differ %q, refused %q; want refused to hold %q", c.kind, o.differ, o.refused, want)
		}
	}
}

// container/list has no start-up work, so a commit may drop it.
func TestKindDroppingAPackageWithNoStartUpWorkIsEqual(t *testing.T) {
	t.Parallel()
	const staysB = "package p\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n"
	before := []string{"p/p.go", "package p\n", "p/a_test.go", listTest("p"), "p/b_test.go", staysB}
	stays := []string{"p/p.go", "package p\n", "p/b_test.go", staysB, plantPath, "{}\n"}
	noOutcome(t, listedKindOutcome(t, removalMap(testAID), before, stays))
	noOutcome(t, listedKindOutcome(t, changesTestA(), before, append([]string{"p/a_test.go", emptyTestA}, stays...)))
}

// Run with go test, TestMode passes before the removal, where p's own test file imports z, so z's init function runs
// before p's variables, and fails after it: only p_test imports z then, and z's path sorts after p's.
func TestRemovalMakingALibraryInitialiseAfterThePackageUnderTestIsRefused(t *testing.T) {
	t.Parallel()
	wantsMode := strings.Replace(unsetMode("p"), "Mode != \"\"", "Mode != \"x\"", 1)
	both := append(libModule(zSetsMode), "p/p.go", modeProdOf("p"), "p/q_test.go", wantsMode, "p/z_test.go",
		callsZ("p_test", "TestZ"))
	refusedOnly(t, listedKindOutcome(t, removalMap(testAID), append([]string{"p/a_test.go", callsZ("p", "TestA")}, both...),
		append([]string{plantPath, "{}\n"}, both...)),
		"order p: the test binary now initialises z.example/z, whose start-up runs an init function, after "+
			"example.com/m/p, not before it; a removal may change the order a test binary initialises its packages in "+
			"only when none it reorders has start-up work")
}

// A merge drops a copy equal to the one it keeps in the same package, so each import the dropped one used stays: b_test.go
// no longer imports z, and a_test.go still does.
func TestMergeDroppingAnImportOfOneFileIsEqual(t *testing.T) {
	t.Parallel()
	both := append(libModule(zSetsMode), "p/p.go", "package p\n", "p/a_test.go",
		callsZ("p", "TestA")+"\nfunc one() int { return z.F() }\n")
	const testB = "\nfunc TestB(t *testing.T) {\n\tif CALL() != 1 {\n\t\tt.Fatal(\"F\")\n\t}\n}\n"
	m := &renameMap{schema: 2, merges: []testMerge{{keep: "p/p.one", drop: []string{"p/p.two"}}}}
	noOutcome(t, listedKindOutcome(t, m,
		append([]string{"p/b_test.go", "package p\n\nimport (\n\t\"testing\"\n\n\t\"z.example/z\"\n)\n\n" +
			"func two() int { return z.F() }\n" + strings.Replace(testB, "CALL", "two", 1)}, both...),
		append([]string{"p/b_test.go", reshapeHeader + strings.Replace(testB, "CALL", "one", 1)}, both...)))
}

// A reshape's compare holds each test package's imports, so a split that loses one differs.
func TestReshapeDroppingAnImportDiffers(t *testing.T) {
	t.Parallel()
	c := splitCase("", "")
	c.before[3] = strings.Replace(c.before[3], "import \"testing\"\n", "import (\n\t_ \"os\"\n\t\"testing\"\n)\n", 1)
	wantReshapeExit(t, c.run(t), 1, "p [test]: import \"os\" as _ differs")
}
