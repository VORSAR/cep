package main

import (
	"bytes"
	"context"
	"errors"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// renamesMapPath is the rename commit's map, named as mapNamePattern requires.
const renamesMapPath = "docs/sprints/s1-1c-12-renames/TG-1.json"

// renamesMapBody renames example.com/m/p's Old to New.
const renamesMapBody = `{"schema": 1, "commit": "refactor(p): Old -> New", ` +
	`"go": [{"pkg": "example.com/m/p", "object": "Old", "to": "New"}]}` + "\n"

// renamesConsistentLine is the exit-0 tail for renamesBase → renamesRenamed("<"): the leftover scan's report
// (Old is distinctive: no other identifier of the module spells it), then the counts, counted by hand: the
// compared files p/a.go and q/q.go; the declarations func New, q's import of p and func Q; the after side's
// identifiers with an object, New a b int bool a b in p/a.go and Q bool p New in q/q.go (package clauses have none);
// one object renamed, none linked.
const renamesConsistentLine = "astequal: distinctive: Old\n" +
	"astequal: 2 files, 3 declarations, 11 identifiers equal; 1 objects renamed (0 linked)\n"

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

// renamesIn runs astequal -renames args in dir, the dispatch line included, by a prover no other test uses meanwhile.
func renamesIn(dir string, args ...string) (int, string, string) {
	p := sharedProvers().take()
	code, stdout, stderr := renamesBy(p, dir, args...)
	sharedProvers().give(p) // not reached when the run panics, so what it left half read serves no other test
	return code, stdout, stderr
}

// renamesBy runs astequal -renames args in dir by p.
func renamesBy(p *prover, dir string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := p.run(dir, append([]string{"-renames"}, args...), &stdout, &stderr)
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
	// A revision that names no commit is git's error, a broken run refused on either side.
	wantRenamesBroken(t, dir, "astequal: git rev-parse --verify no-such-rev^{commit}: ",
		renamesMapPath, "no-such-rev", after)
	wantRenamesBroken(t, dir, "astequal: git rev-parse --verify no-such-rev^{commit}: ",
		renamesMapPath, before, "no-such-rev")
}

// wantRenamesBroken checks a broken run's refusal: exit 2, nothing on stderr, and on stdout one line
// starting with prefix and saying more, then "astequal: refused".
func wantRenamesBroken(t *testing.T, dir, prefix string, args ...string) {
	t.Helper()
	code, stdout, stderr := renamesIn(dir, args...)
	first, rest, _ := strings.Cut(stdout, "\n")
	if code != 2 || stderr != "" || !strings.HasPrefix(first, prefix) || len(first) <= len(prefix) ||
		rest != "astequal: refused\n" {
		t.Fatalf("astequal -renames %q: exit %d stdout %q stderr %q; want exit 2, no stderr, and stdout %q… then "+
			"astequal: refused", args, code, stdout, stderr, prefix)
	}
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
	// A map the commit adds is loaded: its errors are refusals too.
	dir, before, after = renamesRepo(t, src(renamesMapPath, `{"schema": 3}`))
	wantRenamesExit(t, dir, 2, "astequal: map "+renamesMapPath+": schema must be 1 or 2\nastequal: refused\n", "",
		renamesMapPath, before, after)
	// A map at <before> that does not load: both refusals print, the map's first.
	dir = gitRepo(t, renamesBase())
	before = commitFiles(t, dir, src(renamesMapPath, `{"schema": 3}`))
	after = commitFiles(t, dir, renamesRenamed("<"), renamesMapPath)
	wantRenamesExit(t, dir, 2, "astequal: the map is not in the commit\nastequal: refused\n", "",
		renamesMapPath, before, after)
	writeFiles(t, dir, src(renamesMapPath, `{"schema": 3}`))
	after = commitFiles(t, dir, nil)
	wantRenamesExit(t, dir, 2, "astequal: map "+renamesMapPath+": schema must be 1 or 2\n"+refused, "",
		renamesMapPath, before, after)
}

func TestRenamedListingFailureRefused(t *testing.T) {
	t.Parallel()
	broken := renamesRenamed("<")
	broken["r/r.go"] = []byte("package r\nfunc {")
	dir, before, after := renamesRepo(t, broken)
	wantRenamesBroken(t, dir, "astequal: go list at "+after+": ", renamesMapPath, before, after)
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

// renamesMapWith is renamesMapBody with more top-level members, each one `"name": value`.
func renamesMapWith(members ...string) string {
	body := strings.TrimSuffix(renamesMapBody, "}\n")
	for _, member := range members {
		body += ", " + member
	}
	return body + "}\n"
}

// renamesOtherFilesBase is renamesBase with one of a planting driver, the registry and a note, each spelling Old:
// the one named other (a file left spelling Old would be a leftover).
func renamesOtherFilesBase(other string) map[string][]byte {
	base := renamesBase()
	base[other] = map[string][]byte{
		plantedDriver:        []byte("NAME = \"Old\"\n"),
		"gate/registry.json": []byte(`{"rows": [{"note": "reads Old"}]}` + "\n"),
		"docs/notes.md":      []byte("Old compares a and b.\n"),
	}[other]
	return base
}

// renamesWithOthers is renamesRenamed("<") with the map's body replaced and the other files given as path, bytes
// pairs.
func renamesWithOthers(mapBody string, pairs ...string) map[string][]byte {
	after := renamesRenamed("<")
	after[renamesMapPath] = []byte(mapBody)
	for i := 0; i < len(pairs); i += 2 {
		after[pairs[i]] = []byte(pairs[i+1])
	}
	return after
}

// driverLiteral is the literals entry for the planting driver's "Old" on its line 1.
const driverLiteral = `"literals": [{"file": "` + plantedDriver + `", "line": 1, "from": "\"Old\"", "to": "\"New\""}]`

// registryNoteEdit is the edits entry for the registry's note.
const registryNoteEdit = `"edits": [{"file": "gate/registry.json", "pointer": "/rows/0/note", "from": "Old", "to": "New"}]`

// TestRenamesOtherFilesBothSidesFilled runs the other-file rules through the command line, each side's changed files
// read in full: the driver's string under rule T, the registry under rule J, at a revision and in the work tree.
func TestRenamesOtherFilesBothSidesFilled(t *testing.T) {
	t.Parallel()
	const driverAfter = "NAME = \"New\"\n"
	const registryAfter = `{"rows": [{"note": "reads New"}]}` + "\n"
	for _, tc := range []struct {
		name  string
		after map[string][]byte
		code  int
		want  string
	}{
		{"driver listed", renamesWithOthers(renamesMapWith(driverLiteral), plantedDriver, driverAfter), 0,
			renamesConsistentLine},
		{"driver unlisted", renamesWithOthers(renamesMapBody, plantedDriver, driverAfter), 2,
			"astequal: " + plantedDriver + " changed and is neither compared nor listed\nastequal: refused\n"},
		{"registry listed", renamesWithOthers(renamesMapWith(registryNoteEdit), "gate/registry.json", registryAfter), 0,
			renamesConsistentLine},
		{"registry unlisted", renamesWithOthers(renamesMapBody, "gate/registry.json", registryAfter), 1,
			"astequal: gate/registry.json: /rows/0/note: \"reads Old\" → \"reads New\", want \"reads Old\"\n"},
	} {
		other := plantedDriver
		if _, ok := tc.after[plantedDriver]; !ok {
			other = "gate/registry.json"
		}
		dir := gitRepo(t, renamesOtherFilesBase(other))
		before := gitIn(t, dir, "rev-parse", "HEAD")
		writeFiles(t, dir, tc.after)
		if code, stdout, stderr := renamesIn(dir, renamesMapPath, "HEAD"); code != tc.code || stdout != tc.want ||
			stderr != "" {
			t.Errorf("%s, work tree: exit %d stdout %q stderr %q; want exit %d stdout %q", tc.name, code, stdout,
				stderr, tc.code, tc.want)
		}
		after := commitFiles(t, dir, nil)
		if code, stdout, stderr := renamesIn(dir, renamesMapPath, before, after); code != tc.code ||
			stdout != tc.want || stderr != "" {
			t.Errorf("%s, revisions: exit %d stdout %q stderr %q; want exit %d stdout %q", tc.name, code, stdout,
				stderr, tc.code, tc.want)
		}
	}
}

// TestRenamesReadByReviewersPrinted checks the exit-0 report: a changed .md is listed as read before the counts line.
func TestRenamesReadByReviewersPrinted(t *testing.T) {
	t.Parallel()
	dir := gitRepo(t, renamesOtherFilesBase("docs/notes.md"))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, renamesWithOthers(renamesMapBody, "docs/notes.md", "New compares a and b.\n"))
	wantRenamesExit(t, dir, 0, "astequal: read by the reviewers: docs/notes.md\n"+renamesConsistentLine, "",
		renamesMapPath, before, after)
}

// textTestSource is q's test TestCase: with -update it writes p's answer for (1, 2) to testdata/case.golden; call is
// the function of p it calls (Old before the rename, New after).
func textTestSource(call string) string {
	return "package q\n\nimport (\n\t\"flag\"\n\t\"os\"\n\t\"strconv\"\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\n" +
		"var update = flag.Bool(\"update\", false, \"rewrite testdata/case.golden\")\n\n" +
		"func TestCase(t *testing.T) {\n\tgot := strconv.FormatBool(p." + call + "(1, 2)) + \"\\n\"\n" +
		"\tif *update {\n\t\tif err := os.WriteFile(\"testdata/case.golden\", []byte(got), 0o644); err != nil {\n" +
		"\t\t\tt.Fatal(err)\n\t\t}\n\t}\n}\n"
}

// textRenamesRepo commits renamesBase with q's TestCase and a stale golden, then the rename with the golden as
// given and a map whose text entry names it, and returns the repository and the two commits.
func textRenamesRepo(t *testing.T, afterGolden string) (dir, before, renamed string) {
	t.Helper()
	files := renamesBase()
	files["q/q_test.go"], files["q/testdata/case.golden"] = []byte(textTestSource("Old")), []byte("stale\n")
	dir = gitRepo(t, files)
	before = gitIn(t, dir, "rev-parse", "HEAD")
	after := renamesRenamed("<")
	after["q/q_test.go"], after["q/testdata/case.golden"] = []byte(textTestSource("New")), []byte(afterGolden)
	after[renamesMapPath] = []byte(`{"schema": 1, "commit": "refactor(p): Old -> New", ` +
		`"go": [{"pkg": "example.com/m/p", "object": "Old", "to": "New"}], ` +
		`"text": [{"file": "q/testdata/case.golden", "test": "TestCase", "flag": "-update", "why": "p's answer"}]}` + "\n")
	return dir, before, commitFiles(t, dir, after)
}

// TestRenamedTextRegeneratedEqual is rule R: the committed golden is exactly what TestCase -update writes in the
// after side's worktree, so the commit passes.
func TestRenamedTextRegeneratedEqual(t *testing.T) {
	t.Parallel()
	dir, before, after := textRenamesRepo(t, "true\n")
	code, stdout, stderr := renamesIn(dir, renamesMapPath, before, after)
	if code != 0 || !strings.HasSuffix(stdout, " equal; 1 objects renamed (0 linked)\n") || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q; want exit 0 ending with the counts", code, stdout, stderr)
	}
}

// TestRenamedTextNotRegeneratedRefused is rule R: TestCase -update writes "true", the commit holds "false".
func TestRenamedTextNotRegeneratedRefused(t *testing.T) {
	t.Parallel()
	dir, before, after := textRenamesRepo(t, "false\n")
	wantRenamesExit(t, dir, 2, "astequal: text[0]: q/testdata/case.golden is not what TestCase -update writes\n"+
		"astequal: refused\n", "", renamesMapPath, before, after)
}

// TestRenamedGoldenNotRegeneratedThroughCLIRefused is rule G check 1 through the CLI: the after golden holds the
// projected entries (check 2 passes) but not in apipartition's order, so it is not what apipartition --write writes.
func TestRenamedGoldenNotRegeneratedThroughCLIRefused(t *testing.T) {
	t.Parallel()
	apipartition, err := os.ReadFile(filepath.Join("..", "apipartition", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	const mid = "func Mid() int { return 1 }\n"
	dir := gitRepo(t, src("go.mod", tinyModule, "tools/apipartition/main.go", string(apipartition),
		registryPath, regenerationRegistry,
		"p/p.go", "package p\n\n"+mid+"\nfunc Old(a, b int) bool { return a < b }\n",
		goldenPath, "p Mid func func Mid() int\np Old func func Old(a, b int) bool\n"))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, src("p/p.go", "package p\n\n"+mid+"\nfunc Top(a, b int) bool { return a < b }\n",
		goldenPath, "p Top func func Top(a, b int) bool\np Mid func func Mid() int\n",
		renamesMapPath, strings.Replace(renamesMapBody, `"to": "New"`, `"to": "Top"`, 1)))
	wantRenamesExit(t, dir, 2, "astequal: "+goldenNotRegeneratedRefusal+"\nastequal: refused\n", "",
		renamesMapPath, before, after)
}

// scanRenamesRepo commits renamesBase with extra, then the rename with afterExtra, and returns the repository and the
// two commits.
func scanRenamesRepo(t *testing.T, extra, afterExtra map[string][]byte) (dir, before, renamed string) {
	t.Helper()
	files := renamesBase()
	maps.Copy(files, extra)
	dir = gitRepo(t, files)
	before = gitIn(t, dir, "rev-parse", "HEAD")
	after := renamesRenamed("<")
	maps.Copy(after, afterExtra)
	return dir, before, commitFiles(t, dir, after)
}

// TestRenamedLeftInDriverStringThroughCLIRefused is the leftover scan's string needle: Old is
// scoped (r declares another Old), and a driver naming p/a.go is in p's fixed set, so its string "Old" is a hit.
func TestRenamedLeftInDriverStringThroughCLIRefused(t *testing.T) {
	t.Parallel()
	dir, before, after := scanRenamesRepo(t, src("r/r.go", "package r\n\nvar Old = 0\n",
		"gate/proofs/drivers/test_p.py", "PLANTED = \"p/a.go\"\nNAME = \"Old\"\n"), nil)
	wantRenamesExit(t, dir, 2, "astequal: leftover gate/proofs/drivers/test_p.py:2: \"Old\" (string)\n"+
		"astequal: refused\n", "", renamesMapPath, before, after)
}

// TestRenamedDistinctiveLeftInMarkdownThroughCLIRefused is the distinctive needle: Old is distinctive, so a
// Markdown file the commit leaves spelling it is a hit.
func TestRenamedDistinctiveLeftInMarkdownThroughCLIRefused(t *testing.T) {
	t.Parallel()
	dir, before, after := scanRenamesRepo(t, src("docs/guide.md", "# Guide\n\nCall Old to compare.\n"), nil)
	wantRenamesExit(t, dir, 2, "astequal: leftover docs/guide.md:3: \"Old\" (distinctive)\nastequal: refused\n", "",
		renamesMapPath, before, after)
}

// TestRenamedConsistentRenameScanCleanEqual: the guide renamed with the code, the scan finds nothing and prints its
// report before the counts.
func TestRenamedConsistentRenameScanCleanEqual(t *testing.T) {
	t.Parallel()
	dir, before, after := scanRenamesRepo(t, src("docs/guide.md", "# Guide\n\nCall Old to compare.\n"),
		src("docs/guide.md", "# Guide\n\nCall New to compare.\n"))
	wantRenamesExit(t, dir, 0, "astequal: read by the reviewers: docs/guide.md\n"+renamesConsistentLine, "",
		renamesMapPath, before, after)
}

// TestRenamedCrossesImportFenceThroughCLIRefused: the before side's tools/importcheck/rules.json lets q select from p
// only names starting "Ol"; New does not, so the rename crosses the fence. The prefix is not the
// whole word Old, so the file holds no leftover.
func TestRenamedCrossesImportFenceThroughCLIRefused(t *testing.T) {
	t.Parallel()
	dir, before, after := scanRenamesRepo(t, src(importRulesFile, `{"fences": {"q": {"p": ["Ol"]}}}`+"\n"), nil)
	wantRenamesExit(t, dir, 2, "astequal: go[0]: Old → New crosses the import fence q → p prefix \"Ol\"\n"+
		"astequal: refused\n", "", renamesMapPath, before, after)
}
