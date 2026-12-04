package main

import (
	"bytes"
	"path"
	"slices"
	"strings"
)

// The moved-file needle kinds of the pattern and fragment rule: a glob pattern or a word fragment can still name a
// moved file by its old base name.
const (
	leftoverPattern  = "pattern"  // a glob pattern whose match a move changes
	leftoverFragment = "fragment" // a word-boundary fragment of the old base name the new one does not share
)

// patternMatchDiffers reports whether a glob name pattern (path.Match's rules) matches exactly one of two base names;
// a malformed pattern matches no name.
func patternMatchDiffers(pattern, oldBase, newBase string) bool {
	matchesOld, errOld := path.Match(pattern, oldBase)
	matchesNew, errNew := path.Match(pattern, newBase)
	return (matchesOld && errOld == nil) != (matchesNew && errNew == nil)
}

// patternForm is a moved file's base-name change as a pattern needle: its text the old base name, newBase the new.
// ok is false when the move keeps the base name.
func patternForm(move pathMove) (form movePathForm, ok bool) {
	from, to := path.Base(move.from), path.Base(move.to)
	if from == to {
		return movePathForm{}, false
	}
	return movePathForm{needle: leftoverNeedle{text: from, kind: leftoverPattern, movedFrom: move.from, newBase: to},
		to: to}, true
}

// fragmentForms are the word-boundary fragments of a moved file's old base name its new one does not share, each a
// fragment needle paired with the new base name; never the old base name, its stem, ".go"/".py" alone, "_" or "-".
func fragmentForms(move pathMove) []movePathForm {
	from, to := path.Base(move.from), path.Base(move.to)
	if from == to {
		return nil
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(from, ".go"), ".py")
	var forms []movePathForm
	for _, fragment := range boundaryFragments(from, stem, to) {
		if fragment == "" || fragment == stem || slices.Contains([]string{".go", ".py", "_", "-"}, fragment) ||
			slices.ContainsFunc(forms, func(f movePathForm) bool { return f.needle.text == fragment }) {
			continue
		}
		forms = append(forms, movePathForm{needle: leftoverNeedle{text: fragment, kind: leftoverFragment,
			movedFrom: move.from, newBase: to}, to: to})
	}
	return forms
}

// boundaryFragments are the old base name's suffixes starting with '_' or '-' or right after one ("_out.go",
// "out.go") the new base name does not end with, and the old stem's prefixes ending with '_' or '-' or right before
// one ("zz_", "zz") the new base name does not start with.
func boundaryFragments(from, stem, to string) []string {
	var fragments []string
	for i := range len(from) {
		if from[i] != '_' && from[i] != '-' {
			continue
		}
		if !strings.HasSuffix(to, from[i:]) {
			fragments = append(fragments, from[i:], from[i+1:])
		}
		if i < len(stem) && !strings.HasPrefix(to, stem[:i+1]) {
			fragments = append(fragments, stem[:i+1], stem[:i])
		}
	}
	return fragments
}

// isGlobTokenByte is a byte of a glob pattern token: a name byte, '/', a metacharacter or a class's or escape's byte.
func isGlobTokenByte(c byte) bool {
	return isPathNameByte(c) || strings.IndexByte(`/*?[]^!\`, c) >= 0
}

// globTokens are the spans of s's glob pattern tokens: each maximal run of glob token bytes holding '*', '?' or '['.
func globTokens(s string) []byteRange {
	var spans []byteRange
	for i := 0; i < len(s); {
		if !isGlobTokenByte(s[i]) {
			i++
			continue
		}
		start := i
		for i < len(s) && isGlobTokenByte(s[i]) {
			i++
		}
		if strings.ContainsAny(s[start:i], "*?[") {
			spans = append(spans, byteRange{start, i})
		}
	}
	return spans
}

// patternSpans are the spans of s's glob pattern tokens whose name pattern (after the last '/') matches exactly one
// of the move's old and new base names, the spelled directory agreeing with the old one as baseNameOccurrences reads
// it.
func patternSpans(s string, nd leftoverNeedle) []byteRange {
	var spans []byteRange
	for _, span := range globTokens(s) {
		name := span.start + strings.LastIndexByte(s[span.start:span.end], '/') + 1
		if patternMatchDiffers(s[name:span.end], nd.text, nd.newBase) &&
			sameTrailingSegments(spelledDirectory(s, name), path.Dir(nd.movedFrom)) {
			spans = append(spans, span)
		}
	}
	return spans
}

// fragmentSpans are the spans where s holds the fragment as a whole string: all of s, or one quote byte on each side.
func fragmentSpans(s, fragment string) []byteRange {
	var spans []byteRange
	for i := 0; ; {
		j := strings.Index(s[i:], fragment)
		if j < 0 {
			return spans
		}
		j += i
		i = j + 1
		end := j + len(fragment)
		whole := j == 0 && end == len(s)
		if whole || j > 0 && end < len(s) && s[j-1] == s[end] && strings.IndexByte("\"'`", s[end]) >= 0 {
			spans = append(spans, byteRange{j, end})
		}
	}
}

// needleSpans are a needle's occurrences in s as spans: a pattern's and a fragment's by their own rules, any other
// needle's at needleOccurrences' offsets, its text long.
func needleSpans(s string, nd leftoverNeedle) []byteRange {
	switch nd.kind {
	case leftoverPattern:
		return patternSpans(s, nd)
	case leftoverFragment:
		return fragmentSpans(s, nd.text)
	}
	var spans []byteRange
	for _, at := range needleOccurrences(s, nd) {
		spans = append(spans, byteRange{at, at + len(nd.text)})
	}
	return spans
}

// formCovered reports whether the after text's token at a form's occurrence is the move's new form: the new form
// itself, or for a pattern one whose matches of the two names are the old token's swapped, or for a fragment a
// fragment of the new base name the old one does not share.
func formCovered(form movePathForm, oldToken, newToken string) bool {
	switch form.needle.kind {
	case leftoverPattern:
		oldBase, newBase := form.needle.text, form.needle.newBase
		return strings.ContainsAny(newToken, "*?[") &&
			matchesName(newToken, newBase) == matchesName(oldToken, oldBase) &&
			matchesName(newToken, oldBase) == matchesName(oldToken, newBase)
	case leftoverFragment:
		reverse := pathMove{from: path.Join(path.Dir(form.needle.movedFrom), form.needle.newBase),
			to: path.Join(path.Dir(form.needle.movedFrom), form.needle.text)}
		return slices.ContainsFunc(fragmentForms(reverse), func(f movePathForm) bool { return f.needle.text == newToken })
	}
	return newToken == form.to
}

// matchesName reports whether a token's name pattern (after its last '/') matches a base name; malformed matches none.
func matchesName(token, base string) bool {
	matched, err := path.Match(token[strings.LastIndexByte(token, '/')+1:], base)
	return matched && err == nil
}

// spans are a needle's spans in s (needleSpans) less the pattern tokens written for the new name.
func (f leftoverFile) spans(s string, nd leftoverNeedle) []byteRange {
	return slices.DeleteFunc(needleSpans(s, nd), func(span byteRange) bool {
		return f.writtenForNewName(nd, s[span.start:span.end])
	})
}

// writtenForNewName reports whether a pattern token matching the new base name but not the old one is absent from the
// file's before side: the change wrote it for the moved file (a literal turning "*_out.go" into "*_handoff.go"), so
// no query the before side ran changes its match. A token the before side holds too is a file entering it.
func (f leftoverFile) writtenForNewName(nd leftoverNeedle, token string) bool {
	return nd.kind == leftoverPattern && matchesName(token, nd.newBase) && !bytes.Contains(f.before, []byte(token))
}
