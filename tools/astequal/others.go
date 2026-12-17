package main

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// changedFileKind is the rule of the changed-file table that examines one changed path.
type changedFileKind int

const (
	changedFileGoCompare       changedFileKind = iota // a .go file of the main module: the core's compare
	changedFileRuleT                                  // rule T: the bytes with the file's literals applied
	changedFilePythonOwned                            // a Python-owned golden or testdata file: refused
	changedFileRuleN                                  // gate/nets.json
	changedFileRuleJ                                  // gate/law.json, gate/registry.json, tools/importcheck/rules.json
	changedFileRuleG                                  // api/exports.golden
	changedFileRuleR                                  // a text entry's file
	changedFileReadByReviewers                        // a .md file: listed, never compared
	changedFileTheMap                                 // the map itself
	changedFileGoldenNotInText                        // a Go-owned golden or testdata file not in text: refused
)

// importRulesFile is the one file whose bare package directories take the path forms.
const importRulesFile = "tools/importcheck/rules.json"

// changedFileRule picks the one rule of the changed-file table that examines path. A Python-owned file is matched
// before the file kinds, so a .md or .go file of a gate testdata directory is refused; a Go-owned golden or testdata
// file (.go files under testdata/ included) is rule R when a text entry names it and refused when none does.
func changedFileRule(path string, m *renameMap, mapPath string) changedFileKind {
	inText := slices.ContainsFunc(m.text, func(t textFile) bool { return t.file == path })
	switch {
	case path == mapPath:
		return changedFileTheMap
	case isPythonOwned(path):
		return changedFilePythonOwned
	case path == "api/exports.golden":
		return changedFileRuleG
	case isGoldenOrTestdata(path) && inText:
		return changedFileRuleR
	case isGoldenOrTestdata(path):
		return changedFileGoldenNotInText
	}
	return sourceOrDataFileRule(path, inText)
}

// sourceOrDataFileRule is the rest of the changed-file table: a path neither the map nor a golden or testdata file.
func sourceOrDataFileRule(path string, inText bool) changedFileKind {
	switch {
	case strings.HasSuffix(path, ".go") && strings.HasPrefix(path, "gate/proofs/"):
		return changedFileRuleT
	case strings.HasSuffix(path, ".go"):
		return changedFileGoCompare
	case path == netsFile:
		return changedFileRuleN
	case path == "gate/law.json", path == "gate/registry.json", path == importRulesFile:
		return changedFileRuleJ
	case inText:
		return changedFileRuleR
	case strings.HasSuffix(path, ".md"):
		return changedFileReadByReviewers
	}
	return changedFileRuleT
}

// renameSidecarFile is the sidecar of the rename maps; its strings, like a map's, never make a .md file data.
const renameSidecarFile = "docs/sprints/s1-1c-12-renames.json"

// changedFileRules is changedFileRule for each changed path, with the table's .md row narrowed: a
// .md file whose repo path the before side's code reads is data, judged by rule T, not read by the reviewers.
func changedFileRules(changed []string, m *renameMap, mapPath string, before, after side) map[string]changedFileKind {
	kinds := map[string]changedFileKind{}
	var markdown []string
	for _, p := range changed {
		kinds[p] = changedFileRule(p, m, mapPath)
		if kinds[p] == changedFileReadByReviewers {
			markdown = append(markdown, p)
		}
	}
	for _, p := range markdownReadByCode(markdown, before, after) {
		kinds[p] = changedFileRuleT
	}
	return kinds
}

// markdownReadByCode is the paths of markdown (sorted) that a string of the before side's code holds, whole or as a
// part. The rename maps and their sidecar are excluded.
func markdownReadByCode(markdown []string, before, after side) []string {
	if len(markdown) == 0 {
		return nil
	}
	read := map[string]bool{}
	for _, name := range codeFilesReadingMarkdown(before, after) {
		body, loaded := before.files[name]
		if !loaded {
			body = after.files[name]
		}
		for _, text := range codeStrings(name, body) {
			for _, p := range markdown {
				if holdsPath(text, p) {
					read[p] = true
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(read))
}

// codeStrings is the strings of a code file, each as it stands and decoded: a .py file's strings that are not
// docstrings (all of one the reader cannot read), a .go file's string tokens (the leftover scan's segments) and a .json
// file's texts outside its keys, so a comment or a JSON key never counts.
func codeStrings(name string, body []byte) []string {
	switch {
	case strings.HasSuffix(name, ".py") && !isReadablePython(body):
		return []string{string(body), decodedPythonBody(string(body), "")}
	case strings.HasSuffix(name, ".py"):
		return append(pythonStringsOutsideDocstrings(body), decodedPythonStrings(body)...)
	case strings.HasSuffix(name, ".json"):
		return jsonTexts(body)
	}
	var texts []string
	for _, seg := range leftoverSegments(name, body) {
		texts = append(texts, seg.text, decodedGoString(seg.text))
	}
	return texts
}

// codeFilesReadingMarkdown is the .go, .json and .py files of the before side, sorted, the rename maps and the sidecar
// left out. An unchanged file the before side did not load is read from the after side, where its bytes are equal.
func codeFilesReadingMarkdown(before, after side) []string {
	var names []string
	for name := range before.files {
		if isCodeReadingMarkdown(name) {
			names = append(names, name)
		}
	}
	for name := range after.files {
		if _, loaded := before.files[name]; !loaded && isUnchangedAtBefore(name, before, after) &&
			isCodeReadingMarkdown(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// isCodeReadingMarkdown reports a .go, .json or .py file that is neither a rename map nor the sidecar.
func isCodeReadingMarkdown(name string) bool {
	return (strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".py")) &&
		!isUnderMapDir(name) && name != renameSidecarFile
}

// isUnchangedAtBefore reports a path the before side tracks and neither side's changed list names.
func isUnchangedAtBefore(name string, before, after side) bool {
	return before.tracked[name] && !slices.Contains(before.changed, name) && !slices.Contains(after.changed, name)
}

// isGoldenOrTestdata reports a golden or testdata file: inside a testdata directory or ending .golden.
func isGoldenOrTestdata(path string) bool {
	return strings.HasSuffix(path, ".golden") || slices.Contains(strings.Split(path, "/"), "testdata")
}

// isPythonOwned reports a golden or testdata file of the gate (under gate/).
func isPythonOwned(path string) bool {
	return strings.HasPrefix(path, "gate/") && isGoldenOrTestdata(path)
}

// pythonOwnedRefusal is the exit-2 message of the changed-file table's Python-owned row.
func pythonOwnedRefusal(path string) string {
	return path + " is Python-owned; no Python test regenerates a file"
}

// goldenNotInTextRefusal is rule R's exit-2 message for a changed Go-owned golden or testdata file not in text.
func goldenNotInTextRefusal(path string) string {
	return path + " changed and is not in text (a golden is regenerated only with its test named)"
}

// unpairedPaths refuses, sorted, each path added or deleted (on one side only) that no files or packages entry pairs:
// a deleted path by an entry's from, an added path by its to. The map itself is excepted.
func unpairedPaths(before, after side, m *renameMap, mapPath string) []string {
	var refused []string
	for _, p := range before.changed {
		if !slices.Contains(after.changed, p) && !isPairedPath(p, m, pathMoveFrom) {
			refused = append(refused, unpairedRefusal(before, p, m))
		}
	}
	for _, p := range after.changed {
		if p != mapPath && !slices.Contains(before.changed, p) && !isPairedPath(p, m, pathMoveTo) {
			refused = append(refused, unpairedRefusal(after, p, m))
		}
	}
	slices.Sort(refused)
	return refused
}

// unpairedRefusal refuses the path p, which the side s alone has. A Go file that no unit of s compiles is refused for
// that, with what keeps go from building it: an entry of the map would not bring its tests into a run.
func unpairedRefusal(s side, p string, m *renameMap) string {
	if len(s.units) > 0 && changedFileRule(p, m, "") == changedFileGoCompare && !compiledFiles(s)[p] {
		return p + " is added or deleted, and go does not build it here: " + unbuiltReason(p, s.files[p]) +
			"; the proof cannot compare it"
	}
	return p + " is added or deleted and no files or packages entry pairs it"
}

func pathMoveFrom(move pathMove) string { return move.from }
func pathMoveTo(move pathMove) string   { return move.to }

// isPairedPath reports whether a files entry's side is path or a packages entry's side holds it.
func isPairedPath(path string, m *renameMap, sideOf func(pathMove) string) bool {
	return slices.ContainsFunc(m.files, func(move pathMove) bool { return sideOf(move) == path }) ||
		slices.ContainsFunc(m.packages, func(move pathMove) bool { return strings.HasPrefix(path, sideOf(move)+"/") })
}

// applyPathForms applies the path forms P to one whole string value of file: the first files or packages entry whose
// form the value takes is substituted; anything else, prose holding a path included, is returned unchanged. module is
// the module path ("github.com/vorsar/cep"); trackedBefore holds the before side's tracked file paths.
func applyPathForms(file, value string, m *renameMap, module string, trackedBefore map[string]bool) string {
	for _, move := range m.files {
		if moved, ok := applyFileForms(value, move); ok {
			return moved
		}
	}
	for _, move := range m.packages {
		if moved, ok := applyPackageForms(file, value, move, module, trackedBefore); ok {
			return moved
		}
	}
	return value
}

// applyNetsFieldPathForms applies the path forms to one string field of a net in gate/nets.json. A net's pkg and file
// are repo-relative paths by the nets schema, so when applyPathForms leaves them as they are, a bare value equal to a
// packages entry's from, or starting from/, takes its to; every other field takes applyPathForms alone.
func applyNetsFieldPathForms(field, value string, m *renameMap, anchor pathFormsAnchor) string {
	moved := applyPathForms(netsFile, value, m, anchor.module, anchor.trackedBefore)
	if moved != value || (field != "pkg" && field != "file") {
		return moved
	}
	for _, move := range m.packages {
		if rest, ok := strings.CutPrefix(value, move.from); ok && (rest == "" || rest[0] == '/') {
			return move.to + rest
		}
	}
	return value
}

// applyFileForms substitutes a files entry: the path, whole or before '/', ':' or '#', or a .py file's dotted module.
func applyFileForms(value string, move pathMove) (string, bool) {
	if rest, ok := strings.CutPrefix(value, move.from); ok && (rest == "" || strings.ContainsAny(rest[:1], "/:#")) {
		return move.to + rest, true
	}
	if !strings.HasSuffix(move.from, ".py") || !strings.HasSuffix(move.to, ".py") {
		return "", false
	}
	if rest, ok := strings.CutPrefix(value, dottedModule(move.from)); ok && (rest == "" || rest[0] == '.') {
		return dottedModule(move.to) + rest, true
	}
	return "", false
}

// dottedModule is a .py file's dotted module; a package's __init__.py is the package's dotted name.
func dottedModule(path string) string {
	path = strings.TrimSuffix(strings.TrimSuffix(path, ".py"), "/__init__")
	return strings.ReplaceAll(path, "/", ".")
}

// applyPackageForms substitutes a packages entry: <module>/from and ./from, whole or followed by '/';
// from/<rest> when rest is a pattern or names a tracked path under from/ (never the standard
// library's io/fs); bare from only in tools/importcheck/rules.json.
func applyPackageForms(file, value string, move pathMove, module string, trackedBefore map[string]bool) (string, bool) {
	for _, prefix := range []string{module + "/", "./"} {
		if rest, ok := strings.CutPrefix(value, prefix+move.from); ok && (rest == "" || rest[0] == '/') {
			return prefix + move.to + rest, true
		}
	}
	if value == move.from && file == importRulesFile {
		return move.to, true
	}
	rest, ok := strings.CutPrefix(value, move.from+"/")
	if !ok || !(isPackagePattern(rest) || namesTrackedPath(value, trackedBefore)) {
		return "", false
	}
	return move.to + "/" + rest, true
}

// isPackagePattern reports a rest made only of the patterns `*` and `...`.
func isPackagePattern(rest string) bool {
	return !slices.ContainsFunc(strings.Split(rest, "/"), func(e string) bool { return e != "*" && e != "..." })
}

// namesTrackedPath reports whether path, without a trailing /... or /*, is a tracked file or a
// directory holding one.
func namesTrackedPath(path string, trackedBefore map[string]bool) bool {
	for {
		trimmed := strings.TrimSuffix(strings.TrimSuffix(path, "/..."), "/*")
		if trimmed == path {
			break
		}
		path = trimmed
	}
	if trackedBefore[path] {
		return true
	}
	for tracked := range trackedBefore {
		if strings.HasPrefix(tracked, path+"/") {
			return true
		}
	}
	return false
}

// locatedLiteral is one literals entry found in a rule-T file: its index in the map and its byte offset.
type locatedLiteral struct {
	index, offset int
	edit          literalEdit
}

// compareRuleT is rule T, for data and other-language files: after must be before with path's literals entries
// applied, each located by its line or found once, each passing the token rule. differ names the first differing
// after-side line; refused holds the exit-2 messages.
func compareRuleT(path string, before, after []byte, m *renameMap) (differ, refused []string) {
	var located []locatedLiteral
	for i, edit := range m.literals {
		if edit.file != path {
			continue
		}
		offset, refusal := locateLiteral(i, edit, before)
		if refusal != "" {
			refused = append(refused, refusal)
			continue
		}
		located = append(located, locatedLiteral{i, offset, edit})
		if refusal := literalTokenRefusal(i, edit, m, before, offset); refusal != "" {
			refused = append(refused, refusal)
		}
	}
	switch {
	case len(refused) > 0:
		return nil, refused
	case len(located) == 0 && !bytes.Equal(before, after):
		return nil, []string{path + " changed and is neither compared nor listed"}
	}
	projected, refusal := applyLiterals(before, located)
	if refusal != "" {
		return nil, []string{refusal}
	}
	if line, differs := firstDifferingLine(projected, after); differs {
		return []string{fmt.Sprintf("%s:%d: differs from the before side with its literals applied", path, line)}, nil
	}
	return nil, nil
}

// locateLiteral finds edit.from in before as whole words: the one occurrence starting on edit.line, or the file's
// only occurrence when the line is absent. An occurrence inside a longer word is not one.
func locateLiteral(i int, edit literalEdit, before []byte) (int, string) {
	starts, insideLongerWord := literalOccurrences(edit, before)
	at := edit.file
	if edit.line > 0 {
		at = fmt.Sprintf("%s:%d", edit.file, edit.line)
	}
	switch {
	case len(starts) == 1:
		return starts[0], ""
	case len(starts) == 0 && insideLongerWord:
		return 0, fmt.Sprintf(`literals[%d]: "%s" at %s is part of a longer word`, i, edit.from, at)
	case len(starts) == 0:
		return 0, fmt.Sprintf(`literals[%d]: "%s" not found in %s`, i, edit.from, at)
	case edit.line > 0:
		return 0, fmt.Sprintf(`literals[%d]: "%s" occurs %d times at %s`, i, edit.from, len(starts), at)
	}
	return 0, fmt.Sprintf(`literals[%d]: "%s" occurs %d times in %s; give its line`, i, edit.from, len(starts), at)
}

// literalOccurrences is where edit.from starts in before as whole words, on edit.line when it is given, and whether
// an occurrence there was left out because it is inside a longer word.
func literalOccurrences(edit literalEdit, before []byte) (starts []int, insideLongerWord bool) {
	for offset := 0; offset <= len(before); {
		k := bytes.Index(before[offset:], []byte(edit.from))
		if k < 0 {
			break
		}
		start := offset + k
		offset = start + 1
		if edit.line > 0 && bytes.Count(before[:start], []byte("\n"))+1 != edit.line {
			continue
		}
		if splitsWord(before, start) || splitsWord(before, start+len(edit.from)) {
			insideLongerWord = true
			continue
		}
		starts = append(starts, start)
	}
	return starts, insideLongerWord
}

// splitsWord reports whether the bytes on both sides of place are identifier bytes: a word byte (ASCII letter, digit
// or _), or any byte of a non-ASCII character.
func splitsWord(body []byte, place int) bool {
	isIdentifierByte := func(c byte) bool { return isWordByte(c) || c >= utf8.RuneSelf }
	return 0 < place && place < len(body) && isIdentifierByte(body[place-1]) && isIdentifierByte(body[place])
}

// literalTokenRefusal applies the token rule to the text between the quotes of edit's literal, which is at offset of
// the file's bytes before; a literals-only map's listed edit is itself the change it allows. A package of a row that a
// moved test shares with one that does not go with it is refused.
func literalTokenRefusal(i int, edit literalEdit, m *renameMap, before []byte, offset int) string {
	pairs := renamePairs(m)
	if stranger, to := addMovedTestPairs(edit, m, before, offset, pairs); stranger != "" {
		return fmt.Sprintf(`literals[%d]: "%s" → "%s": the row also names %s, which does not go to %s; give that test `+
			"a row of its own", i, edit.from, edit.to, stranger, to)
	}
	reason, ok := applyTokenRule(betweenQuotes(edit.from), betweenQuotes(edit.to), pairs)
	if ok || m.isLiteralsOnly() {
		return ""
	}
	return fmt.Sprintf(`literals[%d]: "%s" → "%s" is not a rename under this map (%s)`, i, edit.from, edit.to, reason)
}

// betweenQuotes strips the outer quote characters of a whole quoted token; other text is returned as is.
func betweenQuotes(s string) string {
	if len(s) >= 2 && strings.ContainsAny(s[:1], "\"'`") && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// renamePairs holds the token rule's old → new pairs: each go and py entry's last element and its to, each files
// move's differing parts (addFileMoveElements), and each packages pair's differing path elements. One old spelling may
// have several targets, each listed once in map order. A Go move's directories are addMovedTestPairs'.
func renamePairs(m *renameMap) map[string][]string {
	pairs := map[string][]string{}
	add := func(old, to string) {
		if old != to && !slices.Contains(pairs[old], to) {
			pairs[old] = append(pairs[old], to)
		}
	}
	for _, e := range m.goNames {
		add(e.path.lastName(), e.to)
	}
	for _, e := range m.pyNames {
		add(e.path.lastName(), e.to)
	}
	for _, move := range m.files {
		addFileMoveElements(move, add)
	}
	for _, move := range m.packages {
		addDifferingElements(move.from, move.to, "/", add)
	}
	return pairs
}

// addDifferingElements adds each element of from that differs from to's element at the same place, both split on sep;
// paths of different lengths pair nothing.
func addDifferingElements(from, to, sep string, add func(old, to string)) {
	fromElements, toElements := strings.Split(from, sep), strings.Split(to, sep)
	if len(fromElements) != len(toElements) {
		return
	}
	for k, element := range fromElements {
		add(element, toElements[k])
	}
}

// applyLiterals replaces each located literal in before; two entries on overlapping bytes are refused.
func applyLiterals(before []byte, located []locatedLiteral) ([]byte, string) {
	slices.SortFunc(located, func(a, b locatedLiteral) int { return a.offset - b.offset })
	var projected []byte
	last := 0
	for k, l := range located {
		if l.offset < last {
			previous := located[k-1]
			return nil, fmt.Sprintf(`literals[%d]: "%s" overlaps literals[%d]`, l.index, l.edit.from, previous.index)
		}
		projected = append(append(projected, before[last:l.offset]...), l.edit.to...)
		last = l.offset + len(l.edit.from)
	}
	return append(projected, before[last:]...), ""
}

// firstDifferingLine returns the 1-based after-side line where projected and after first differ.
func firstDifferingLine(projected, after []byte) (int, bool) {
	if bytes.Equal(projected, after) {
		return 0, false
	}
	projectedLines := bytes.SplitAfter(projected, []byte("\n"))
	afterLines := bytes.SplitAfter(after, []byte("\n"))
	for k := range min(len(projectedLines), len(afterLines)) {
		if !bytes.Equal(projectedLines[k], afterLines[k]) {
			return k + 1, true
		}
	}
	return min(len(projectedLines), len(afterLines)) + 1, true
}
