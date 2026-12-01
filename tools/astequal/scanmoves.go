package main

import (
	"path"
	"strings"
)

// baseNameForm is a moved file's old base name as a leftover needle of kind string, paired with its new base name:
// a file name is no common word, so it is searched in every file's string segments (never a comment), where a path
// built from segments spells it (design note §2.10, the third break-it's E-1). ok is false when the move keeps the
// base name, which then names the moved file still.
func baseNameForm(move pathMove) (form movePathForm, ok bool) {
	from, to := path.Base(move.from), path.Base(move.to)
	if from == to {
		return movePathForm{}, false
	}
	return movePathForm{needle: leftoverNeedle{text: from, kind: leftoverString, movedFrom: move.from}, to: to}, true
}

// stemForm is a moved .go file's old stem (its base name without ".go") as a leftover needle of kind string, paired
// with its new stem (the new base name without ".go"): a path built from the stem ("router_in" + ".go") spells it as
// a whole token, searched where and as the base name is (baseNameOccurrences; an import path is no bare segment, so
// `import "sync"` is no hit for a sync.go move), so it cannot go stale unseen (the owner's decision of 2026-12-01,
// WA-2). ok is false unless the old path ends in ".go" and the stem changes.
func stemForm(move pathMove) (form movePathForm, ok bool) {
	from, isGo := strings.CutSuffix(path.Base(move.from), ".go")
	to := strings.TrimSuffix(path.Base(move.to), ".go")
	if !isGo || from == "" || from == to {
		return movePathForm{}, false
	}
	return movePathForm{needle: leftoverNeedle{text: from, kind: leftoverString, movedFrom: move.from}, to: to}, true
}

// needleOccurrences are the offsets of a needle in s: a moved file's base name as a whole path segment
// (baseNameOccurrences), any other needle as a whole word.
func needleOccurrences(s string, nd leftoverNeedle) []int {
	if nd.movedFrom != "" {
		return baseNameOccurrences(s, nd.text, path.Dir(nd.movedFrom))
	}
	return wordOccurrences(s, nd.text)
}

// isPathNameByte is a byte of a file or directory name: a word byte, '.' or '-'.
func isPathNameByte(c byte) bool { return isWordByte(c) || c == '.' || c == '-' }

// baseNameOccurrences are the offsets of base in s as a whole path segment: no name byte touches either end, and a
// directory spelled before it (the run of name bytes and '/' up to it, without a leading "./") and the moved file's
// old directory dir end in the same whole segments, so another directory's file of that name is no occurrence.
func baseNameOccurrences(s, base, dir string) []int {
	var at []int
	for i := 0; ; {
		j := strings.Index(s[i:], base)
		if j < 0 {
			return at
		}
		j += i
		i = j + 1
		end := j + len(base)
		if j > 0 && isPathNameByte(s[j-1]) || end < len(s) && isPathNameByte(s[end]) {
			continue
		}
		if sameTrailingSegments(spelledDirectory(s, j), dir) {
			at = append(at, j)
		}
	}
}

// spelledDirectory is the directory s spells just before offset j: the run of name bytes and '/' ending there,
// without its trailing '/', then one leading '/' (the run starts the segment or follows a byte outside it, so a
// leading '/' joins a computed or unknown part: x + "/p/z.go", f"{x}/canary/sorter.py"), then a leading "./";
// "" when nothing known precedes (a whole token, a computed part).
func spelledDirectory(s string, j int) string {
	start := j
	for start > 0 && (isPathNameByte(s[start-1]) || s[start-1] == '/') {
		start--
	}
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(s[start:j], "/"), "/"), "./")
}

// sameTrailingSegments reports whether one directory is the other or ends in it as whole segments, the spelled one
// read by knownDirectory; an empty directory, or one a ".." leaves unknown, agrees with every directory.
func sameTrailingSegments(spelled, dir string) bool {
	spelled, known := knownDirectory(spelled)
	if !known || spelled == "" || dir == "." || spelled == dir {
		return true
	}
	return strings.HasSuffix(spelled, "/"+dir) || strings.HasSuffix(dir, "/"+spelled)
}

// knownDirectory is a spelled directory with its empty and "." segments dropped and each ".." taking back the
// segment before it; known is false when a ".." climbs above what the string spells, so the directory is relative to
// a place the proof cannot know (a test's own directory, a working directory): os.ReadFile("../data/sample.go").
func knownDirectory(spelled string) (string, bool) {
	var kept []string
	for _, segment := range strings.Split(spelled, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(kept) == 0 {
				return "", false
			}
			kept = kept[:len(kept)-1]
		default:
			kept = append(kept, segment)
		}
	}
	return strings.Join(kept, "/"), true
}
