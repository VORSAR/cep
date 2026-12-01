package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// packageMoveMap moves io to box; fileMoveMap moves p/z.go to p/b.go.
const (
	packageMoveMap = `{"schema": 1, "commit": "refactor: io -> box", "packages": [{"from": "io", "to": "box"}]}` + "\n"
	fileMoveMap    = `{"schema": 1, "commit": "refactor: z.go -> b.go", "files": [{"from": "p/z.go", "to": "p/b.go"}]}` + "\n"
)

// filesOf maps alternating path, source pairs, with go.mod.
func filesOf(pairs []string) map[string][]byte {
	files := src(pairs...)
	files["go.mod"] = []byte(tinyModule)
	return files
}

// movedRepo commits the before pairs, then replaces them with the after pairs and the map, and returns the repository
// and the two commits.
func movedRepo(t *testing.T, before, after []string, mapBody string) (dir, from, to string) {
	t.Helper()
	dir = gitRepo(t, filesOf(before))
	from = gitIn(t, dir, "rev-parse", "HEAD")
	return dir, from, commitMove(t, dir, before, after, mapBody)
}

// commitMove commits the after pairs and the map in place of the before pairs.
func commitMove(t *testing.T, dir string, before, after []string, mapBody string) string {
	t.Helper()
	files, deleted := filesOf(after), []string(nil)
	for name := range maps.Keys(filesOf(before)) {
		if _, held := files[name]; !held {
			deleted = append(deleted, name)
		}
	}
	files[renamesMapPath] = []byte(mapBody)
	return commitFiles(t, dir, files, deleted...)
}

// wantMoveEqual checks exit 0 with the counts line ending the output.
func wantMoveEqual(t *testing.T, dir string, args ...string) {
	t.Helper()
	code, stdout, stderr := renamesIn(dir, append([]string{renamesMapPath}, args...)...)
	if code != 0 || stderr != "" || !strings.HasSuffix(stdout, "equal; 0 objects renamed (0 linked)\n") {
		t.Fatalf("astequal -renames %q: exit %d stdout %q stderr %q; want exit 0 and the counts", args, code, stdout, stderr)
	}
}

func TestRenamedPackageMovedEqual(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	dir, from, to := movedRepo(t, before, after, packageMoveMap)
	wantMoveEqual(t, dir, from, to)
	wantMoveEqual(t, dir, from) // the work tree
}

func TestRenamedPackageImporterLeftRefused(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	after = replacedIn(after, "r/r.go", "example.com/m/box", "example.com/m/io")
	dir, from, to := movedRepo(t, before, after, packageMoveMap)
	wantRenamesBroken(t, dir, "astequal: go list at "+to+": r/r.go:3:8: ", renamesMapPath, from, to)
}

func TestRenamedPackageTargetExistsRefused(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	before = append(before, "box/doc.txt", "held\n")
	dir, from, to := movedRepo(t, before, append(after, "box/doc.txt", "held\n"), packageMoveMap)
	wantRenamesExit(t, dir, 2, "astequal: packages[0]: box already exists at "+from+"\nastequal: refused\n", "",
		renamesMapPath, from, to)
}

func TestRenamesFileMovedThroughTheCommandEqual(t *testing.T) {
	t.Parallel()
	const body = "func F() int { return Old }\n"
	dir, from, to := movedRepo(t, movedFile("p/z.go", body), movedFile("p/b.go", body), fileMoveMap)
	wantMoveEqual(t, dir, from, to)
	wantMoveEqual(t, dir, from)
}

func TestRenamesMovedFileModeChangedRefused(t *testing.T) {
	t.Parallel()
	const body = "func F() int { return Old }\n"
	const refused = "astequal: p/b.go: its mode changed (100644 → 100755); a rename never changes one\nastequal: refused\n"
	before := movedFile("p/z.go", body)
	dir := gitRepo(t, filesOf(before))
	from := gitIn(t, dir, "rev-parse", "HEAD")
	old, moved := filepath.Join(dir, "p", "z.go"), filepath.Join(dir, "p", "b.go")
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, src(renamesMapPath, fileMoveMap))
	wantRenamesExit(t, dir, 2, refused, "", renamesMapPath, from) // the work tree, the moved file untracked
	gitIn(t, dir, "add", "-A")
	wantRenamesExit(t, dir, 2, refused, "", renamesMapPath, from) // the work tree, the moved file in the index
	wantRenamesExit(t, dir, 2, refused, "", renamesMapPath, from, commitFiles(t, dir, nil))
}

// TestRevisionTreeOfTheWorkTreeIsAbsolute: the command runs in ".", and go list names directories by absolute paths.
func TestRevisionTreeOfTheWorkTreeIsAbsolute(t *testing.T) {
	t.Parallel()
	tree, cleanup, err := revisionTree(".", "")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if !filepath.IsAbs(tree) {
		t.Errorf("revisionTree: %q, want an absolute path", tree)
	}
}
