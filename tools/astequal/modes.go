package main

import (
	"bytes"
	"fmt"
	"strings"
)

// modeRefusals refuses each path present at both before and after ("" is the work tree) whose git mode differs (an
// executable bit, a symbolic link): "<path>: its mode changed (<before> → <after>); a rename never changes one", in
// git's path order. A path on one side only is unpairedPaths' to judge.
func modeRefusals(repo, before, after string) ([]string, error) {
	diff := []string{"diff", "--raw", "--no-renames", "-z", before}
	if after != "" {
		diff = append(diff, after)
	}
	raw, err := git(repo, diff...)
	if err != nil {
		return nil, err
	}
	var refused []string
	entry := "" // ":<mode> <mode> <hash> <hash> <status>", whose path is the next field
	for field := range bytes.SplitSeq(raw, []byte{0}) {
		text := string(field)
		if entry == "" {
			entry = text
			continue
		}
		modes := strings.Fields(strings.TrimPrefix(entry, ":"))
		entry = ""
		const absent = "000000"
		if modes[0] != modes[1] && modes[0] != absent && modes[1] != absent {
			refused = append(refused, fmt.Sprintf("%s: its mode changed (%s → %s); a rename never changes one", text,
				modes[0], modes[1]))
		}
	}
	return refused, nil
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
