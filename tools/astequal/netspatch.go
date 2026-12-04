package main

import (
	"cmp"
	"strconv"
	"strings"
)

// netsPatchHunk is one hunk: its file (the +++ path), its header line and its old and new blocks.
type netsPatchHunk struct{ path, header, old, new string }

// readNetsPatch reads a patch's hunks as gate/bench/mutate.py does but without trusting the counts (a body
// runs while lines start ' ', '-', '+' or are blank), so a rewrapped block reads whole; frame is the rest.
func readNetsPatch(patch string) (hunks []netsPatchHunk, frame string) {
	lines, path, inHunk := strings.SplitAfter(patch, "\n"), "", false
	for k, line := range lines {
		switch {
		case isNetsPatchFileHeader(lines, k):
			if marker, _, headerPath, _ := splitNetsPatchHeader(line); marker == "+++ " {
				path = headerPath
			}
			frame, inHunk = frame+line, false
		case netsHunkHeader.MatchString(line):
			hunks, inHunk = append(hunks, netsPatchHunk{path: path, header: strings.TrimSuffix(line, "\n")}), true
		case inHunk && line != "" && strings.ContainsAny(line[:1], " -+\n"):
			hunks[len(hunks)-1].addBodyLine(line)
		default:
			frame += line
		}
	}
	return hunks, frame
}

func (h *netsPatchHunk) addBodyLine(line string) {
	tag, body := line[:1], line[1:]
	if line == "\n" { // an editor may strip a blank context line
		tag, body = " ", "\n"
	}
	if tag != "+" {
		h.old += body
	}
	if tag != "-" {
		h.new += body
	}
}

// isNetsPatchFileHeader reports a --- line followed by a +++ line, or that +++ line.
func isNetsPatchFileHeader(lines []string, k int) bool {
	return strings.HasPrefix(lines[k], "--- ") && k+1 < len(lines) && strings.HasPrefix(lines[k+1], "+++ ") ||
		strings.HasPrefix(lines[k], "+++ ") && k > 0 && strings.HasPrefix(lines[k-1], "--- ")
}

// splitNetsPatchHeader splits a ---/+++ line into its marker, its a/ or b/ prefix, its path and the rest.
func splitNetsPatchHeader(line string) (marker, prefix, path, tail string) {
	marker, path = line[:4], line[4:]
	if strings.HasPrefix(path, "a/") || strings.HasPrefix(path, "b/") {
		prefix, path = path[:2], path[2:]
	}
	if k := strings.IndexAny(path, "\t\n"); k >= 0 {
		path, tail = path[:k], path[k:]
	}
	return marker, prefix, path, tail
}

// netsHunkCounts reads the old and new counts (1 when omitted) of a header readNetsPatch matched.
func netsHunkCounts(header string) (oldCount, newCount int) {
	match := netsHunkHeader.FindStringSubmatch(header)
	oldCount, _ = strconv.Atoi(cmp.Or(match[2], "1"))
	newCount, _ = strconv.Atoi(cmp.Or(match[4], "1"))
	return oldCount, newCount
}

// netsPatchTokenText is what the token rule reads of a patch: its frame, then each hunk's context (git's enclosing
// function line, after the header's closing @@; the numbers are the hunk rule's, compareHunkHeaders), old block and new
// block, the line tags left out; a newline joins them, so the last word of one never merges with the first word of the
// next.
func netsPatchTokenText(patch string) string {
	hunks, frame := readNetsPatch(patch)
	texts := []string{frame}
	for _, hunk := range hunks {
		context := strings.TrimPrefix(hunk.header, netsHunkHeader.FindString(hunk.header))
		texts = append(texts, context, hunk.old, hunk.new)
	}
	return strings.Join(texts, "\n")
}
