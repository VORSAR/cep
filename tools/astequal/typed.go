package main

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/build"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// goListPackage is the part of one go list -json entry the adapter reads.
type goListPackage struct {
	ImportPath     string
	Name           string
	Dir            string
	GoFiles        []string
	IgnoredGoFiles []string
	Imports        []string
	ImportMap      map[string]string
	Export         string
	Deps           []string
	Module         *struct {
		Path string
		Main bool
	}
}

// loadRevisionSide loads one side at rev from the repository at repo: rev "" is the work tree at repo itself, any other
// revision a throwaway worktree the returned cleanup removes. Its units are the main module's packages and test
// variants as go list -export -deps -test names them, its files their Go files' bytes, and its external importer reads
// the export data go list built for every other package. tree is the directory that holds rev's files, where rules G
// and R run. On an error nothing is left behind and the cleanup does nothing.
func loadRevisionSide(repo, rev string, fset *token.FileSet) (s side, tree string, cleanup func(), err error) {
	tree, cleanup, err = revisionTree(repo, rev)
	if err != nil {
		return side{}, "", func() {}, err
	}
	if s, err = listRevisionSide(tree, revisionName(rev), fset); err != nil {
		cleanup()
		return side{}, "", func() {}, err
	}
	return s, tree, cleanup, nil
}

// revisionName names a revision in an error: the revision, or "the work tree" for "".
func revisionName(rev string) string {
	if rev == "" {
		return "the work tree"
	}
	return rev
}

// worktreeDir makes the temporary directory of one revision's worktree: the first of astequal-wt-0, astequal-wt-1, …
// that no other run holds. The go command keys what it compiles by the package's directory, so a run whose worktrees
// lie where an earlier one's did compiles again only what changed, where a new name each time fills the cache with
// copies. Its -trimpath would leave the directory out of the key, but it also shortens a standard package's file names
// to io/io.go and the like, which a module's own file may be called, and a file's name is how an imported object is
// told from the module's (typeCheckedSide.files).
func worktreeDir() (string, error) {
	for slot := 0; ; slot++ {
		dir := filepath.Join(os.TempDir(), "astequal-wt-"+strconv.Itoa(slot))
		if err := os.Mkdir(dir, 0o700); !errors.Is(err, fs.ErrExist) {
			return dir, err
		}
	}
}

// revisionTree is the directory holding rev's files: repo for "", else a detached worktree in a temporary directory
// (worktreeDir), which the returned cleanup removes with the directory (gate/bench/mutate.py's Worktrees).
func revisionTree(repo, rev string) (string, func(), error) {
	if rev == "" {
		tree, err := filepath.Abs(repo) // go list names its directories by absolute paths
		return tree, func() {}, err
	}
	commit, err := git(repo, "rev-parse", "--verify", rev+"^{commit}")
	if err != nil {
		return "", nil, err
	}
	tmp, err := worktreeDir()
	if err != nil {
		return "", nil, err
	}
	tree := filepath.Join(tmp, "wt")
	cleanup := func() {
		if _, err := git(repo, "worktree", "remove", "--force", tree); err != nil {
			_ = os.RemoveAll(tree)
			_, _ = git(repo, "worktree", "prune")
		}
		_ = os.RemoveAll(tmp)
	}
	hash := strings.TrimSpace(string(commit))
	// --force takes the place of a worktree an interrupted run registered there and something else deleted.
	if _, err := git(repo, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--force", "--detach", tree,
		hash); err != nil {
		cleanup()
		return "", nil, err
	}
	return tree, cleanup, nil
}

// listRevisionSide runs go list -export -deps -test -json ./... in tree and builds the side from its entries.
func listRevisionSide(tree, revName string, fset *token.FileSet) (side, error) {
	entries, err := goListEntries(tree, revName)
	if err != nil {
		return side{}, err
	}
	s := side{files: map[string][]byte{}, module: mainModulePath(entries), sources: map[string][]string{}}
	exports := map[string]string{}
	listed := &listedImporter{imports: map[string][]string{},
		ignored:   map[string][]string{},
		initTasks: sync.OnceValues(func() (map[string]string, error) { return initTasks(tree, entries) })}
	for _, e := range entries {
		listed.imports[e.ImportPath] = e.Imports
		path, _, _ := strings.Cut(e.ImportPath, " ")
		listed.ignored[path] = inDir(e.Dir, e.IgnoredGoFiles)
		if !isInModule(path, s.module) {
			exports[e.ImportPath] = e.Export
			s.sources[e.ImportPath] = inDir(e.Dir, e.GoFiles)
			continue
		}
		if e.Name == "main" && strings.HasSuffix(path, ".test") {
			continue // the synthesized test main package
		}
		u := unit{path: path, variant: e.ImportPath, importMap: e.ImportMap}
		for _, name := range e.GoFiles {
			rel, err := readUnitFile(tree, filepath.Join(e.Dir, name), s.files)
			if err != nil {
				return side{}, err
			}
			u.files = append(u.files, rel)
		}
		s.units = append(s.units, u)
	}
	slices.SortFunc(s.units, func(a, b unit) int { return strings.Compare(a.variant, b.variant) })
	s.binaryDeps = testBinaryDeps(entries, s.module)
	listed.gc = importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if exports[path] == "" {
			return nil, fmt.Errorf("no export data for %s at %s", path, revName)
		}
		return os.Open(exports[path])
	})
	s.external = listed
	return s, nil
}

// inDir are the paths of the named files of dir.
func inDir(dir string, names []string) []string {
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, filepath.Join(dir, name))
	}
	return paths
}

// listedImporter imports packages from the export data go list built for one revision, and reads from the same archives
// the order in which each test binary initialises its packages.
type listedImporter struct {
	gc      types.Importer
	imports map[string][]string // the packages each listed package imports, both by go list's ImportPath
	// initTasks are the listed packages' init tasks (the function of that name), read once, when first asked for
	initTasks func() (map[string]string, error)
	ignored   map[string][]string // the Go files each package's listed build leaves out, by import path
}

// Import is the package at an import path already resolved, as a module unit's importer asks for it.
func (l *listedImporter) Import(path string) (*types.Package, error) { return l.gc.Import(path) }

// cgoFiles are the names of the files of package pkg, its test files left out, that only a build with cgo compiles. go
// list runs without cgo, so it names them among the files it ignores, beside those no build here compiles. A file
// that cannot be judged counts.
func (l *listedImporter) cgoFiles(pkg string) []string {
	withCgo := build.Default
	withCgo.CgoEnabled = true
	var files []string
	for _, file := range l.ignored[pkg] {
		dir, name := filepath.Split(file)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if built, err := withCgo.MatchFile(dir, name); built || err != nil {
			files = append(files, name)
		}
	}
	return files
}

// initOrder is the order in which the test binary of the module package pkg initialises its packages, by import path,
// its generated main package, always last, left out. It is the linker's: of the packages that have an init task, as
// the compiled archives name them, the runtime's own first (the program runs them before any other), then the test
// main's (schedule). A package the compiler found nothing to run for has no task and no place in the order.
func (l *listedImporter) initOrder(pkg string) ([]string, error) {
	tasks, err := l.initTasks()
	if err != nil {
		return nil, err
	}
	var order []string
	for _, listed := range slices.Concat(l.schedule("runtime", tasks), l.schedule(pkg+".test", tasks)) {
		if path, _, _ := strings.Cut(listed, " "); path != pkg+".test" && !slices.Contains(order, path) {
			order = append(order, path)
		}
	}
	return order, nil
}

// schedule is the order in which the packages root imports, directly or not, run their init tasks, root last: each
// time the task first by symbol name of those whose package's imports have all run theirs. cmd/link orders the tasks
// so (inittasks), from the dependencies cmd/compile records for each import that has a task.
func (l *listedImporter) schedule(root string, tasks map[string]string) []string {
	waits, importers := l.taskImports(root, tasks)
	order := make([]string, 0, len(waits))
	for len(waits) > 0 {
		next := ""
		for pkg, n := range waits {
			if n == 0 && (next == "" || tasks[pkg] < tasks[next]) {
				next = pkg
			}
		}
		delete(waits, next)
		order = append(order, next)
		for _, pkg := range importers[next] {
			waits[pkg]--
		}
	}
	return order
}

// taskImports are, of root and every package it imports, directly or not, that has an init task, how many imports
// with a task each has, and the packages that import each.
func (l *listedImporter) taskImports(root string, tasks map[string]string) (
	waits map[string]int, importers map[string][]string) {
	waits, importers = map[string]int{root: 0}, map[string][]string{}
	for queue := []string{root}; len(queue) > 0; queue = queue[1:] {
		for _, im := range l.imports[queue[0]] {
			if tasks[im] == "" {
				continue
			}
			if _, found := waits[im]; !found {
				waits[im] = 0
				queue = append(queue, im)
			}
			waits[queue[0]]++
			importers[im] = append(importers[im], queue[0])
		}
	}
	return waits, importers
}

// initTasks maps each listed package, by go list's ImportPath, to the symbol of its init task: the record the compiler
// writes in the package's archive when it has variables to set or init functions to run at start-up, or imports a
// package that has one. go tool nm lists each archive's symbols; a package with no task has no entry.
func initTasks(tree string, entries []goListPackage) (map[string]string, error) {
	args := []string{"tool", "nm", "-sort", "none"}
	for _, e := range entries {
		if e.Export != "" {
			args = append(args, e.Export)
		}
	}
	out, err := goOutput(tree, args...)
	if err != nil {
		return nil, fmt.Errorf("go tool nm: %w", err)
	}
	symbols := map[string]string{} // archive → its package's init task
	for line := range bytes.Lines(out) {
		// "<archive>:\t<address> <code> <symbol>", "(_go_.o)" after the archive of a package with assembly; a symbol
		// the archive only refers to, as an imported package's task, has no address.
		file, symbol, _ := strings.Cut(string(line), ":\t")
		if f := strings.Fields(symbol); len(f) == 3 && strings.HasSuffix(f[2], "..inittask") {
			symbols[strings.TrimSuffix(file, "(_go_.o)")] = f[2]
		}
	}
	tasks := map[string]string{}
	for _, e := range entries {
		if symbols[e.Export] != "" {
			tasks[e.ImportPath] = symbols[e.Export]
		}
	}
	if tasks["runtime"] == "" { // the compiler gives runtime one always
		return nil, errors.New("go tool nm: no init task read from the packages' archives")
	}
	return tasks, nil
}

// testBinaryDeps are the packages each module directory's test binary links, by the directory's module-relative path
// ("." for the module's root): the import paths, variant suffixes dropped, of the Deps go list gives the synthesized
// test main package <p>.test. A directory with no test file has no test binary and no entry.
func testBinaryDeps(entries []goListPackage, module string) map[string]map[string]bool {
	binaries := map[string]map[string]bool{}
	for _, e := range entries {
		path, _, _ := strings.Cut(e.ImportPath, " ")
		pkg, isTest := strings.CutSuffix(path, ".test")
		if e.Name != "main" || !isTest || !isInModule(pkg, module) {
			continue
		}
		dir := "."
		if pkg != module {
			dir = strings.TrimPrefix(pkg, module+"/")
		}
		deps := map[string]bool{}
		for _, d := range e.Deps {
			dep, _, _ := strings.Cut(d, " ")
			deps[dep] = true
		}
		binaries[dir] = deps
	}
	return binaries
}

// mainModulePath is the main module's path, from the first entry go list names in it.
func mainModulePath(entries []goListPackage) string {
	for _, e := range entries {
		if e.Module != nil && e.Module.Main {
			return e.Module.Path
		}
	}
	return ""
}

// readUnitFile records the file at an absolute path under tree in files by its repo-relative path, reading it once,
// and returns that path.
func readUnitFile(tree, abs string, files map[string][]byte) (string, error) {
	rel, err := filepath.Rel(tree, abs)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if _, ok := files[rel]; !ok {
		if files[rel], err = os.ReadFile(abs); err != nil {
			return "", err
		}
	}
	return rel, nil
}

// isInModule reports whether an import path is the module's, the root package's external test package
// (<module>_test), or below the module.
func isInModule(path, module string) bool {
	return module != "" && (path == module || path == module+"_test" || strings.HasPrefix(path, module+"/"))
}

// goOutput is the standard output of a go command run in tree under the gate's Go environment (gate/runner/env.py's
// PINNED) over the process's; PWD makes go list's Dir name tree. Its error is the command's first stderr line.
func goOutput(tree string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = tree
	cmd.Env = append(cmd.Environ(), "PWD="+tree,
		"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, errors.New(cmp.Or(first, err.Error()))
	}
	return stdout, nil
}

// goListEntries runs go list -export -deps -test -json ./... in tree and decodes its stream of entries. A failure is
// "go list at <rev>: <its first stderr line>".
func goListEntries(tree, revName string) ([]goListPackage, error) {
	stdout, err := goOutput(tree, "list", "-export", "-deps", "-test", "-json", "./...")
	if err != nil {
		return nil, fmt.Errorf("go list at %s: %w", revName, err)
	}
	var entries []goListPackage
	dec := jsontext.NewDecoder(bytes.NewReader(stdout))
	for {
		var e goListPackage
		if err := json.UnmarshalDecode(dec, &e); err != nil {
			if errors.Is(err, io.EOF) {
				return entries, nil
			}
			return nil, fmt.Errorf("go list at %s: %w", revName, err)
		}
		entries = append(entries, e)
	}
}

// changedPaths are the repo-relative paths git diff names between before and after with renames off, sorted and unique;
// after "" is the work tree, whose untracked files that are not ignored count too.
func changedPaths(repo, before, after string) ([]string, error) {
	diff := []string{"diff", "--name-only", "--no-renames", "-z", before}
	if after != "" {
		diff = append(diff, after)
	}
	paths, err := gitPaths(repo, diff...)
	if err != nil {
		return nil, err
	}
	if after == "" {
		untracked, err := gitPaths(repo, "ls-files", "-z", "--others", "--exclude-standard")
		if err != nil {
			return nil, err
		}
		paths = append(paths, untracked...)
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}
