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

const tinyModule = "module example.com/m\n\ngo 1.27\n"

// tinyModuleFiles is the module of TestLoadRevisionSideUnitsAsGoListNamesThem: the root package m and p, each with an
// in-package and an external test file, and q importing p with an in-package test file.
func tinyModuleFiles() map[string][]byte {
	return src(
		"go.mod", tinyModule,
		"m.go", "package m\n\n// M is zero.\nfunc M() int { return 0 }\n",
		"root_test.go", "package m\n\nimport \"testing\"\n\nfunc TestM(t *testing.T) { _ = M() }\n",
		"m_test.go", "package m_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m\"\n)\n\n"+
			"func TestRoot(t *testing.T) { _ = m.M() }\n",
		"p/a.go", "package p\n\n// A is one.\nfunc A() int { return 1 }\n",
		"p/a_test.go", "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { _ = A() }\n",
		"p/b_test.go", "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\n"+
			"func TestB(t *testing.T) { _ = p.A() }\n",
		"q/q.go", "package q\n\nimport \"example.com/m/p\"\n\n// Q is p.A.\nfunc Q() int { return p.A() }\n",
		"q/q_test.go", "package q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) { _ = Q() }\n",
	)
}

// worktreeCount is the number of worktrees git worktree list names for the repository at dir.
func worktreeCount(t *testing.T, dir string) int {
	t.Helper()
	return strings.Count(gitIn(t, dir, "worktree", "list", "--porcelain"), "worktree ")
}

func TestLoadRevisionSideUnitsAsGoListNamesThem(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, tinyModuleFiles())
	rev := headOf(t, dir)
	fset := token.NewFileSet()
	s, _, cleanup, err := newProver().loadRevisionSide(dir, rev, fset)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	// go list -test names a package p, its in-package test variant "p [p.test]" compiling p's files and its
	// _test.go files of package p, and its external test package "p_test [p.test]" importing the test variant.
	// The root package's external test package is example.com/m_test: neither the module path nor below it.
	want := []unit{
		{path: "example.com/m", variant: "example.com/m", files: []string{"m.go"}},
		{path: "example.com/m", variant: "example.com/m [example.com/m.test]", files: []string{"m.go", "root_test.go"}},
		{path: "example.com/m/p", variant: "example.com/m/p", files: []string{"p/a.go"}},
		{path: "example.com/m/p", variant: "example.com/m/p [example.com/m/p.test]",
			files: []string{"p/a.go", "p/a_test.go"}},
		{path: "example.com/m/p_test", variant: "example.com/m/p_test [example.com/m/p.test]",
			files:     []string{"p/b_test.go"},
			importMap: map[string]string{"example.com/m/p": "example.com/m/p [example.com/m/p.test]"}},
		{path: "example.com/m/q", variant: "example.com/m/q", files: []string{"q/q.go"}},
		{path: "example.com/m/q", variant: "example.com/m/q [example.com/m/q.test]",
			files: []string{"q/q.go", "q/q_test.go"}},
		{path: "example.com/m_test", variant: "example.com/m_test [example.com/m.test]",
			files:     []string{"m_test.go"},
			importMap: map[string]string{"example.com/m": "example.com/m [example.com/m.test]"}},
	}
	if s.module != "example.com/m" {
		t.Errorf("module %q, want example.com/m", s.module)
	}
	if len(s.units) != len(want) {
		t.Fatalf("units %+v, want %+v", s.units, want)
	}
	for i, u := range s.units {
		w := want[i]
		if u.path != w.path || u.variant != w.variant || !slices.Equal(u.files, w.files) ||
			!maps.Equal(u.importMap, w.importMap) {
			t.Errorf("unit %d: %+v, want %+v", i, u, w)
		}
	}
	wantFiles := []string{"m.go", "m_test.go", "p/a.go", "p/a_test.go", "p/b_test.go", "q/q.go", "q/q_test.go",
		"root_test.go"}
	if got := slices.Sorted(maps.Keys(s.files)); !slices.Equal(got, wantFiles) {
		t.Errorf("files %v, want %v", got, wantFiles)
	}
	if string(s.files["q/q.go"]) != string(tinyModuleFiles()["q/q.go"]) {
		t.Errorf("q/q.go read as %q", s.files["q/q.go"])
	}
	if _, err := checkSide(s, fset); err != nil {
		t.Fatalf("checkSide on the loaded side: %v", err)
	}
	if _, err := s.external.Import("example.com/elsewhere"); err == nil {
		t.Error("the external importer found a package go list never named")
	}
}

func TestLoadRevisionSideWorkTree(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", "package p\n\nfunc A() int { return 1 }\n"))
	edited := "package p\n\nfunc A() int { return B() }\n"
	writeFiles(t, dir, src("p/a.go", edited, "p/c.go", "package p\n\nfunc B() int { return 2 }\n"))
	s, _, cleanup, err := newProver().loadRevisionSide(dir, "", token.NewFileSet())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(s.units) != 1 || !slices.Equal(s.units[0].files, []string{"p/a.go", "p/c.go"}) {
		t.Fatalf("units %+v, want example.com/m/p with p/a.go and the untracked p/c.go", s.units)
	}
	if string(s.files["p/a.go"]) != edited {
		t.Errorf("p/a.go read as %q, want the uncommitted edit", s.files["p/a.go"])
	}
}

func TestLoadRevisionSideRemovesItsWorktree(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", "package p\n\nfunc A() int { return 1 }\n"))
	good := headOf(t, dir)
	broken := commitFiles(t, dir, src("p/a.go", "package p\nfunc {"))
	_, _, cleanup, err := newProver().loadRevisionSide(dir, good, token.NewFileSet())
	if err != nil {
		t.Fatal(err)
	}
	if n := worktreeCount(t, dir); n != 2 {
		t.Fatalf("%d worktrees while the side is loaded, want 2", n)
	}
	cleanup()
	if n := worktreeCount(t, dir); n != 1 {
		t.Errorf("%d worktrees after cleanup, want 1", n)
	}
	// The go list error proves the worktree was made; it is gone when the error returns.
	if _, _, _, err := newProver().loadRevisionSide(dir, broken, token.NewFileSet()); err == nil ||
		!strings.HasPrefix(err.Error(), "go list at "+broken+": ") {
		t.Fatalf("err %v, want go list at %s: …", err, broken)
	}
	if n := worktreeCount(t, dir); n != 1 {
		t.Errorf("%d worktrees after a go list failure, want 1", n)
	}
}

func TestLoadRevisionSideGoListFailure(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, src("go.mod", tinyModule, "p/a.go", "package p\nfunc {"))
	rev := headOf(t, dir)
	_, _, _, err := newProver().loadRevisionSide(dir, rev, token.NewFileSet())
	if err == nil {
		t.Fatal("want a go list error, got none")
	}
	prefix := "go list at " + rev + ": "
	if msg := err.Error(); !strings.HasPrefix(msg, prefix) || len(msg) == len(prefix) || strings.Contains(msg, "\n") {
		t.Errorf("err %q, want %q and go list's first stderr line", msg, prefix)
	}
	if _, _, _, err := newProver().loadRevisionSide(dir, "no-such-rev", token.NewFileSet()); err == nil ||
		!strings.HasPrefix(err.Error(), "git rev-parse --verify no-such-rev^{commit}: ") {
		t.Errorf("err %v, want git rev-parse --verify no-such-rev^{commit}: …", err)
	}
}

func TestChangedPathsBetweenRevisionsAndWorkTree(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, src(".gitignore", "*.log\n", "p/a.go", pkgHead, "p/b.go", pkgHead))
	first := headOf(t, dir)
	second := commitFiles(t, dir, src("p/c.go", pkgHead), "p/a.go")
	got, err := changedPaths(dir, first, second)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"p/a.go", "p/c.go"}; !slices.Equal(got, want) {
		t.Errorf("between revisions %v, want %v (the rename as a delete and an add)", got, want)
	}
	writeFiles(t, dir, src("p/b.go", pkgHead+"var x int\n", "p/d.go", pkgHead, "p/e.log", "ignored"))
	got, err = changedPaths(dir, second, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"p/b.go", "p/d.go"}; !slices.Equal(got, want) {
		t.Errorf("against the work tree %v, want %v (the edit and the untracked file, not the ignored one)", got, want)
	}
	if _, err := changedPaths(dir, "no-such-rev", ""); err == nil {
		t.Error("a bad revision: want an error, got none")
	}
}

// moduleExports are the compiled archives go list -export names for the module's packages at rev, loaded and left.
func moduleExports(t *testing.T, dir, rev string) map[string]string {
	t.Helper()
	tree, cleanup, err := revisionTree(dir, rev)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	entries, err := goListings(tree)[0].entries(rev)
	if err != nil {
		t.Fatal(err)
	}
	exports := map[string]string{}
	for _, e := range entries {
		if isInModule(e.ImportPath, "example.com/m") && e.Export != "" {
			exports[e.ImportPath] = e.Export
		}
	}
	return exports
}

// The go command names an archive by what it holds, its package's directory included, so a second run over a revision
// compiles nothing again only when its worktree is where the first one's was. Not parallel: it sets TMPDIR, so no
// other run takes the directories it compares.
func TestSuccessiveRunsShareWhatTheyCompile(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir := gitRepo(t, tinyModuleFiles())
	rev := headOf(t, dir)
	first, second := moduleExports(t, dir, rev), moduleExports(t, dir, rev)
	if len(first) == 0 || !maps.Equal(first, second) {
		t.Errorf("the archives of a second run\n %v\nwant the first's\n %v", second, first)
	}
}

// An interrupted run leaves its worktree registered, locked too when it was killed while git added it, and a clean-up
// of the temporary directory deletes it: the next run takes the place all the same. Not parallel: it sets TMPDIR.
func TestWorktreeTakesThePlaceOfADeletedOne(t *testing.T) {
	for _, locked := range []bool{false, true} {
		t.Setenv("TMPDIR", t.TempDir())
		dir := gitRepo(t, tinyModuleFiles())
		left, _, err := revisionTree(dir, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		if locked {
			gitIn(t, dir, "worktree", "lock", "--reason", "initializing", left)
		}
		if err := os.RemoveAll(filepath.Dir(left)); err != nil {
			t.Fatal(err)
		}
		tree, cleanup, err := revisionTree(dir, "HEAD")
		if err != nil {
			t.Errorf("locked %t: %v", locked, err)
			continue
		}
		cleanup()
		if n := worktreeCount(t, dir); tree != left || n != 1 {
			t.Errorf("locked %t: the worktree was at %s, want %s; %d worktrees are left, want the repository's", locked, tree,
				left, n)
		}
	}
}

// Two worktrees held at once, as a proof's two sides are, lie apart.
func TestWorktreesHeldAtOnceLieApart(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, tinyModuleFiles())
	var trees []string
	for range 2 {
		tree, cleanup, err := revisionTree(dir, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		trees = append(trees, tree)
	}
	if trees[0] == trees[1] {
		t.Errorf("both worktrees at %s", trees[0])
	}
	if n := worktreeCount(t, dir); n != 3 {
		t.Errorf("%d worktrees, want the repository's and the two", n)
	}
}

// The main package of a test binary is compiled once for every commit that leaves it as it is: its archive would be
// another for each if the go command stamped it with the commit, which it would also have to ask git for.
func TestGoListStampsNoPackageWithTheCommit(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, src("go.mod", tinyModule, "p/p.go", "package p\n", "p/p_test.go", emptyTest("p", "TestA")))
	archive := func() string {
		entries, err := goListings(dir)[0].entries("the fixture")
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(entries, func(e goListPackage) bool { return e.ImportPath == "example.com/m/p.test" })
		if i < 0 || entries[i].Export == "" {
			t.Fatal("go list names no archive of p's test binary")
		}
		return entries[i].Export
	}
	before := archive()
	commitFiles(t, dir, src("README", "a file go does not read\n"))
	if after := archive(); after != before {
		t.Errorf("the test binary's main package is %s at one commit and %s at the next, want one archive", before, after)
	}
}
