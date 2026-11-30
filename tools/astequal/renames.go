package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// renamesUsage is the rename mode's usage line (design note §2.1).
const renamesUsage = "usage: astequal -renames <map.json> <before-rev> [<after-rev>]"

// mapNotInCommitRefusal is §2.12 item 10's refusal for a map the after side does not add.
const mapNotInCommitRefusal = "the map is not in the commit"

// runRenames is the rename mode, astequal -renames <map.json> <before-rev> [<after-rev>] (design note §2.1): the
// after side is <after-rev>, or the work tree at dir when it is absent. The usage prints on stderr with exit 2; the
// verdict prints on stdout as printRenameVerdict says, a broken run (a git failure, go list, a type error) as its
// one refusal (§2.12 item 10).
func runRenames(dir string, args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || len(args) > 3 {
		_, _ = fmt.Fprintln(stderr, renamesUsage)
		return 2
	}
	mapPath, before, after := path.Clean(args[0]), args[1], ""
	if len(args) == 3 {
		after = args[2]
	}
	v, err := renamesVerdict(dir, mapPath, before, after)
	if err != nil {
		v = verdict{refused: []string{err.Error()}}
	}
	return printRenameVerdict(v, stdout)
}

// renamesVerdict verifies both revisions, loads the map from the after side (design note §2.13 item 1), and, when
// the map loads and the after side adds it, compares the two sides under it.
func renamesVerdict(dir, mapPath, before, after string) (verdict, error) {
	for _, rev := range []string{before, after} {
		if rev == "" {
			continue // the work tree
		}
		if _, err := git(dir, "rev-parse", "--verify", rev+"^{commit}"); err != nil {
			return verdict{}, err
		}
	}
	changed, err := changedPaths(dir, before, after)
	if err != nil {
		return verdict{}, err
	}
	m, refused, err := loadRenameMap(dir, mapPath, before, after, changed)
	if err != nil || len(refused) > 0 {
		return verdict{refused: refused}, err
	}
	return compareRevisionSides(dir, before, after, m, changed)
}

// compareRevisionSides loads both sides with one file set, each with the changed paths, its tracked paths and the
// bytes of its tracked files, and compares them under the map; when the compare finds no difference, the leftover
// scan at the after side (§2.10); when nothing is refused, rule G's check 1 and rule R run in the after side's tree,
// kept until they have (§2.13 item 6). The nothing-compared refusal names the
// two revisions (§2.12 item 10).
func compareRevisionSides(dir, before, after string, m *renameMap, changed []string) (verdict, error) {
	fset := token.NewFileSet()
	b, beforeTree, cleanupBefore, err := loadSideTree(dir, before, fset)
	if err != nil {
		return verdict{}, err
	}
	defer cleanupBefore()
	a, afterTree, cleanupAfter, err := loadSideTree(dir, after, fset)
	if err != nil {
		return verdict{}, err
	}
	defer cleanupAfter()
	b.changed, a.changed = changed, changed
	if err := loadTrackedFiles(dir, beforeTree, before, &b); err != nil {
		return verdict{}, err
	}
	if err := loadTrackedFiles(dir, afterTree, after, &a); err != nil {
		return verdict{}, err
	}
	v, compared, err := compareRenamedSides(b, a, m, fset)
	if err != nil {
		return verdict{}, renamesErrorAt(err, b, before, revisionName(after))
	}
	if len(v.refused) == 0 && len(v.differ) == 0 {
		scan := scanAfterSide(compared.before, b, a, m, compared.targets)
		v.refused, v.checked, v.scanned = scan.refused, scan.checked, scan.report
	}
	if len(v.refused) == 0 {
		v.refused = afterTreeRefusals(afterTree, a, m)
	}
	nameRevisions(v.refused, before, after)
	return v, nil
}

// nameRevisions rewrites the nothing-compared refusal among refused to name the two revisions (§2.12 item 10).
func nameRevisions(refused []string, before, after string) {
	for i, line := range refused {
		if line == nothingComparedRefusal {
			refused[i] = fmt.Sprintf("the map renames Go objects but no .go file differs between %s and %s; "+
				"nothing was compared", before, revisionName(after))
		}
	}
}

// loadTrackedFiles fills s.tracked with every path git tracks at rev (design note §2.9's path forms anchor to it) and
// adds to s.files the bytes of every tracked path it has not read yet, read from tree, the directory holding rev's
// files (§2.13 item 5): each changed path, and every other regular file that is text (no NUL byte), which the
// leftover scan reads (§2.10). In the work tree (rev "") the tracked paths are its tracked and untracked-not-ignored
// files less the deleted ones; a symbolic link is not read.
func loadTrackedFiles(dir, tree, rev string, s *side) error {
	tracked, err := trackedPaths(dir, rev)
	if err != nil {
		return err
	}
	s.tracked = map[string]bool{}
	for _, p := range tracked {
		s.tracked[p] = true
	}
	for _, p := range tracked {
		if _, read := s.files[p]; read {
			continue
		}
		name := filepath.Join(tree, filepath.FromSlash(p))
		info, err := os.Lstat(name)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if bytes.IndexByte(data, 0) < 0 || slices.Contains(s.changed, p) {
			s.files[p] = data
		}
	}
	return nil
}

// trackedPaths are the paths git tracks at rev; for the work tree (rev "") the index's and the untracked files that
// are not ignored, less those deleted from the work tree.
func trackedPaths(dir, rev string) ([]string, error) {
	if rev != "" {
		return gitLines(dir, "ls-tree", "-r", "-z", "--name-only", rev)
	}
	present, err := gitLines(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	deleted, err := gitLines(dir, "ls-files", "-z", "--deleted")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(present, func(p string) bool { return slices.Contains(deleted, p) }), nil
}

// loadRenameMap reads the map at mapPath from the after side and loads it. The refusals are, in §2.12's order, the
// map's own error (§1.3) and "the map is not in the commit" when the after side does not add it: it is absent there,
// present at before, or not among the changed paths (an ignored file in the work tree).
func loadRenameMap(dir, mapPath, before, after string, changed []string) (*renameMap, []string, error) {
	data, found, err := readAfterSideFile(dir, mapPath, after)
	if err != nil {
		return nil, nil, err
	}
	var m *renameMap
	var refused []string
	if found {
		if m, err = loadMap(mapPath, data); err != nil {
			refused = append(refused, err.Error())
		}
	}
	atBefore, err := gitLines(dir, "ls-tree", "-z", "--name-only", before, "--", mapPath)
	if err != nil {
		return nil, nil, err
	}
	if !found || len(atBefore) > 0 || !slices.Contains(changed, mapPath) {
		refused = append(refused, mapNotInCommitRefusal)
	}
	return m, refused, nil
}

// readAfterSideFile reads a repo-relative file at after (git show), or in the work tree at dir when after is "";
// found is false when the file is not there.
func readAfterSideFile(dir, name, after string) (data []byte, found bool, err error) {
	if after == "" {
		data, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return data, err == nil, err
	}
	listed, err := gitLines(dir, "ls-tree", "-z", "--name-only", after, "--", name)
	if err != nil || len(listed) == 0 {
		return nil, false, err
	}
	data, err = git(dir, "show", after+":"+name)
	return data, err == nil, err
}

// renamesErrorAt names the revision of a type-check error from compareRenamed, which checks the before side first:
// "type-check <variant>: …" and "import cycle: …" gain " at <rev>" before their first ": " (§2.12 item 10), the
// before revision when the before side alone fails its check, else the after one. Any other error is unchanged.
func renamesErrorAt(err error, before side, beforeName, afterName string) error {
	head, rest, ok := strings.Cut(err.Error(), ": ")
	if !ok || (!strings.HasPrefix(head, "type-check ") && head != "import cycle") {
		return err
	}
	rev := afterName
	if _, beforeErr := checkSide(before, token.NewFileSet()); beforeErr != nil {
		rev = beforeName
	}
	return fmt.Errorf("%s at %s: %s", head, rev, rest)
}

// printRenameVerdict prints the verdict's lines on stdout, each prefixed "astequal: " (design note §2.12), and
// returns the exit code: every refusal, then "refused" (2); else every difference (1); else the linked lines, the
// checked lines, the read-by-the-reviewers lines, the leftover scan's report lines, and the counts (0).
func printRenameVerdict(v verdict, stdout io.Writer) int {
	var lines []string
	code := 0
	switch {
	case len(v.refused) > 0:
		lines, code = append(slices.Clone(v.refused), "refused"), 2
	case len(v.differ) > 0:
		lines, code = v.differ, 1
	default:
		lines = slices.Concat(v.linked, v.checked, v.read, v.scanned, []string{fmt.Sprintf(
			"%d files, %d declarations, %d identifiers equal; %d objects renamed (%d linked)",
			v.files, v.decls, v.idents, v.renamed, len(v.linked))})
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(stdout, "astequal:", line)
	}
	return code
}

// loadSideTree is loadRevisionSide keeping the directory that holds rev's files: the work tree at repo for "", else
// the throwaway worktree the cleanup removes. Rules G and R run there (design note §2.13 item 6).
func loadSideTree(repo, rev string, fset *token.FileSet) (s side, tree string, cleanup func(), err error) {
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

// textRegenerationCeiling bounds one text entry's go test run (rule R), as goldenRegenerationCeiling bounds rule G's.
const textRegenerationCeiling = 300 * time.Second

// errTextRegenerationCeiling is the cause a go test run past textRegenerationCeiling is stopped with.
var errTextRegenerationCeiling = errors.New("go test did not finish under the ceiling")

// afterTreeRefusals are the after side's regeneration checks in tree (design note §2.9): rule G's check 1 when
// api/exports.golden changed, with the after side's registry; then rule R for each text entry, in map order.
func afterTreeRefusals(tree string, after side, m *renameMap) []string {
	var refused []string
	if slices.Contains(after.changed, goldenFile) && after.tracked[goldenFile] {
		registry, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(registryPath)))
		if err != nil {
			refused = append(refused, goldenNotRegeneratedRefusal+": "+err.Error())
		} else if refusal := goldenRegenerationRefusal(tree, registry); refusal != "" {
			refused = append(refused, refusal)
		}
	}
	for i, text := range m.text {
		if refusal := textRegenerationRefusal(tree, i, text); refusal != "" {
			refused = append(refused, refusal)
		}
	}
	return refused
}

// textRegenerationRefusal is rule R for text[i]: go test -count=1 -run '^<test>$' ./<dir> <flag> in tree, dir the
// nearest parent of the file holding Go files, under the gate's Go environment and textRegenerationCeiling; then git
// status --porcelain and the file's bytes must be what they were before the run. It returns "" when they are, else
// the refusal; a run that fails adds its first output line after ": ".
func textRegenerationRefusal(tree string, i int, text textFile) string {
	what := text.test
	if text.flag != "" {
		what += " " + text.flag
	}
	refusal := fmt.Sprintf("text[%d]: %s is not what %s writes", i, text.file, what)
	statusBefore, err := git(tree, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return refusal + ": " + err.Error()
	}
	bytesBefore, _ := os.ReadFile(filepath.Join(tree, filepath.FromSlash(text.file)))
	// The package precedes the flag: go test passes an unknown flag and everything after it to the test binary.
	args := []string{"test", "-count=1", "-run", "^" + text.test + "$", "./" + nearestGoDir(tree, text.file)}
	if text.flag != "" {
		args = append(args, text.flag)
	}
	if err := goInTree(tree, args...); err != nil {
		return refusal + ": " + err.Error()
	}
	statusAfter, err := git(tree, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return refusal + ": " + err.Error()
	}
	bytesAfter, _ := os.ReadFile(filepath.Join(tree, filepath.FromSlash(text.file)))
	if !bytes.Equal(statusBefore, statusAfter) || !bytes.Equal(bytesBefore, bytesAfter) {
		return refusal
	}
	return ""
}

// nearestGoDir is the nearest directory above file (repo-relative) that holds a .go file in tree; "." at the root.
func nearestGoDir(tree, file string) string {
	dir := path.Dir(file)
	for dir != "." {
		entries, _ := os.ReadDir(filepath.Join(tree, filepath.FromSlash(dir)))
		if slices.ContainsFunc(entries, func(e os.DirEntry) bool {
			return e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".go")
		}) {
			return dir
		}
		dir = path.Dir(dir)
	}
	return dir
}

// goInTree runs the go command with args in tree under the gate's Go environment (gate/runner/env.py's PINNED) and
// textRegenerationCeiling; a failure is the first line of its output, or the ceiling's cause.
func goInTree(tree string, args ...string) error {
	ctx, cancel := context.WithTimeoutCause(context.Background(), textRegenerationCeiling, errTextRegenerationCeiling)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = tree
	cmd.Env = append(cmd.Environ(), "PWD="+tree,
		"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	return errors.New(cmp.Or(first, err.Error()))
}
