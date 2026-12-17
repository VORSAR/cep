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

// renamesUsage is the rename mode's usage line.
const renamesUsage = "usage: astequal -renames <map.json> <before-rev> [<after-rev>]"

// mapNotInCommitRefusal is the refusal for a map the after side does not add.
const mapNotInCommitRefusal = "the map is not in the commit"

// runRenames is the rename mode, astequal -renames <map.json> <before-rev> [<after-rev>]: the after side is
// <after-rev>, or the work tree at dir when it is absent. The usage prints on stderr with exit 2; the verdict prints on
// stdout as printRenameVerdict says, a broken run (a git failure, go list, a type error) as its one refusal.
func (p *prover) runRenames(dir string, args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || len(args) > 3 {
		_, _ = fmt.Fprintln(stderr, renamesUsage)
		return 2
	}
	mapPath, before, after := path.Clean(args[0]), args[1], ""
	if len(args) == 3 {
		after = args[2]
	}
	o, err := p.renamesVerdict(dir, mapPath, before, after)
	if err != nil {
		o = renameOutcome{refused: []string{err.Error()}}
	}
	return printOutcome(o, stdout)
}

// renamesVerdict verifies both revisions, loads the map from the after side, and, when the map loads, the after side
// adds it, no mode changes and no text entry needs the work tree (modes.go), compares the two sides under it.
func (p *prover) renamesVerdict(dir, mapPath, before, after string) (renameOutcome, error) {
	for _, rev := range []string{before, after} {
		if rev == "" {
			continue // the work tree
		}
		if _, err := git(dir, "rev-parse", "--verify", rev+"^{commit}"); err != nil {
			return renameOutcome{}, err
		}
	}
	changed, err := changedPaths(dir, before, after)
	if err != nil {
		return renameOutcome{}, err
	}
	m, refused, err := loadRenameMap(dir, mapPath, before, after, changed)
	if err != nil || len(refused) > 0 {
		return renameOutcome{refused: refused}, err
	}
	refused, err = modeRefusals(dir, before, after, m)
	refused = append(refused, workTreeTextRefusals(after, m)...)
	if err != nil || len(refused) > 0 {
		return renameOutcome{refused: refused}, err
	}
	return p.compareRevisionSides(dir, before, after, m, changed)
}

// compareRevisionSides loads both sides with one file set, their packages listed at the same time, each with the
// changed paths, its tracked paths and the bytes of its tracked files, and compares them under the map; when the
// compare finds no difference, the leftover scan at the after side; when nothing is refused, rule G's check 1 and rule
// R run in the after side's tree, kept until they have run. The nothing-compared refusal names the two revisions. A
// commit that changes a Go file is compared only when neither tree has a start-up effect (startupRefusals).
func (p *prover) compareRevisionSides(dir, before, after string, m *renameMap, changed []string) (
	renameOutcome, error) {
	beforeTree, afterTree, cleanup, err := revisionTrees(dir, before, after)
	if err != nil {
		return renameOutcome{}, err
	}
	defer cleanup()
	fset := token.NewFileSet()
	listings := goListings(beforeTree, afterTree)
	b, errBefore := p.loadChangedSide(dir, before, listings[0], changed, fset)
	a, errAfter := p.loadChangedSide(dir, after, listings[1], changed, fset)
	if err := cmp.Or(errBefore, errAfter); err != nil {
		return renameOutcome{}, err
	}
	if refused, err := p.startupRefusals(&b, &a, beforeTree, afterTree); err != nil || len(refused) > 0 {
		return renameOutcome{refused: refused, kind: m.kind()}, err
	}
	if m.kind() != kindRename {
		return compareKindRevisions(b, a, m, fset, [2]string{before, after})
	}
	v, compared, err := compareRenamedSides(b, a, m, fset)
	if err != nil {
		return renameOutcome{}, renamesErrorAt(err, b, before, revisionName(after))
	}
	if len(v.refused) == 0 && len(v.differ) == 0 {
		scan := scanAfterSide(compared.before, compared.moved, a, compared.renames, compared.targets)
		v.refused, v.checked, v.scanned = scan.refused, scan.checked, scan.report
	}
	if len(v.refused) == 0 {
		v.refused = afterTreeRefusals(afterTree, b, a, m)
	}
	nameRevisions(v.refused, before, after)
	o, err := withRenameV2Checks(v, b, a, m, fset)
	o.printed = slices.Concat(compared.printed, o.printed)
	return o, err
}

// revisionTrees is revisionTree for both sides, the before side's made first: each side's tree then lies where it lay
// in the run before (worktreeDir). The returned cleanup removes both.
func revisionTrees(repo, before, after string) (beforeTree, afterTree string, cleanup func(), err error) {
	beforeTree, cleanupBefore, err := revisionTree(repo, before)
	if err != nil {
		return "", "", nil, err
	}
	afterTree, cleanupAfter, err := revisionTree(repo, after)
	if err != nil {
		cleanupBefore()
		return "", "", nil, err
	}
	return beforeTree, afterTree, func() {
		cleanupAfter()
		cleanupBefore()
	}, nil
}

// loadChangedSide is listedRevisionSide for the listing of the tree that holds rev's files, with the changed paths, the
// tracked paths and the bytes of the tracked files (loadTrackedFiles).
func (p *prover) loadChangedSide(dir, rev string, l *goListing, changed []string, fset *token.FileSet) (side, error) {
	s, err := p.listedRevisionSide(l, revisionName(rev), fset)
	if err != nil {
		return side{}, err
	}
	s.changed = changed
	if err := loadTrackedFiles(dir, l.tree, rev, &s); err != nil {
		return side{}, err
	}
	return s, nil
}

// nameRevisions rewrites the nothing-compared refusal among refused to name the two revisions, and a move target's to
// name the before one.
func nameRevisions(refused []string, before, after string) {
	for i, line := range refused {
		if line == nothingComparedRefusal {
			refused[i] = fmt.Sprintf("the map renames Go objects but no .go file differs between %s and %s; "+
				"nothing was compared", before, revisionName(after))
		}
		if to, held := strings.CutSuffix(line, heldBeforeRefusal); held {
			refused[i] = to + " already exists at " + before
		}
	}
}

// loadTrackedFiles fills s.tracked with every path git tracks at rev (the path forms anchor to it),
// keeps in s.changed the changed paths tracked there (an added or deleted path is on one side only), and adds to
// s.files the bytes of every tracked path it has not read yet, read from tree, the directory holding rev's files:
// each changed path, and every other regular file that is text (no NUL byte), which the leftover scan reads. In the
// work tree (rev "") the tracked paths are its tracked and untracked-not-ignored files less the deleted ones; a
// symbolic link is not read.
func loadTrackedFiles(dir, tree, rev string, s *side) error {
	tracked, err := trackedPaths(dir, rev)
	if err != nil {
		return err
	}
	s.tracked = map[string]bool{}
	for _, p := range tracked {
		s.tracked[p] = true
	}
	s.changed = slices.DeleteFunc(slices.Clone(s.changed), func(p string) bool { return !s.tracked[p] })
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
		return gitPaths(dir, "ls-tree", "-r", "-z", "--name-only", rev)
	}
	present, err := gitPaths(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	deleted, err := gitPaths(dir, "ls-files", "-z", "--deleted")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(present, func(p string) bool { return slices.Contains(deleted, p) }), nil
}

// loadRenameMap reads the map at mapPath from the after side and loads it. The refusals are, in this order, the map's
// own error and "the map is not in the commit" when the after side does not add it: it is absent there, present at
// before, or not among the changed paths (an ignored file in the work tree).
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
		} else {
			m.path = mapPath
		}
	}
	atBefore, err := gitPaths(dir, "ls-tree", "-z", "--name-only", before, "--", mapPath)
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
	listed, err := gitPaths(dir, "ls-tree", "-z", "--name-only", after, "--", name)
	if err != nil || len(listed) == 0 {
		return nil, false, err
	}
	data, err = git(dir, "show", after+":"+name)
	return data, err == nil, err
}

// renamesErrorAt names the revision of a type-check error from compareRenamed, which checks the before side first:
// "type-check <variant>: …" and "import cycle: …" gain " at <rev>" before their first ": ", the before revision when
// the before side alone fails its check, else the after one. Any other error is unchanged.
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

// printRenameVerdict prints the verdict's lines on stdout, each prefixed "astequal: ", and returns the exit code: every
// refusal, then "refused" (2); else every difference (1); else the linked lines, the checked lines, the
// read-by-the-reviewers lines, the leftover scan's report lines, and the counts (0).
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

// textRegenerationCeiling bounds one text entry's go test run (rule R), as goldenRegenerationCeiling bounds rule G's.
const textRegenerationCeiling = 300 * time.Second

// errTextRegenerationCeiling is the cause a go test run past textRegenerationCeiling is stopped with.
var errTextRegenerationCeiling = errors.New("go test did not finish under the ceiling")

// afterTreeRefusals are the after side's regeneration checks in tree: rule G's check 1 when
// api/exports.golden changed, with the after side's registry; then rule R for each text entry, in map order, from
// the before side's bytes of its file.
func afterTreeRefusals(tree string, before, after side, m *renameMap) []string {
	var refused []string
	if slices.Contains(after.changed, goldenPath) && after.tracked[goldenPath] {
		registry, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(registryPath)))
		if err != nil {
			refused = append(refused, goldenNotRegeneratedRefusal+": "+err.Error())
		} else if refusal := goldenRegenerationRefusal(tree, registry); refusal != "" {
			refused = append(refused, refusal)
		}
	}
	for i, text := range m.text {
		if refusal := textRegenerationRefusal(tree, i, text, before); refusal != "" {
			refused = append(refused, refusal)
		}
	}
	return refused
}

// textRegenerationRefusal is rule R for text[i], in tree, dir the nearest parent of the file holding Go files, under
// the gate's Go environment and textRegenerationCeiling: go test -list '^<test>$' ./<dir> prints the line <test>; then,
// with the file's before bytes in its place (deleted when the before side lacks it), go test -count=1 -v -run
// '^<test>$' ./<dir> <flag> exits 0 with the line "--- PASS: <test> (…)"; then the file holds the after bytes and git
// status --porcelain is what it was before the run. The after bytes are put back on every path. It returns "" when all
// hold, else the refusal; a failed run adds its first line after ": ".
func textRegenerationRefusal(tree string, i int, text textFile, before side) (refusal string) {
	dir := "./" + nearestGoDir(tree, text.file)
	if missing := missingTestRefusal(tree, dir, text.test); missing != "" {
		return fmt.Sprintf("text[%d]: %s", i, missing)
	}
	name := filepath.Join(tree, filepath.FromSlash(text.file))
	data, err := os.ReadFile(name)
	committed := textBytes{data: data, held: err == nil}
	defer func() {
		if err := putTextBytes(name, committed); err != nil && refusal == "" {
			refusal = fmt.Sprintf("text[%d]: %s could not be put back: %v", i, text.file, err)
		}
	}()
	return regenerationRefusal(tree, i, text, beforeTextBytes(before, text.file, committed), committed)
}

// textBytes are a file's bytes, and whether the file is there at all.
type textBytes struct {
	data []byte
	held bool
}

// regenerationRefusal is rule R's run for text[i] once its test exists: with the before bytes at the file, the
// passing run of notPassedRefusal, then the committed bytes at the file and git status --porcelain unchanged.
func regenerationRefusal(tree string, i int, text textFile, beforeText, committed textBytes) string {
	what := text.test
	if text.flag != "" {
		what += " " + text.flag
	}
	refusal := fmt.Sprintf("text[%d]: %s is not what %s writes", i, text.file, what)
	statusBefore, err := git(tree, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return refusal + ": " + err.Error()
	}
	name := filepath.Join(tree, filepath.FromSlash(text.file))
	if err := putTextBytes(name, beforeText); err != nil {
		return refusal + ": " + err.Error()
	}
	if notRun := notPassedRefusal(tree, "./"+nearestGoDir(tree, text.file), text); notRun != "" {
		return fmt.Sprintf("text[%d]: %s", i, notRun)
	}
	statusAfter, err := git(tree, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return refusal + ": " + err.Error()
	}
	written, err := os.ReadFile(name)
	if !bytes.Equal(statusBefore, statusAfter) || (err == nil) != committed.held || !bytes.Equal(written, committed.data) {
		return refusal
	}
	return ""
}

// beforeTextBytes are file's bytes at the before side. A file tracked there but not loaded is unchanged and not text
// (loadTrackedFiles), so its before bytes are the committed ones.
func beforeTextBytes(before side, file string, committed textBytes) textBytes {
	if data, held := before.files[file]; held || !before.tracked[file] {
		return textBytes{data: data, held: held}
	}
	return committed
}

// notPassedRefusal is "<test> did not run" unless go test -count=1 -v -run '^<test>$' <dir> <flag> in tree exits 0
// with the line "--- PASS: <test> (…)"; a failed run adds its first line after ": ".
func notPassedRefusal(tree, dir string, text textFile) string {
	// The package precedes the flag: go test passes an unknown flag and everything after it to the test binary.
	args := []string{"test", "-count=1", "-v", "-run", "^" + text.test + "$", dir}
	if text.flag != "" {
		args = append(args, text.flag)
	}
	output, err := goInTree(tree, args...)
	if err != nil {
		return text.test + " did not run: " + err.Error()
	}
	if !hasLine(output, func(line string) bool {
		rest, passed := strings.CutPrefix(line, "--- PASS: "+text.test+" (")
		return passed && strings.HasSuffix(rest, ")")
	}) {
		return text.test + " did not run"
	}
	return ""
}

// missingTestRefusal is "<test> is not a test of <dir>" unless go test -list '^<test>$' <dir> in tree prints the line
// <test>; a failed listing adds its first line after ": ".
func missingTestRefusal(tree, dir, test string) string {
	refusal := fmt.Sprintf("%s is not a test of %s", test, dir)
	output, err := goInTree(tree, "test", "-count=1", "-list", "^"+test+"$", dir)
	if err != nil {
		return refusal + ": " + err.Error()
	}
	if !hasLine(output, func(line string) bool { return line == test }) {
		return refusal
	}
	return ""
}

// hasLine reports whether a line of output, its line ending dropped, satisfies matches.
func hasLine(output string, matches func(string) bool) bool {
	for line := range strings.Lines(output) {
		if matches(strings.TrimRight(line, "\r\n")) {
			return true
		}
	}
	return false
}

// putTextBytes writes text's bytes at name when it is held, keeping the file's mode (0o644 for a new file), else
// removes name; a file already absent is no error.
func putTextBytes(name string, text textBytes) error {
	if !text.held {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(name); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, text.data, mode)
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
// textRegenerationCeiling, and returns its combined output; a failure is the first output line that is not a -v
// progress line ("=== "), or the ceiling's cause.
func goInTree(tree string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeoutCause(context.Background(), textRegenerationCeiling, errTextRegenerationCeiling)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = tree
	cmd.Env = append(cmd.Environ(), "PWD="+tree,
		"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	if err == nil {
		return string(output), nil
	}
	if cause := context.Cause(ctx); cause != nil {
		return string(output), cause
	}
	for line := range strings.Lines(string(output)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "=== ") {
			return string(output), errors.New(line)
		}
	}
	return string(output), err
}
