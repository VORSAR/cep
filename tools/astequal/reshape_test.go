package main

import (
	"go/token"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
)

// The reshape cases move package p's declarations between its _test.go files. The expected lines are written by hand
// from the rename map's rule 21 and the reshape proof's steps: a declaration is named by its kind and symbolic key, a
// file by its base name, a build by its file context.

const (
	reshapeProduction = "package p\n\nfunc One() int { return 1 }\n"
	reshapeHelperAndA = `
func helper() int { return One() }

func TestA(t *testing.T) {
	if helper() != 1 {
		t.Fatal("helper")
	}
}
`
	reshapeB      = "\nfunc TestB(t *testing.T) {}\n"
	reshapeHeader = "package p\n\nimport \"testing\"\n"
	reshapeKeyA   = "example.com/m/p.TestA"
	reshapeKeyB   = "example.com/m/p.TestB"
)

// reshapeFile is a _test.go file of package p: the header, then the bodies.
func reshapeFile(bodies ...string) string {
	return reshapeHeader + strings.Join(bodies, "")
}

// reshapeCase is one case: the entry and both sides as module's path, source pairs.
type reshapeCase struct {
	entry         testReshape
	before, after []string
	// changedBefore and changedAfter, when set, are the sides' changed lists; else every file of a side is changed.
	changedBefore, changedAfter []string
}

// reshapeRun is one case's sides, type-checked, and proveReshapes' results.
type reshapeRun struct {
	entry                    testReshape
	fset                     *token.FileSet
	before, after            side
	bc, ac                   *typeCheckedSide
	accounted, orderSkip     map[string]bool
	printed, differ, refused []string
}

// reshapeSide is module's side with the files go ignores (a base name starting _ or .) taken out of every unit, as go
// list leaves them out; they stay files of the side.
func reshapeSide(t *testing.T, fset *token.FileSet, changed []string, pairs ...string) side {
	t.Helper()
	s := module(t, fset, pairs...)
	for i := range s.units {
		s.units[i].files = slices.DeleteFunc(s.units[i].files, func(name string) bool {
			base := path.Base(name)
			return strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".")
		})
	}
	if changed != nil {
		s.changed = changed
	}
	return s
}

// run type-checks both sides on one file set and proves the case's entry.
func (c reshapeCase) run(t *testing.T) reshapeRun {
	t.Helper()
	fset := token.NewFileSet()
	r := reshapeRun{
		entry:  c.entry,
		fset:   fset,
		before: reshapeSide(t, fset, c.changedBefore, c.before...),
		after:  reshapeSide(t, fset, c.changedAfter, c.after...),
	}
	var err error
	if r.bc, err = checkSide(r.before, fset); err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	if r.ac, err = checkSide(r.after, fset); err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	r.accounted, r.orderSkip, r.printed, r.differ, r.refused = proveReshapes(r.bc, r.ac, []testReshape{c.entry},
		map[string]string{})
	return r
}

// verdict applies the run's results as the rename path does with a reshape: the accounted paths taken out of cloned
// changed lists before the other files are judged (so an unlisted added or deleted file is refused as unpaired), the
// directories of every changed .go file compared, and the run order judged without skip. It returns the exit class
// and the lines of that class.
func (r reshapeRun) verdict(skip map[string]bool) (exit int, lines []string) {
	others := judgeKindOtherFiles(r.before, r.after, &renameMap{schema: 2}, r.accounted)
	differ, orders := compareUnderExemptions(r.bc, r.ac, r.before, r.after,
		exemptions{accounted: r.accounted, orderSkip: skip})
	refused := slices.Concat(r.refused, others.refused)
	differ = slices.Concat(r.differ, others.differ, differ)
	if len(differ) == 0 {
		refused = append(refused, orders...)
	}
	switch {
	case len(refused) > 0:
		return 2, refused
	case len(differ) > 0:
		return 1, differ
	}
	return 0, nil
}

// wantSet fails unless got holds exactly want.
func wantReshapeSet(t *testing.T, what string, got map[string]bool, want ...string) {
	t.Helper()
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, slices.Sorted(slices.Values(want))) {
		t.Errorf("%s %q, want %q", what, keys, want)
	}
}

// wantLines fails unless got equals want, both read in order.
func wantReshapeLines(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s %q, want %q", what, got, want)
	}
}

// renamePathVerdict runs the rename path over the run's sides under a schema-2 map holding the run's entry alone, and
// returns its exit class and the lines of that class.
func (r reshapeRun) renamePathVerdict(t *testing.T) (exit int, lines []string) {
	t.Helper()
	v, err := compareRenamed(r.before, r.after, &renameMap{schema: 2, reshapes: []testReshape{r.entry}}, r.fset)
	if err != nil {
		t.Fatalf("compareRenamed: %v", err)
	}
	if exit = renamedExit(v); exit == 2 {
		return exit, v.refused
	}
	return exit, v.differ
}

// wantExit fails unless the rename path's verdict over the run's sides has exit exit and its lines hold every line of
// want.
func wantReshapeExit(t *testing.T, r reshapeRun, exit int, want ...string) {
	t.Helper()
	got, lines := r.renamePathVerdict(t)
	if got != exit {
		t.Fatalf("exit %d with %q, want %d", got, lines, exit)
	}
	for _, w := range want {
		if !slices.Contains(lines, w) {
			t.Errorf("lines %q lack %q", lines, w)
		}
	}
}

// splitCase splits s_test.go (helper, TestA, TestB and extra) into a_test.go (helper and TestA) and b_test.go (TestB and
// bExtra).
func splitCase(extra, bExtra string) reshapeCase {
	return reshapeCase{
		entry:  testReshape{dir: "p", from: []string{"s_test.go"}, to: []string{"a_test.go", "b_test.go"}},
		before: []string{"p/p.go", reshapeProduction, "p/s_test.go", reshapeFile(reshapeHelperAndA, reshapeB, extra)},
		after: []string{"p/p.go", reshapeProduction, "p/a_test.go", reshapeFile(reshapeHelperAndA),
			"p/b_test.go", reshapeFile(reshapeB, bExtra)},
	}
}

func TestReshapeSplittingAFileIsEqual(t *testing.T) {
	t.Parallel()
	r := splitCase("", "").run(t)
	wantReshapeSet(t, "accounted", r.accounted, "p/s_test.go", "p/a_test.go", "p/b_test.go")
	wantReshapeSet(t, "orderSkip", r.orderSkip, reshapeKeyA, reshapeKeyB)
	wantReshapeLines(t, "printed", r.printed,
		"reshapes[0]: example.com/m/p.TestA moved s_test.go -> a_test.go; the run order skips it",
		"reshapes[0]: example.com/m/p.TestB moved s_test.go -> b_test.go; the run order skips it")
	wantReshapeLines(t, "differ", r.differ)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 0)
}

func TestReshapeMergingFilesIsEqual(t *testing.T) {
	t.Parallel()
	r := reshapeCase{
		entry: testReshape{dir: "p", from: []string{"a_test.go", "b_test.go"}, to: []string{"all_test.go"}},
		before: []string{"p/p.go", reshapeProduction, "p/a_test.go", reshapeFile(reshapeHelperAndA),
			"p/b_test.go", reshapeFile(reshapeB)},
		after: []string{"p/p.go", reshapeProduction, "p/all_test.go", reshapeFile(reshapeHelperAndA, reshapeB)},
	}.run(t)
	wantReshapeSet(t, "accounted", r.accounted, "p/a_test.go", "p/b_test.go", "p/all_test.go")
	wantReshapeSet(t, "orderSkip", r.orderSkip, reshapeKeyA, reshapeKeyB)
	wantReshapeLines(t, "printed", r.printed,
		"reshapes[0]: example.com/m/p.TestA moved a_test.go -> all_test.go; the run order skips it",
		"reshapes[0]: example.com/m/p.TestB moved b_test.go -> all_test.go; the run order skips it")
	wantReshapeLines(t, "differ", r.differ)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 0)
}

func TestReshapeLosingADeclarationDiffers(t *testing.T) {
	t.Parallel()
	r := splitCase("\nfunc spare() int { return 2 }\n", "").run(t)
	const lost = "reshapes[0]: func example.com/m/p.spare is in s_test.go before and in no file of the entry after"
	wantReshapeLines(t, "differ", r.differ, lost)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 1, lost, "p [test]: func example.com/m/p.spare differs")
}

func TestReshapeChangingABuildConstraintDiffers(t *testing.T) {
	t.Parallel()
	c := splitCase("", "")
	c.after[len(c.after)-1] = "//go:build linux\n\n" + reshapeFile(reshapeB)
	r := c.run(t)
	const build = `reshapes[0]: func example.com/m/p.TestB: build p [test] before; p [test build="linux"] after`
	wantReshapeLines(t, "differ", r.differ, build)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 1, build)
}

// harnessCase moves decl, a harness declaration, from s_test.go into b_test.go; header is both files' header.
func harnessCase(header, decl string) reshapeCase {
	c := splitCase("", "")
	c.before[3] = header + reshapeHelperAndA + reshapeB + decl
	c.after[5] = header + reshapeB + decl
	return c
}

func TestReshapeMovingTestMainIsRefused(t *testing.T) {
	t.Parallel()
	r := harnessCase(reshapeHeader, "\nfunc TestMain(m *testing.M) { m.Run() }\n").run(t)
	const moved = "reshapes[0]: TestMain is harness; a reshape does not move it"
	wantReshapeLines(t, "refused", r.refused, moved)
	wantReshapeExit(t, r, 2, moved)
}

func TestReshapeMovingAnInitIsRefused(t *testing.T) {
	t.Parallel()
	r := harnessCase(reshapeHeader, "\nfunc init() { _ = One() }\n").run(t)
	const moved = "reshapes[0]: init is harness; a reshape does not move it"
	wantReshapeLines(t, "refused", r.refused, moved)
	wantReshapeExit(t, r, 2, moved)
}

func TestReshapeMovingAFlagVariableIsRefused(t *testing.T) {
	t.Parallel()
	header := "package p\n\nimport (\n\t\"flag\"\n\t\"testing\"\n)\n"
	r := harnessCase(header, "\nvar update = flag.Bool(\"update\", false, \"rewrite the goldens\")\n").run(t)
	const moved = "reshapes[0]: update is harness; a reshape does not move it"
	wantReshapeLines(t, "refused", r.refused, moved)
	wantReshapeExit(t, r, 2, moved)
}

func TestReshapeLeavingAnUnlistedNewFileIsRefusedAsUnpaired(t *testing.T) {
	t.Parallel()
	c := splitCase("", "")
	c.entry.to = []string{"a_test.go"}
	c.after[4] = "p/c_test.go"
	r := c.run(t)
	wantReshapeSet(t, "accounted", r.accounted, "p/s_test.go", "p/a_test.go")
	wantReshapeLines(t, "differ", r.differ,
		"reshapes[0]: func example.com/m/p.TestB is in s_test.go before and in no file of the entry after")
	wantReshapeExit(t, r, 2, "p/c_test.go is added or deleted and no files or packages entry pairs it")
}

func TestReshapeSkipsMovedFunctionsInTheOrder(t *testing.T) {
	t.Parallel()
	const testC = "\nfunc TestC(t *testing.T) {}\n"
	c := reshapeCase{
		entry: testReshape{dir: "p", from: []string{"a_test.go"}, to: []string{"a_test.go", "d_test.go"}},
		before: []string{"p/p.go", reshapeProduction, "p/a_test.go", reshapeFile(reshapeHelperAndA, reshapeB),
			"p/c_test.go", reshapeFile(testC)},
		after: []string{"p/p.go", reshapeProduction, "p/a_test.go", reshapeFile(reshapeHelperAndA),
			"p/c_test.go", reshapeFile(testC), "p/d_test.go", reshapeFile(reshapeB)},
	}
	r := c.run(t)
	wantReshapeSet(t, "accounted", r.accounted, "p/d_test.go")
	wantReshapeSet(t, "orderSkip", r.orderSkip, reshapeKeyB)
	wantReshapeLines(t, "printed", r.printed,
		"reshapes[0]: example.com/m/p.TestB moved a_test.go -> d_test.go; the run order skips it")
	wantReshapeLines(t, "differ", r.differ)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 0)
	// The witness that the skip decides: the same sides judged with no skip refuse the order A, C, B against A, B, C.
	if exit, lines := c.run(t).verdict(nil); exit != 2 ||
		!slices.Equal(lines, []string{"package example.com/m/p: Test function order differs"}) {
		t.Fatalf("with no skip: exit %d with %q, want the test order refused", exit, lines)
	}
}

func TestReshapeChangingAMovedBodyDiffers(t *testing.T) {
	t.Parallel()
	c := splitCase("", "")
	c.after[5] = reshapeFile("\nfunc TestB(t *testing.T) { t.Log(\"moved\") }\n")
	r := c.run(t)
	wantReshapeLines(t, "differ", r.differ)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 1, "p [test]: func example.com/m/p.TestB differs")
}

func TestReshapeOfAWholeFileChangingAMovedBodyDiffers(t *testing.T) {
	t.Parallel()
	r := reshapeCase{
		entry:  testReshape{dir: "p", from: []string{"s_test.go"}, to: []string{"t_test.go"}},
		before: []string{"p/p.go", reshapeProduction, "p/s_test.go", reshapeFile(reshapeHelperAndA, reshapeB)},
		after: []string{"p/p.go", reshapeProduction, "p/t_test.go",
			reshapeFile(reshapeHelperAndA, "\nfunc TestB(t *testing.T) { t.Log(\"moved\") }\n")},
		changedBefore: []string{"p/s_test.go"},
		changedAfter:  []string{"p/t_test.go"},
	}.run(t)
	wantReshapeSet(t, "accounted", r.accounted, "p/s_test.go", "p/t_test.go")
	wantReshapeLines(t, "differ", r.differ)
	wantReshapeExit(t, r, 1, "p [test]: func example.com/m/p.TestB differs")
}

func TestReshapeOntoAFileGoIgnoresIsRefused(t *testing.T) {
	t.Parallel()
	c := splitCase("", "")
	c.entry.to = []string{"a_test.go", "_x_test.go"}
	c.after[4] = "p/_x_test.go"
	r := c.run(t)
	wantReshapeSet(t, "accounted", r.accounted, "p/s_test.go", "p/a_test.go")
	wantReshapeLines(t, "differ", r.differ,
		"reshapes[0]: func example.com/m/p.TestB is in s_test.go before and in no file of the entry after")
	wantReshapeExit(t, r, 2, "p/_x_test.go is added or deleted, and go does not build it here: go ignores a name that "+
		"starts with _; the proof cannot compare it")
}

func TestReshapeFollowsADeclarationTheMapAlsoRenames(t *testing.T) {
	t.Parallel()
	c := splitCase("", "")
	c.after[3] = reshapeFile(strings.ReplaceAll(reshapeHelperAndA, "helper()", "assist()"))
	fset := token.NewFileSet()
	before, after := reshapeSide(t, fset, nil, c.before...), reshapeSide(t, fset, nil, c.after...)
	bc, err := checkSide(before, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(after, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	m := &renameMap{goNames: []goRename{{pkg: pkgP, object: "helper", path: parseObjectPath("helper"), to: "assist"}}}
	targets, refused := bc.resolveTargets(m)
	if len(refused) > 0 {
		t.Fatalf("resolveTargets: %q", refused)
	}
	entries := []testReshape{c.entry}
	_, _, _, differ, _ := proveReshapes(bc, ac, entries, newSpellings(targets, m))
	wantReshapeLines(t, "differ under the rename", differ)
	// The witness that the spellings decide: read with none, the renamed helper is lost and a new one appears.
	_, _, _, differ, _ = proveReshapes(bc, ac, entries, map[string]string{})
	wantReshapeLines(t, "differ with no spellings", differ,
		"reshapes[0]: func example.com/m/p.helper is in s_test.go before and in no file of the entry after",
		"reshapes[0]: func example.com/m/p.assist is in a_test.go after and in no file of the entry before")
}

func TestReshapeAcrossPackageClausesDiffers(t *testing.T) {
	t.Parallel()
	c := splitCase("\nfunc spare() int { return 2 }\n", "")
	c.entry.to = append(c.entry.to, "x_test.go")
	c.after = append(c.after, "p/x_test.go", "package p_test\n\nfunc spare() int { return 2 }\n")
	r := c.run(t)
	wantReshapeLines(t, "differ", r.differ,
		"reshapes[0]: func example.com/m/p.spare is in s_test.go before and in no file of the entry after",
		"reshapes[0]: func example.com/m/p_test.spare is in x_test.go after and in no file of the entry before")
	wantReshapeSet(t, "accounted", r.accounted, "p/s_test.go", "p/a_test.go", "p/b_test.go", "p/x_test.go")
}

func TestReshapeMovingABlankVarIsRefusedAndATypeWithItsMethodsIsEqual(t *testing.T) {
	t.Parallel()
	const fake = "\ntype fake struct{ n int }\n\nfunc (f fake) Write() int { return f.n }\n\nconst ten, eleven = 10, 11\n"
	r := splitCase(fake, fake).run(t)
	wantReshapeLines(t, "differ", r.differ)
	wantReshapeLines(t, "refused", r.refused)
	wantReshapeExit(t, r, 0)
	blank := harnessCase(reshapeHeader, "\nvar _ = One()\n").run(t)
	const moved = "reshapes[0]: var _ is harness; a reshape does not move it"
	wantReshapeLines(t, "refused", blank.refused, moved)
	wantReshapeExit(t, blank, 2, moved)
	if a, s, p, d, f := proveReshapes(r.bc, r.ac, nil, nil); len(a)+len(s)+len(p)+len(d)+len(f) > 0 {
		t.Fatalf("no entries: %v %v %q %q %q, want nothing", a, s, p, d, f)
	}
}
