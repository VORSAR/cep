package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// modeRefusals refuses each path present at both before and after ("" is the work tree) whose git mode differs (an
// executable bit, a symbolic link): "<path>: its mode changed (<before> → <after>); a rename never changes one", in
// git's path order; a file the map moves has its before path's mode and its after path's, named by the after path. Any
// other path on one side only is unpairedPaths' to judge.
func modeRefusals(repo, before, after string, m *renameMap) ([]string, error) {
	diff := []string{"diff", "--raw", "--no-renames", "-z", before}
	if after != "" {
		diff = append(diff, after)
	}
	raw, err := git(repo, diff...)
	if err != nil {
		return nil, err
	}
	var refused []string
	for _, c := range pairMovedModes(repo, rawModeChanges(raw), after, m) {
		if c.before != c.after && c.before != absentMode && c.after != absentMode {
			refused = append(refused, fmt.Sprintf("%s: its mode changed (%s → %s); a rename never changes one", c.path,
				c.before, c.after))
		}
	}
	return refused, nil
}

// pairMovedModes gives each moved file's after path its before path's mode, the untracked moved files included.
func pairMovedModes(repo string, changes []modeChange, after string, m *renameMap) []modeChange {
	movedFrom := map[string]string{} // a moved file's after path → its mode at before
	for _, c := range changes {
		if to := movedPath(c.path, m); to != c.path && c.after == absentMode {
			movedFrom[to] = c.before
		}
	}
	changes = append(changes, untrackedMoves(repo, changes, movedFrom, after)...)
	for i, c := range changes {
		if from, isMoved := movedFrom[c.path]; isMoved && c.before == absentMode {
			changes[i].before = from
		}
	}
	return changes
}

// absentMode is git's mode of a path that is not there.
const absentMode = "000000"

// rawModeChanges decodes git diff --raw --no-renames -z.
func rawModeChanges(raw []byte) []modeChange {
	var changes []modeChange
	entry := "" // ":<mode> <mode> <hash> <hash> <status>", whose path is the next field
	for field := range bytes.SplitSeq(raw, []byte{0}) {
		if entry == "" {
			entry = string(field)
			continue
		}
		modes := strings.Fields(strings.TrimPrefix(entry, ":"))
		entry = ""
		changes = append(changes, modeChange{path: string(field), before: modes[0], after: modes[1]})
	}
	return changes
}

// modeChange is one path's git mode at each side, absentMode where it is not there.
type modeChange struct{ path, before, after string }

// untrackedMoves are the moved files git diff does not list when the after side is the work tree (after ""): a file
// git does not track yet, with the mode git would give it.
func untrackedMoves(repo string, changes []modeChange, movedFrom map[string]string, after string) []modeChange {
	if after != "" {
		return nil
	}
	var untracked []modeChange
	for _, to := range slices.Sorted(maps.Keys(movedFrom)) {
		if slices.ContainsFunc(changes, func(c modeChange) bool { return c.path == to }) {
			continue
		}
		info, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(to)))
		if err != nil {
			continue // absent: the compare refuses or differs
		}
		mode := "100644"
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			mode = "120000"
		case info.Mode()&0o100 != 0:
			mode = "100755"
		}
		untracked = append(untracked, modeChange{path: to, before: absentMode, after: mode})
	}
	return untracked
}

// workTreeTextRefusals refuses every text entry when the after side is the work tree (after ""): rule R writes the
// before bytes into the after side's tree and runs a test that writes there, never in the user's own files.
func workTreeTextRefusals(after string, m *renameMap) []string {
	if after != "" {
		return nil
	}
	var refused []string
	for i := range m.text {
		refused = append(refused, fmt.Sprintf("text[%d]: rule R needs a committed after side", i))
	}
	return refused
}
