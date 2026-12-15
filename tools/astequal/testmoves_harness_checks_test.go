package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// goleakMain is a TestMain file of package pkg that runs the tests under goleak.
func goleakMain(pkg string) string {
	return "package " + pkg + "\n\nimport (\n\t\"testing\"\n\n\t\"go.uber.org/goleak\"\n)\n\n" +
		"func TestMain(m *testing.M) {\n\tgoleak.VerifyTestMain(m)\n}\n"
}

// harnessMoveSides are TestA (testA, package p_test) moved from p to q (qFile after), helper copied, p's other test
// file behind after, and both's path, source pairs at both sides.
func harnessMoveSides(t *testing.T, testA, qFile, behind string, both ...string) (bc, ac *typeCheckedSide, b, a side) {
	t.Helper()
	fset := token.NewFileSet()
	b = module(t, fset, slices.Concat([]string{"p/p.go", moveProd, "p/a_test.go", testA +
		"\nfunc TestB(t *testing.T) { _ = helper() }\n"}, both)...)
	a = module(t, fset, slices.Concat([]string{"p/p.go", moveProd, "p/a_test.go", behind, "q/a_test.go", qFile},
		both)...)
	b.changed = []string{"p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	var err error
	if bc, err = checkSide(b, fset); err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	if ac, err = checkSide(a, fset); err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	return bc, ac, b, a
}

// harnessLinesOf proves the plain TestA move over the sides and returns its harness lines of each kind.
func harnessLinesOf(t *testing.T, bc, ac *typeCheckedSide, b, a side, copies ...pathMove) (printed, differ,
	refused []string) {
	t.Helper()
	_, printed, differ, refused = proveTestMoves(bc, ac, b, a, testAMove(nil, copies...))
	isHarness := func(s string) bool { return !strings.HasPrefix(s, "harness") }
	return slices.DeleteFunc(printed, isHarness), slices.DeleteFunc(differ, isHarness),
		slices.DeleteFunc(refused, isHarness)
}

func TestMoveIntoABinaryWithoutGoleakListsTheHarness(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"p/main_test.go", goleakMain("p_test"))
	_, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy)
	want := []string{"harness p -> q: testmain: before goleak.VerifyTestMain(m); after absent"}
	if !slices.Equal(differ, want) {
		t.Fatalf("differ %q, want %q", differ, want)
	}
}

func TestMoveIntoABinaryThatAddsGoleakIsAllowed(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"q/main_test.go", goleakMain("q_test"))
	printed, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy)
	if want := []string{"harness p -> q: adds goleak's VerifyTestMain (stricter)"}; !slices.Equal(printed, want) ||
		len(differ) > 0 {
		t.Fatalf("printed %q, differ %q; want printed %q", printed, differ, want)
	}
}

func TestHarnessKeysArePackageRelative(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"p/main_test.go", goleakMain("p_test"), "q/main_test.go", goleakMain("q_test"))
	if printed, differ, refused := harnessLinesOf(t, bc, ac, b, a, helperCopy); len(printed)+len(differ)+
		len(refused) > 0 {
		t.Fatalf("printed %q, differ %q, refused %q; want no harness line", printed, differ, refused)
	}
}

// flagFile is a test file of package pkg registering the flag update with default def.
func flagFile(pkg, name, def string) string {
	return "package " + pkg + "\n\nimport \"flag\"\n\nvar " + name + " = flag.Bool(\"update\", " + def +
		", \"rewrite the goldens\")\n"
}

func TestMoveOutOfABinaryWithAnUnreadFlagIsEqual(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"p/flag_test.go", flagFile("p_test", "update", "false"))
	if printed, differ, refused := harnessLinesOf(t, bc, ac, b, a, helperCopy); len(printed)+len(differ)+
		len(refused) > 0 {
		t.Fatalf("printed %q, differ %q, refused %q; want no harness line", printed, differ, refused)
	}
}

// readsUpdate is extTest's TestA reading *update in package pkg.
func readsUpdate(pkg string) string {
	return strings.Replace(moveTestFile(pkg, "1"), "\tif helper() != 1 {", "\t_ = *update\n\tif helper() != 1 {", 1)
}

var updateCopy = pathMove{from: "p/p_test.update", to: "q/q_test.update"}

// updateMoved is TestA reading *update moved into q_test with update copied there with default def.
func updateMoved(def string) string {
	return strings.Replace(readsUpdate("q_test"), "import (\n\t\"testing\"", "import (\n\t\"flag\"\n\t\"testing\"", 1) +
		"\nvar update = flag.Bool(\"update\", " + def + ", \"rewrite the goldens\")\n"
}

// updateBehind is p's test file after the move: TestB still reads helper and *update.
var updateBehind = strings.Replace(stayBehindFile, "_ = helper()", "_ = helper(); _ = *update", 1)

func TestMoveOfATestReadingACopiedFlagWithAnotherDefaultDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, readsUpdate("p_test"), updateMoved("true"), updateBehind,
		"p/flag_test.go", flagFile("p_test", "update", "false"))
	_, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy, updateCopy)
	want := []string{`harness p -> q: flag update: before flag.Bool("update", false, "rewrite the goldens"); ` +
		`after flag.Bool("update", true, "rewrite the goldens")`}
	if !slices.Equal(differ, want) {
		t.Fatalf("differ %q, want %q", differ, want)
	}
}

func TestMoveRegisteringAFlagTwiceIsRefused(t *testing.T) {
	t.Parallel()
	for _, register := range []string{`flag.Bool("update", false`, `flag.CommandLine.Bool("update", false`,
		`flag.Uint64("update", 1`} {
		with := func(src string) string { return strings.Replace(src, `flag.Bool("update", false`, register, 1) }
		bc, ac, b, a := harnessMoveSides(t, readsUpdate("p_test"), with(updateMoved("false")), updateBehind,
			"p/flag_test.go", with(flagFile("p_test", "update", "false")),
			"q/flag_test.go", with(flagFile("q_test", "upd", "false")))
		_, _, refused := harnessLinesOf(t, bc, ac, b, a, helperCopy, updateCopy)
		if want := []string{"harness q: flag update is registered twice after the move"}; !slices.Equal(refused, want) {
			t.Errorf("%s: refused %q, want %q", register, refused, want)
		}
	}
}
