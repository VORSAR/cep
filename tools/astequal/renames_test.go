package main

import (
	"bytes"
	"context"
	"errors"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// renamesMapPath is the rename commit's map, named as design note §1.2 names a lane's maps.
const renamesMapPath = "docs/sprints/s1-1c-12-renames/TG-1.json"

// renamesMapBody renames example.com/m/p's Old to New.
const renamesMapBody = `{"schema": 1, "commit": "refactor(p): Old -> New", ` +
	`"go": [{"pkg": "example.com/m/p", "object": "Old", "to": "New"}]}` + "\n"

// renamesConsistentLine is §2.12's exit-0 line for renamesBase → renamesRenamed("<"), counted by hand: the compared
// files p/a.go and q/q.go; the declarations func New, q's import of p and func Q; the after side's identifiers with
// an object, New a b int bool a b in p/a.go and Q bool p New in q/q.go (package clauses have none); one object
// renamed, none linked.
const renamesConsistentLine = "astequal: 2 files, 3 declarations, 11 identifiers equal; 1 objects renamed (0 linked)\n"

// renamesBase is the tiny module before the rename: p declares Old, q calls it.
func renamesBase() map[string][]byte {
	return src("go.mod", tinyModule,
		"p/a.go", "package p\n\nfunc Old(a, b int) bool { return a < b }\n",
		"q/q.go", "package q\n\nimport \"example.com/m/p\"\n\nfunc Q() bool { return p.Old(1, 2) }\n")
}

// renamesRenamed is the rename commit: Old renamed to New where it is declared and where q calls it, New comparing
// with op, and the map added.
func renamesRenamed(op string) map[string][]byte {
	return src("p/a.go", "package p\n\nfunc New(a, b int) bool { return a "+op+" b }\n",
		"q/q.go", "package q\n\nimport \"example.com/m/p\"\n\nfunc Q() bool { return p.New(1, 2) }\n",
		renamesMapPath, renamesMapBody)
}

// renamesRepo commits renamesBase, then after, and returns the repository and the two commits.
func renamesRepo(t *testing.T, after map[string][]byte) (dir, before, renamed string) {
	t.Helper()
	dir = gitRepo(t, renamesBase())
	before = gitIn(t, dir, "rev-parse", "HEAD")
	return dir, before, commitFiles(t, dir, after)
}

// renamesIn runs astequal -renames args in dir through run, the dispatch line included.
func renamesIn(dir string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(dir, append([]string{"-renames"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// wantRenamesExit checks the exit code, the whole stdout, and that stderr starts with errPrefix ("" wants none).
func wantRenamesExit(t *testing.T, dir string, code int, stdout, errPrefix string, args ...string) {
	t.Helper()
	gotCode, gotOut, gotErr := renamesIn(dir, args...)
	if gotCode != code || gotOut != stdout || !strings.HasPrefix(gotErr, errPrefix) || (errPrefix == "") != (gotErr == "") {
		t.Fatalf("astequal -renames %q: exit %d stdout %q stderr %q; want exit %d stdout %q stderr starting %q",
			args, gotCode, gotOut, gotErr, code, stdout, errPrefix)
	}
}

func TestRenamesUsageExit2(t *testing.T) {
	t.Parallel()
	dir, before, after := renamesRepo(t, renamesRenamed("<"))
	const usage = "usage: astequal -renames <map.json> <before-rev> [<after-rev>]\n"
	for _, args := range [][]string{nil, {renamesMapPath}, {renamesMapPath, before, after, "p/a.go"}} {
		code, stdout, stderr := renamesIn(dir, args...)
		if code != 2 || stdout != "" || stderr != usage {
			t.Errorf("astequal -renames %q: exit %d stdout %q stderr %q; want exit 2 and the usage", args, code, stdout,
				stderr)
		}
	}
	// A revision that names no commit is git's error, on either side.
	wantRenamesExit(t, dir, 2, "", "astequal: git rev-parse --verify no-such-rev^{commit}: ",
		renamesMapPath, "no-such-rev", after)
	wantRenamesExit(t, dir, 2, "", "astequal: git rev-parse --verify no-such-rev^{commit}: ",
		renamesMapPath, before, "no-such-rev")
}

func TestRenamesConsistentRenameExit0(t *testing.T) {
	t.Parallel()
	dir, before, after := renamesRepo(t, renamesRenamed("<"))
	wantRenamesExit(t, dir, 0, renamesConsistentLine, "", renamesMapPath, before, after)
	if n := worktreeCount(t, dir); n != 1 {
		t.Errorf("%d worktrees after the run, want 1", n)
	}
}

func TestRenamesBehaviourChangeExit1(t *testing.T) {
	t.Parallel()
	dir, before, after := renamesRepo(t, renamesRenamed("<="))
	wantRenamesExit(t, dir, 1, "astequal: p: func example.com/m/p.New differs\n", "", renamesMapPath, before, after)
}

func TestRenamedMapNotInCommitRefused(t *testing.T) {
	t.Parallel()
	const refused = "astequal: the map is not in the commit\nastequal: refused\n"
	// The map committed before the rename: it is at <before>, so the rename commit does not add it.
	dir := gitRepo(t, renamesBase())
	before := commitFiles(t, dir, src(renamesMapPath, renamesMapBody))
	after := commitFiles(t, dir, renamesRenamed("<"))
	wantRenamesExit(t, dir, 2, refused, "", renamesMapPath, before, after)
	// A map at neither side.
	wantRenamesExit(t, dir, 2, refused, "", "docs/sprints/s1-1c-12-renames/TG-2.json", before, after)
	// A map the commit adds is loaded: its errors are refusals too (design note §1.3).
	dir, before, after = renamesRepo(t, src(renamesMapPath, `{"schema": 2}`))
	wantRenamesExit(t, dir, 2, "astequal: map "+renamesMapPath+": schema must be 1\nastequal: refused\n", "",
		renamesMapPath, before, after)
	// A map at <before> that does not load: both refusals print, the map's first.
	dir = gitRepo(t, renamesBase())
	before = commitFiles(t, dir, src(renamesMapPath, `{"schema": 2}`))
	after = commitFiles(t, dir, renamesRenamed("<"), renamesMapPath)
	wantRenamesExit(t, dir, 2, "astequal: the map is not in the commit\nastequal: refused\n", "",
		renamesMapPath, before, after)
	writeFiles(t, dir, src(renamesMapPath, `{"schema": 2}`))
	after = commitFiles(t, dir, nil)
	wantRenamesExit(t, dir, 2, "astequal: map "+renamesMapPath+": schema must be 1\n"+refused, "",
		renamesMapPath, before, after)
}

func TestRenamedListingFailureRefused(t *testing.T) {
	t.Parallel()
	broken := renamesRenamed("<")
	broken["r/r.go"] = []byte("package r\nfunc {")
	dir, before, after := renamesRepo(t, broken)
	gotCode, gotOut, gotErr := renamesIn(dir, renamesMapPath, before, after)
	prefix := "astequal: go list at " + after + ": "
	if gotCode != 2 || gotOut != "" || !strings.HasPrefix(gotErr, prefix) || len(gotErr) <= len(prefix)+1 {
		t.Fatalf("exit %d stdout %q stderr %q; want exit 2, no stdout and stderr %q with go list's first line",
			gotCode, gotOut, gotErr, prefix)
	}
	if n := worktreeCount(t, dir); n != 1 {
		t.Errorf("%d worktrees after the failure, want 1: the before side's worktree is removed", n)
	}
}

func TestRenamedNothingComparedAdapterRefused(t *testing.T) {
	t.Parallel()
	dir, before, after := renamesRepo(t, src(renamesMapPath, renamesMapBody))
	wantRenamesExit(t, dir, 2, "astequal: the map renames Go objects but no .go file differs between "+before+
		" and "+after+"; nothing was compared\nastequal: refused\n", "", renamesMapPath, before, after)
}

func TestRenamesWorkTreeAfterSide(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, renamesBase())
	// The rename and the untracked map in the work tree; HEAD stays the base.
	writeFiles(t, dir, renamesRenamed("<"))
	wantRenamesExit(t, dir, 0, renamesConsistentLine, "", renamesMapPath, "HEAD")
	// The work tree's behaviour change differs, so the verdict read the work tree.
	writeFiles(t, dir, src("p/a.go", "package p\n\nfunc New(a, b int) bool { return a <= b }\n"))
	wantRenamesExit(t, dir, 1, "astequal: p: func example.com/m/p.New differs\n", "", renamesMapPath, "HEAD")
	// A map committed at HEAD is not the work tree's addition.
	gitIn(t, dir, "add", renamesMapPath)
	gitIn(t, dir, "commit", "-q", "-m", "map")
	wantRenamesExit(t, dir, 2, "astequal: the map is not in the commit\nastequal: refused\n", "",
		renamesMapPath, "HEAD")
}

// TestRenamesBuiltBinary builds the command and runs it with -renames in the repository: main's arguments reach
// run's dispatch line.
func TestRenamesBuiltBinary(t *testing.T) {
	t.Parallel()
	dir, before, after := renamesRepo(t, renamesRenamed("<"))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	bin := filepath.Join(t.TempDir(), "astequal")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v (ceiling hit: %v)\n%s", err, ctx.Err() != nil, out)
	}
	cmd := exec.CommandContext(ctx, bin, "-renames", renamesMapPath, before, after)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		t.Fatalf("astequal -renames: no verdict under the 2m ceiling")
	}
	if err != nil || string(out) != renamesConsistentLine || stderr.Len() != 0 {
		t.Fatalf("astequal -renames: %v stdout %q stderr %q; want exit 0 and %q", err, out, stderr.String(),
			renamesConsistentLine)
	}
}

// TestRenamesErrorNamesItsRevision checks the "at <rev>" a core error gains: the before side's type error names the
// before revision, the after side's the after revision.
func TestRenamesErrorNamesItsRevision(t *testing.T) {
	t.Parallel()
	good := []string{"p/a.go", "package p\n\nvar X = 1\n"}
	bad := []string{"p/a.go", "package p\n\nvar X int = \"s\"\n"}
	for _, tc := range []struct {
		name          string
		before, after []string
		want          string
	}{
		{"before", bad, good, "type-check example.com/m/p at B: p/a.go:3:"},
		{"after", good, bad, "type-check example.com/m/p at A: p/a.go:3:"},
	} {
		fset := token.NewFileSet()
		b, a := module(t, fset, tc.before...), module(t, fset, tc.after...)
		_, err := checkSide(b, fset)
		if err == nil {
			_, err = checkSide(a, fset)
		}
		got := renamesErrorAt(err, b, "B", "A")
		if !strings.HasPrefix(got.Error(), tc.want) {
			t.Errorf("%s: %q, want %q…", tc.name, got, tc.want)
		}
	}
	other := errors.New("git show x: exit status 128: fatal")
	if got := renamesErrorAt(other, module(t, token.NewFileSet(), bad...), "B", "A"); got != other {
		t.Errorf("an error that is not the type-check's: %q, want it unchanged", got)
	}
	plain := errors.New("import cycle: x -> x")
	if got := renamesErrorAt(plain, module(t, token.NewFileSet(), good...), "B", "A"); got.Error() !=
		"import cycle at A: x -> x" {
		t.Errorf("an error the before side does not reproduce: %q, want import cycle at A: x -> x", got)
	}
}
