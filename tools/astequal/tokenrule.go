package main

import (
	"cmp"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// The format-directive grammars of design note §2.8 (NR-2).
const (
	goFmtFlags               = "+-# 0"
	pythonPercentFlags       = "#0- +"
	pythonPercentLengths     = "hlL"
	pythonPercentConversions = "diouxXeEfFgGcrsa"
	spacingBytes             = " \t\r\n" // a maximal run compares as one space outside format directives (DA-9)
)

// byteRange is a byte range [start, end) of a string.
type byteRange struct{ start, end int }

// formatDirective is one format directive's span and its identifier slot: the `(key)` of a
// Python %-directive or the field name of a str.format field (empty when it has none).
type formatDirective struct {
	byteRange
	identifierSlot byteRange
}

// applyTokenRule is the token rule of design note §2.8 (DA-3, NR-2, DA-9) on two decoded string
// values: after must be before with at least one identifier run renamed by pairs (old run → its
// new runs) and nothing else changed but the amount of spacing between runs outside format
// directives: there each maximal run of spaces, tabs and line breaks compares as one space, so
// spacing may change in amount, never in presence (inside a directive, as marked in either
// string, spacing must be equal byte for byte).
// A differing run is refused after a backslash or anywhere inside a format directive,
// except wholly inside an identifier slot. On refusal it returns the reason callers wrap.
func applyTokenRule(before, after string, pairs map[string][]string) (reason string, ok bool) {
	beforeRuns, beforeText := splitIdentifierRuns(before)
	afterRuns, afterText := splitIdentifierRuns(after)
	if len(beforeRuns) != len(afterRuns) {
		return "runs differ in number", false
	}
	if !renamesARun(before, after, beforeRuns, afterRuns) {
		return "renames nothing", false
	}
	for i, b := range beforeText {
		a := afterText[i]
		if collapseSpacing(before[b.start:b.end]) != collapseSpacing(after[a.start:a.end]) {
			return "text between runs differs", false
		}
	}
	marksBefore := directiveMarkedText{before, markFormatDirectives(before)}
	marksAfter := directiveMarkedText{after, markFormatDirectives(after)}
	for i, b := range beforeText {
		if reason := spacingInsideDirectiveRefusal(marksBefore, marksAfter, b, afterText[i]); reason != "" {
			return reason, false
		}
	}
	for i, b := range beforeRuns {
		if reason := differingRunRefusal(marksBefore, marksAfter, b, afterRuns[i], pairs); reason != "" {
			return reason, false
		}
	}
	return "", true
}

// renamesARun reports whether some run position holds different runs in before and after
// (fix round F-TOK rule 1: an edit that renames nothing is no rename).
func renamesARun(before, after string, beforeRuns, afterRuns []byteRange) bool {
	for i, b := range beforeRuns {
		if a := afterRuns[i]; before[b.start:b.end] != after[a.start:a.end] {
			return true
		}
	}
	return false
}

// directiveMarkedText is one side's decoded string and its format directives.
type directiveMarkedText struct {
	text       string
	directives []formatDirective
}

// differingRunRefusal checks one run position of the token rule: "" when the runs are equal, or
// differ as a pair of the map outside escapes and format directives; else the reason.
func differingRunRefusal(before, after directiveMarkedText, b, a byteRange, pairs map[string][]string) string {
	oldRun, newRun := before.text[b.start:b.end], after.text[a.start:a.end]
	if oldRun == newRun {
		return ""
	}
	if !slices.Contains(pairs[oldRun], newRun) {
		return oldRun + " → " + newRun + " is not a pair of the map"
	}
	if isAfterBackslash(before.text, b) || isAfterBackslash(after.text, a) {
		return `run after \`
	}
	if d, inside := directiveEnclosingRun(before.directives, b); inside {
		return "run inside a format directive " + before.text[d.start:d.end]
	}
	if d, inside := directiveEnclosingRun(after.directives, a); inside {
		return "run inside a format directive " + after.text[d.start:d.end]
	}
	return ""
}

// spacingInsideDirectiveRefusal compares the spacing of two texts between runs whose non-spacing
// bytes are equal: they pair one to one, so the spacing gaps between them pair too. A gap
// inside a format directive of either string must be equal byte for byte.
func spacingInsideDirectiveRefusal(before, after directiveMarkedText, b, a byteRange) string {
	bi, ai := b.start, a.start
	for {
		bGap := byteRange{bi, skipBytesOf(before.text, bi, spacingBytes)}
		aGap := byteRange{ai, skipBytesOf(after.text, ai, spacingBytes)}
		if before.text[bGap.start:bGap.end] != after.text[aGap.start:aGap.end] {
			if d, inside := directiveHoldingGap(before.directives, bGap); inside {
				return "text inside a format directive differs " + before.text[d.start:d.end]
			}
			if d, inside := directiveHoldingGap(after.directives, aGap); inside {
				return "text inside a format directive differs " + after.text[d.start:d.end]
			}
		}
		if bGap.end == b.end {
			return ""
		}
		bi, ai = bGap.end+1, aGap.end+1
	}
}

// directiveHoldingGap returns the first directive that covers a byte of the gap or, for an
// empty gap, holds the bytes on both sides of it.
func directiveHoldingGap(dirs []formatDirective, gap byteRange) (formatDirective, bool) {
	for _, d := range dirs {
		if d.start < gap.end && gap.start < d.end {
			return d, true
		}
	}
	return formatDirective{}, false
}

// splitIdentifierRuns splits s into its identifier runs ([A-Za-z_][A-Za-z0-9_]*) and the texts
// around them: len(texts) == len(runs)+1.
func splitIdentifierRuns(s string) (runs, texts []byteRange) {
	last := 0
	for i := 0; i < len(s); {
		if !isIdentifierStartByte(s[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && (isIdentifierStartByte(s[j]) || isASCIIDigit(s[j])) {
			j++
		}
		runs = append(runs, byteRange{i, j})
		texts = append(texts, byteRange{last, i})
		last, i = j, j
	}
	return runs, append(texts, byteRange{last, len(s)})
}

func isIdentifierStartByte(c byte) bool {
	return c == '_' || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

func isASCIIDigit(c byte) bool { return '0' <= c && c <= '9' }

// collapseSpacing replaces each maximal run of spacing bytes in s with one space (DA-9, F-TOK rule 2).
func collapseSpacing(s string) string {
	var collapsed strings.Builder
	for i := 0; i < len(s); {
		if end := skipBytesOf(s, i, spacingBytes); end > i {
			collapsed.WriteByte(' ')
			i = end
			continue
		}
		collapsed.WriteByte(s[i])
		i++
	}
	return collapsed.String()
}

func isAfterBackslash(s string, r byteRange) bool { return r.start > 0 && s[r.start-1] == '\\' }

// directiveEnclosingRun returns the first directive (by start) the run overlaps without lying wholly
// inside its identifier slot.
func directiveEnclosingRun(dirs []formatDirective, r byteRange) (formatDirective, bool) {
	for _, d := range dirs {
		overlaps := d.start < r.end && r.start < d.end
		inSlot := d.identifierSlot.start <= r.start && r.end <= d.identifierSlot.end
		if overlaps && !inSlot {
			return d, true
		}
	}
	return formatDirective{}, false
}

// markFormatDirectives marks every format directive of s under all three grammars, sorted by start
// (Go fmt, then Python %, then str.format at the same start).
func markFormatDirectives(s string) []formatDirective {
	dirs := slices.Concat(markGoFmtDirectives(s), markPythonPercentDirectives(s), markStrFormatFields(s))
	slices.SortStableFunc(dirs, func(a, b formatDirective) int { return cmp.Compare(a.start, b.start) })
	return dirs
}

// markGoFmtDirectives marks Go fmt directives: % [flags] [[n]] [width | * | [n]*]
// [. [precision | * | [n]*]] [[n]] verb, %% included. An argument index runs to the
// first ']' (fmt consumes a malformed index whole) or is the lone '[' when none follows.
func markGoFmtDirectives(s string) []formatDirective {
	var dirs []formatDirective
	for i := 0; i < len(s); {
		if s[i] != '%' {
			i++
			continue
		}
		j := skipWidthOrPrecision(s, skipGoArgIndex(s, skipBytesOf(s, i+1, goFmtFlags)))
		if isByteAtOneOf(s, j, ".") {
			j = skipWidthOrPrecision(s, skipGoArgIndex(s, j+1))
		}
		j = skipGoArgIndex(s, j)
		if j < len(s) {
			_, size := utf8.DecodeRuneInString(s[j:])
			j += size
		}
		dirs = append(dirs, formatDirective{byteRange: byteRange{i, j}})
		i = j
	}
	return dirs
}

// isByteAtOneOf reports whether s has a byte at j and it is one of set.
func isByteAtOneOf(s string, j int, set string) bool {
	return j < len(s) && strings.IndexByte(set, s[j]) >= 0
}

// skipBytesOf skips the bytes of set from j.
func skipBytesOf(s string, j int, set string) int {
	for isByteAtOneOf(s, j, set) {
		j++
	}
	return j
}

func skipGoArgIndex(s string, j int) int {
	if !isByteAtOneOf(s, j, "[") {
		return j
	}
	if k := strings.IndexByte(s[j:], ']'); k >= 0 {
		return j + k + 1
	}
	return j + 1
}

// skipWidthOrPrecision skips a width or precision: '*' or a run of digits.
func skipWidthOrPrecision(s string, j int) int {
	if isByteAtOneOf(s, j, "*") {
		return j + 1
	}
	return skipBytesOf(s, j, "0123456789")
}

// markPythonPercentDirectives marks Python %-directives: % [(key)] [flags] [width | *] [. precision | *]
// [length] conversion, %% included; the key is the identifier slot.
func markPythonPercentDirectives(s string) []formatDirective {
	var dirs []formatDirective
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if d, found := parsePythonPercentDirective(s, i); found {
			dirs = append(dirs, d)
			i = d.end - 1
		}
	}
	return dirs
}

func parsePythonPercentDirective(s string, i int) (formatDirective, bool) {
	d := formatDirective{byteRange: byteRange{start: i}}
	j := i + 1
	if isByteAtOneOf(s, j, "%") {
		d.end = j + 1
		return d, true
	}
	if isByteAtOneOf(s, j, "(") {
		end, closed := findClosingParen(s, j)
		if !closed {
			return formatDirective{}, false
		}
		d.identifierSlot = byteRange{j + 1, end - 1}
		j = end
	}
	j = skipWidthOrPrecision(s, skipBytesOf(s, j, pythonPercentFlags))
	if isByteAtOneOf(s, j, ".") {
		j = skipWidthOrPrecision(s, j+1)
	}
	if isByteAtOneOf(s, j, pythonPercentLengths) {
		j++
	}
	if !isByteAtOneOf(s, j, pythonPercentConversions) {
		return formatDirective{}, false
	}
	d.end = j + 1
	return d, true
}

// findClosingParen returns the index after the ')' matching the '(' at j, nesting counted.
func findClosingParen(s string, j int) (int, bool) {
	depth := 0
	for k := j; k < len(s); k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return k + 1, true
			}
		}
	}
	return 0, false
}

// markStrFormatFields marks str.format fields: { field-name [! conversion] [: format-spec] };
// {{ and }} are escapes. The field name is the identifier slot.
func markStrFormatFields(s string) []formatDirective {
	var dirs []formatDirective
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "{{"), strings.HasPrefix(s[i:], "}}"):
			i++
		case s[i] == '{':
			if d, found := parseStrFormatField(s, i); found {
				dirs = append(dirs, d)
				i = d.end - 1
			}
		}
	}
	return dirs
}

func parseStrFormatField(s string, i int) (formatDirective, bool) {
	j, named := findStrFormatNameEnd(s, i+1)
	if !named {
		return formatDirective{}, false
	}
	slot := byteRange{i + 1, j}
	if s[j] == '!' {
		j += 2 // '!' and its one conversion character
		if !isByteAtOneOf(s, j, ":}") {
			return formatDirective{}, false
		}
	}
	if s[j] == ':' {
		var closed bool
		if j, closed = findStrFormatSpecEnd(s, j+1); !closed {
			return formatDirective{}, false
		}
	}
	return formatDirective{byteRange: byteRange{i, j + 1}, identifierSlot: slot}, true
}

// findStrFormatNameEnd returns the index of the '!', ':' or '}' that ends the field name starting
// isByteAtOneOf j ('[' … ']' skipped whole); false when the name meets '{' or the string's end.
func findStrFormatNameEnd(s string, j int) (int, bool) {
	for ; j < len(s); j++ {
		switch s[j] {
		case '!', ':', '}':
			return j, true
		case '{':
			return 0, false
		case '[':
			k := strings.IndexByte(s[j:], ']')
			if k < 0 {
				return 0, false
			}
			j += k
		}
	}
	return 0, false
}

// findStrFormatSpecEnd returns the index of the '}' that closes a format spec starting at j,
// nested '{' … '}' counted.
func findStrFormatSpecEnd(s string, j int) (int, bool) {
	depth := 0
	for ; j < len(s); j++ {
		switch {
		case s[j] == '{':
			depth++
		case s[j] == '}' && depth == 0:
			return j, true
		case s[j] == '}':
			depth--
		}
	}
	return 0, false
}

// addFileMoveElements adds a files move's differing parts to the token rule's pairs: a .py module's dotted parts,
// a .go file's path elements without the extension (router_in → router_intake, so its base name renames as its
// module would); a move to another extension, or of any other file, pairs nothing.
func addFileMoveElements(move pathMove, add func(old, to string)) {
	switch {
	case strings.HasSuffix(move.from, ".py"):
		addDifferingElements(dottedModule(move.from), dottedModule(move.to), ".", add)
	case strings.HasSuffix(move.from, ".go") && strings.HasSuffix(move.to, ".go"):
		addDifferingElements(strings.TrimSuffix(move.from, ".go"), strings.TrimSuffix(move.to, ".go"), "/", add)
		addStemFragmentPairs(strings.TrimSuffix(path.Base(move.from), ".go"),
			strings.TrimSuffix(path.Base(move.to), ".go"), add)
	}
}

// addStemFragmentPairs pairs each word-boundary tail of the old stem with the new stem's tail after the same shared
// head ("_out" → "_handoff" and "out" → "handoff" for zz_out → zz_handoff), so a literal turning a pattern or a
// fragment into the new name's form ("*_out.go" → "*_handoff.go") renames a pair; the edit scope then decides it.
func addStemFragmentPairs(from, to string, add func(old, to string)) {
	for i := 0; i < len(from) && i < len(to) && from[:i] == to[:i]; i++ {
		if from[i] == '_' || from[i] == '-' {
			add(from[i:], to[i:])
			add(from[i+1:], to[i+1:])
		}
	}
}
