package main

import (
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// renamesUsage is the rename mode's usage line (design note §2.1).
const renamesUsage = "usage: astequal -renames <map.json> <before-rev> [<after-rev>]"

// mapNotInCommitRefusal is §2.12 item 10's refusal for a map the after side does not add.
const mapNotInCommitRefusal = "the map is not in the commit"

// runRenames is the rename mode, astequal -renames <map.json> <before-rev> [<after-rev>] (design note §2.1): the
// after side is <after-rev>, or the work tree at dir when it is absent. An error (a revision that names no commit,
// go list, a type error) prints on stderr with exit 2; the verdict prints on stdout as printRenameVerdict says.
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
		_, _ = fmt.Fprintln(stderr, "astequal:", err)
		return 2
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

// compareRevisionSides loads both sides with one file set, each with the changed paths, and compares them under the
// map; the nothing-compared refusal names the two revisions (§2.12 item 10).
func compareRevisionSides(dir, before, after string, m *renameMap, changed []string) (verdict, error) {
	fset := token.NewFileSet()
	b, cleanupBefore, err := loadRevisionSide(dir, before, fset)
	if err != nil {
		return verdict{}, err
	}
	defer cleanupBefore()
	a, cleanupAfter, err := loadRevisionSide(dir, after, fset)
	if err != nil {
		return verdict{}, err
	}
	defer cleanupAfter()
	b.changed, a.changed = changed, changed
	v, err := compareRenamed(b, a, m, fset)
	if err != nil {
		return verdict{}, renamesErrorAt(err, b, before, revisionName(after))
	}
	for i, line := range v.refused {
		if line == nothingComparedRefusal {
			v.refused[i] = fmt.Sprintf("the map renames Go objects but no .go file differs between %s and %s; "+
				"nothing was compared", before, revisionName(after))
		}
	}
	return v, nil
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
// checked lines, and the counts (0).
func printRenameVerdict(v verdict, stdout io.Writer) int {
	var lines []string
	code := 0
	switch {
	case len(v.refused) > 0:
		lines, code = append(slices.Clone(v.refused), "refused"), 2
	case len(v.differ) > 0:
		lines, code = v.differ, 1
	default:
		lines = slices.Concat(v.linked, v.checked, []string{fmt.Sprintf(
			"%d files, %d declarations, %d identifiers equal; %d objects renamed (%d linked)",
			v.files, v.decls, v.idents, v.renamed, len(v.linked))})
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(stdout, "astequal:", line)
	}
	return code
}
