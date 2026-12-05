package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const coveredUsage = "usage: astequal -covered <map.json> <before-rev> [<after-rev>]"

// coveredRunCeiling bounds one go test run of the covered form.
const coveredRunCeiling = 15 * time.Minute

// runCovered is K2-del's covered-statement form, astequal -covered <map.json> <before-rev> [<after-rev>]: each Go
// removal with a covered proof, its package's covered blocks compared at both sides.
func runCovered(dir string, args []string, stdout, stderr io.Writer) int {
	return runCoveredWith(dir, args, stdout, stderr, coveredRunCeiling)
}

// runCoveredWith is runCovered with each go test run bounded by timeout.
func runCoveredWith(dir string, args []string, stdout, stderr io.Writer, timeout time.Duration) int {
	if len(args) < 2 || len(args) > 3 {
		_, _ = fmt.Fprintln(stderr, coveredUsage)
		return 2
	}
	mapPath, revs := path.Clean(args[0]), [2]string{args[1], ""}
	if len(args) == 3 {
		revs[1] = args[2]
	}
	printed, differ, refused, err := coveredRevisions(dir, mapPath, revs, timeout)
	if err != nil {
		refused = append(refused, err.Error())
	}
	switch {
	case len(refused) > 0:
		return printRenameVerdict(verdict{refused: refused}, stdout)
	case len(differ) > 0:
		return printRenameVerdict(verdict{differ: differ}, stdout)
	}
	for _, line := range printed {
		_, _ = fmt.Fprintln(stdout, "astequal:", line)
	}
	return 0
}

// coveredRevisions loads the map as -renames does, takes the package directories of its Go removals with a covered
// proof, refuses a changed production file, and compares each directory's covered sets, two go test runs a side.
func coveredRevisions(dir, mapPath string, revs [2]string, timeout time.Duration) (
	printed, differ, refused []string, err error) {
	module, dirs, refused, err := coveredScope(dir, mapPath, revs)
	if err != nil || len(refused) > 0 {
		return nil, nil, refused, err
	}
	profiles, refused, err := coveredProfiles(dir, dirs, revs, timeout)
	if err != nil || len(refused) > 0 {
		return nil, nil, refused, err
	}
	for _, d := range dirs {
		p, df, r := coveredVerdict(d, profiles[0][d], profiles[1][d], module, [2]string{revs[0], revisionName(revs[1])})
		printed, differ, refused = append(printed, p...), append(differ, df...), append(refused, r...)
	}
	return printed, differ, refused, nil
}

// coveredScope verifies both revisions, loads the map from the after side, and returns the module path and the
// covered removals' directories; a map with none, or a commit changing a production .go file, is refused.
func coveredScope(dir, mapPath string, revs [2]string) (module string, dirs, refused []string, err error) {
	if err := verifyRevisions(dir, revs); err != nil {
		return "", nil, nil, err
	}
	changed, err := changedPaths(dir, revs[0], revs[1])
	if err != nil {
		return "", nil, nil, err
	}
	m, refused, err := loadRenameMap(dir, mapPath, revs[0], revs[1], changed)
	if err != nil || len(refused) > 0 {
		return "", nil, refused, err
	}
	if module, err = modulePathAt(dir); err != nil {
		return "", nil, nil, err
	}
	if dirs = coveredDirs(m, module); len(dirs) == 0 {
		return "", nil, []string{"the map has no Go removal with a covered proof"}, nil
	}
	for _, p := range changed {
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			refused = append(refused, fmt.Sprintf("covered: %s is not a test file; a removal changes test files only", p))
		}
	}
	return module, dirs, refused, nil
}

// verifyRevisions checks that each revision but the work tree ("") names a commit.
func verifyRevisions(dir string, revs [2]string) error {
	for _, rev := range revs {
		if rev == "" {
			continue
		}
		if _, err := git(dir, "rev-parse", "--verify", rev+"^{commit}"); err != nil {
			return err
		}
	}
	return nil
}

// coveredDirs are the module-relative package directories of the map's Go removals with a covered proof, sorted.
func coveredDirs(m *renameMap, module string) []string {
	dirs := map[string]bool{}
	for _, r := range m.removed {
		if id, ok := parseTestID(r.id); ok && id.lang == "go" && r.covered == "unchanged" {
			dirs[moduleDir(module, id.pkg)] = true
		}
	}
	return slices.Sorted(maps.Keys(dirs))
}

// modulePathAt is the module path go.mod at dir declares.
func modulePathAt(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", errors.New("covered: go.mod declares no module")
}

// coveredProfiles runs go test twice for each directory in each side's tree: profiles[side][dir] holds the two
// profiles.
func coveredProfiles(repo string, dirs []string, revs [2]string, timeout time.Duration) (
	profiles [2]map[string][2][]byte, refused []string, err error) {
	for s, rev := range revs {
		tree, cleanup, err := revisionTree(repo, rev)
		if err != nil {
			return profiles, nil, err
		}
		profiles[s], refused, err = runSideProfiles(tree, []string{"before", "after"}[s], revisionName(rev), dirs, timeout)
		cleanup()
		if err != nil || len(refused) > 0 {
			return profiles, refused, err
		}
	}
	return profiles, nil, nil
}

// runSideProfiles runs each directory's tests twice in tree, the profiles written to a temporary directory as
// <side>-<k>.out.
func runSideProfiles(tree, sideName, revName string, dirs []string, timeout time.Duration) (
	map[string][2][]byte, []string, error) {
	tmp, err := os.MkdirTemp("", "astequal-covered-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	profiles := map[string][2][]byte{}
	for _, d := range dirs {
		var two [2][]byte
		for k := range 2 {
			out := filepath.Join(tmp, fmt.Sprintf("%s-%d.out", sideName, k+1))
			if refusal := runCoverTest(tree, d, out, revName, timeout); refusal != "" {
				return nil, []string{refusal}, nil
			}
			if two[k], err = os.ReadFile(out); err != nil {
				return nil, nil, err
			}
		}
		profiles[d] = two
	}
	return profiles, nil, nil
}

// runCoverTest runs go test -count=1 -covermode=set -coverpkg=./... -coverprofile=<out> ./<d> in tree; "" when it
// exits 0, else the refusal naming its exit and its output's last 20 lines, or its timeout.
func runCoverTest(tree, d, out, revName string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	pkg := "./" + d
	if d == "." {
		pkg = "."
	}
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-covermode=set", "-coverpkg=./...",
		"-coverprofile="+out, pkg)
	cmd.Dir = tree
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	at := fmt.Sprintf("covered: go test ./%s at %s", strings.TrimPrefix(d, "./"), revName)
	switch {
	case ctx.Err() != nil:
		return fmt.Sprintf("%s: timed out after %s", at, shortDuration(timeout))
	case err != nil:
		var exitErr *exec.ExitError
		code := -1
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		}
		return fmt.Sprintf("%s: exit %d: %s", at, code, lastLines(output, 20))
	}
	return ""
}

// shortDuration prints a whole number of minutes as <n>m and any other duration as Go does.
func shortDuration(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%dm", d/time.Minute)
	}
	return d.String()
}

// lastLines is the last n lines of output, joined by " | ".
func lastLines(output []byte, n int) string {
	lines := strings.Split(strings.TrimRight(string(output), "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], " | ")
}

// coverLine is one block of a cover profile: <import path>/<file>:<l1>.<c1>,<l2>.<c2> <statements> <count>.
var coverLine = regexp.MustCompile(`^(.+):([0-9]+\.[0-9]+,[0-9]+\.[0-9]+) ([0-9]+) ([0-9]+)$`)

// coveredVerdict compares the covered sets of one package's tests: two profiles per side, each set taken from the
// blocks with a count above zero; an unstable side is refused, unequal sides differ, equal sides print their count.
func coveredVerdict(dir string, before, after [2][]byte, module string, revs [2]string) (
	printed, differ, refused []string) {
	sets, refused := coveredSets(dir, [2][2][]byte{before, after}, module, revs)
	if len(refused) > 0 {
		return nil, nil, refused
	}
	b, a := sets[0], sets[1]
	for _, block := range slices.Sorted(maps.Keys(b)) {
		if !a[block] {
			differ = append(differ, fmt.Sprintf("covered: %s: - %s", dir, block))
		}
	}
	for _, block := range slices.Sorted(maps.Keys(a)) {
		if !b[block] {
			differ = append(differ, fmt.Sprintf("covered: %s: + %s", dir, block))
		}
	}
	if len(differ) > 0 {
		return nil, differ, nil
	}
	return []string{fmt.Sprintf("covered: %s: %d blocks covered at both sides", dir, len(b))}, nil, nil
}

// coveredSets parses each side's two profiles and returns each side's set when its two runs agree; a profile that does
// not parse, or a side whose runs differ, is refused.
func coveredSets(dir string, sides [2][2][]byte, module string, revs [2]string) ([2]map[string]bool, []string) {
	var sets [2][2]map[string]bool
	var refused []string
	for s, side := range sides {
		for k, p := range side {
			name := fmt.Sprintf("%s-%d.out", []string{"before", "after"}[s], k+1)
			var refusal string
			if sets[s][k], refusal = coveredSet(p, module, name); refusal != "" {
				refused = append(refused, refusal)
			}
		}
	}
	if len(refused) > 0 {
		return [2]map[string]bool{}, refused
	}
	for s := range 2 {
		if n := symmetricDifference(sets[s][0], sets[s][1]); n > 0 {
			refused = append(refused, fmt.Sprintf("covered: %s: the covered set differs between two runs at %s (%d "+
				"blocks); the covered-statement form cannot prove this removal; use plants", dir, revs[s], n))
		}
	}
	return [2]map[string]bool{sets[0][0], sets[1][0]}, refused
}

// coveredSet parses a cover profile named name: its first line mode: set, then one block a line; the set holds
// <repo path>:<span> of each block with a count above zero; a line that does not parse is the refusal.
func coveredSet(profile []byte, module, name string) (map[string]bool, string) {
	set := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(profile))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if n == 1 {
			if line != "mode: set" {
				return nil, fmt.Sprintf("covered: %s:%d: not a cover profile line", name, n)
			}
			continue
		}
		m := coverLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Sprintf("covered: %s:%d: not a cover profile line", name, n)
		}
		if m[4] != "0" {
			set[strings.TrimPrefix(m[1], module+"/")+":"+m[2]] = true
		}
	}
	return set, ""
}

// symmetricDifference counts the blocks in one set and not the other.
func symmetricDifference(x, y map[string]bool) int {
	n := 0
	for k := range x {
		if !y[k] {
			n++
		}
	}
	for k := range y {
		if !x[k] {
			n++
		}
	}
	return n
}
