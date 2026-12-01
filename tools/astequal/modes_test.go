package main

import (
	"os"
	"path/filepath"
	"testing"
)

// modeChangedRepo commits renamesBase with tool.sh (100644), lets change alter the work tree, writes the rename, and
// returns the repository and the first commit; the rename is not committed.
func modeChangedRepo(t *testing.T, change func(tool string) error) (dir, before string) {
	t.Helper()
	files := renamesBase()
	files["tool.sh"] = []byte("exit 0\n")
	dir = gitRepo(t, files)
	if err := change(filepath.Join(dir, "tool.sh")); err != nil {
		t.Fatal(err)
	}
	before = gitIn(t, dir, "rev-parse", "HEAD")
	writeFiles(t, dir, renamesRenamed("<"))
	return dir, before
}

func executable(tool string) error { return os.Chmod(tool, 0o755) }

func TestRenamesExecutableBitAddedRefused(t *testing.T) {
	t.Parallel()
	dir, before := modeChangedRepo(t, executable)
	const refused = "astequal: tool.sh: its mode changed (100644 → 100755); a rename never changes one\n" +
		"astequal: refused\n"
	wantRenamesExit(t, dir, 2, refused, "", renamesMapPath, before) // the work tree
	wantRenamesExit(t, dir, 2, refused, "", renamesMapPath, before, commitFiles(t, dir, nil))
}

func TestRenamesExecutableBitOfARenamedGoFileRefused(t *testing.T) {
	t.Parallel()
	dir, before := modeChangedRepo(t, func(tool string) error {
		return executable(filepath.Join(filepath.Dir(tool), "p", "a.go"))
	})
	wantRenamesExit(t, dir, 2, "astequal: p/a.go: its mode changed (100644 → 100755); a rename never changes one\n"+
		"astequal: refused\n", "", renamesMapPath, before, commitFiles(t, dir, nil))
}

func TestRenamesFileMadeSymbolicLinkRefused(t *testing.T) {
	t.Parallel()
	dir, before := modeChangedRepo(t, func(tool string) error {
		if err := os.Remove(tool); err != nil {
			return err
		}
		return os.Symlink("go.mod", tool)
	})
	wantRenamesExit(t, dir, 2, "astequal: tool.sh: its mode changed (100644 → 120000); a rename never changes one\n"+
		"astequal: refused\n", "", renamesMapPath, before, commitFiles(t, dir, nil))
}

// TestRenamesDeletedOrAddedFileKeepsItsRefusal: a file on one side only has no mode to change.
func TestRenamesDeletedOrAddedFileKeepsItsRefusal(t *testing.T) {
	t.Parallel()
	dir, before := modeChangedRepo(t, func(tool string) error { return os.Rename(tool, tool+".new") })
	wantRenamesExit(t, dir, 2, "astequal: tool.sh is added or deleted and no files or packages entry pairs it\n"+
		"astequal: tool.sh.new is added or deleted and no files or packages entry pairs it\nastequal: refused\n", "",
		renamesMapPath, before, commitFiles(t, dir, nil))
}

// TestRenamesTextEntryInWorkTreeRefused: rule R would run a test that writes in the user's work tree, so a text entry
// is refused there and the tree keeps its bytes; the committed runs are TestRenamedTextRegeneratedEqual's.
func TestRenamesTextEntryInWorkTreeRefused(t *testing.T) {
	t.Parallel()
	dir, before, after := textRenamesRepo(t, "false\n")
	gitIn(t, dir, "reset", "-q", before) // the rename stays in the work tree only
	golden := filepath.Join(dir, "q", "testdata", "case.golden")
	status := gitIn(t, dir, "status", "--porcelain", "--untracked-files=all")
	wantRenamesExit(t, dir, 2, "astequal: text[0]: rule R needs a committed after side\nastequal: refused\n", "",
		renamesMapPath, before)
	if got, err := os.ReadFile(golden); err != nil || string(got) != "false\n" {
		t.Errorf("the golden holds %q (%v) after the refusal, want its bytes %q", got, err, "false\n")
	}
	if got := gitIn(t, dir, "status", "--porcelain", "--untracked-files=all"); got != status {
		t.Errorf("git status is %q after the refusal, want %q", got, status)
	}
	gitIn(t, dir, "add", "-A")
	if diff := gitIn(t, dir, "diff", "--cached", "--stat", after, "--"); diff != "" {
		t.Errorf("the work tree differs from the rename after the refusal:\n%s", diff)
	}
}
