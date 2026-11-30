package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// netsSources is what rule N reads beside gate/nets.json (design note §2.9): the text of every file a net's
// mutation names, at each side by that side's path; per changed source file (by its before path) the map from
// its 1-based before lines to its after lines, a file absent keeping its lines; and the path forms' anchor.
type netsSources struct {
	before, after map[string][]byte
	lineMaps      map[string]map[int]int
	anchor        pathFormsAnchor
}

// afterLine is the after-side line the source diff gives for line of the before file path.
func (s netsSources) afterLine(path string, line int) (int, bool) {
	if lines, changed := s.lineMaps[path]; changed {
		mapped, kept := lines[line]
		return mapped, kept
	}
	return line, true
}

// netsMutantComparer is tie 2 (DQ-10): the rename compare of a net's before and after mutants (the sources its
// mutation names, mutated, by path at each side): difference the differing key, or refusal the exit-2 message.
type netsMutantComparer func(netID string, before, after map[string][]byte) (difference, refusal string)

// netsHunkHeader is a hunk header as gate/bench/mutate.py reads it, at the start of any line.
var netsHunkHeader = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// isNetsMutationField reports the fields that say what a net plants.
func isNetsMutationField(field string) bool {
	return slices.Contains([]string{"find", "replace", "patch", "file", "pkg"}, field)
}

// isNetsEditableField reports the fields that take the path forms and then their edits.
func isNetsEditableField(field string) bool { return field == "guards" || isNetsMutationField(field) }

// netsRulePair is one net at both sides and its projection: each editable string field of the before side
// with the path forms, then its edits, applied; edited holds the fields an edits entry names.
type netsRulePair struct {
	id            string
	before, after *jsonObject
	projected     map[string]string
	edited        map[string]bool
}

// netsRuleFile is gate/nets.json under one map.
type netsRuleFile struct {
	m       *renameMap
	sources netsSources
	pairs   []*netsRulePair
}

// compareRuleN is rule N of design note §2.9 (gate/nets.json): the nets paired by id in order, retired equal,
// each net's fields equal to their projections, a changed mutation reanchored with its hunk headers following
// the source (DA-9), and the three ties (mutants decides tie 2). Any refusal (exit 2) is returned alone.
func compareRuleN(before, after []byte, m *renameMap, sources netsSources,
	mutants netsMutantComparer) (differ, refused []string) {
	beforeTop, beforeRefusal := decodeLawFile(netsFile, before)
	afterTop, afterRefusal := decodeLawFile(netsFile, after)
	if refused = slices.DeleteFunc([]string{beforeRefusal, afterRefusal}, isNoNetsMessage); len(refused) > 0 {
		return nil, refused
	}
	file := &netsRuleFile{m: m, sources: sources}
	differ = file.pairNets(beforeTop, afterTop)
	for i, edit := range m.edits {
		if edit.file == netsFile {
			refused = append(refused, file.applyEdit(i, edit))
		}
	}
	if refused = slices.DeleteFunc(refused, isNoNetsMessage); len(refused) > 0 {
		return nil, refused
	}
	for _, pair := range file.pairs {
		pairDiffer, refusal := file.comparePair(pair, mutants)
		differ, refused = append(differ, pairDiffer...), append(refused, refusal)
	}
	if refused = slices.DeleteFunc(refused, isNoNetsMessage); len(refused) > 0 {
		return nil, refused
	}
	return differ, nil
}

// isNoNetsMessage reports the empty message, which says nothing was found.
func isNoNetsMessage(message string) bool { return message == "" }

// pairNets compares the top level's other keys exactly and pairs the nets index by index while ids agree.
func (f *netsRuleFile) pairNets(beforeTop, afterTop any) (differ []string) {
	beforeObject, isObject := beforeTop.(*jsonObject)
	afterObject, bothObjects := afterTop.(*jsonObject)
	if !isObject || !bothObjects {
		return []string{netsFile + ": the top level is not an object"}
	}
	for _, key := range unionNetsKeys(beforeObject, afterObject) {
		if key != "nets" {
			differ = append(differ, exactNetsValue(key, beforeObject, afterObject, key)...)
		}
	}
	beforeNets, afterNets := beforeObject.listAt("nets"), afterObject.listAt("nets")
	for k := range max(len(beforeNets), len(afterNets)) {
		if !f.pairNet(beforeNets, afterNets, k) {
			return append(differ, fmt.Sprintf("nets: ids differ at %d", k))
		}
	}
	return differ
}

// pairNet pairs the k-th nets, with the before net's projection, when both are objects with one id.
func (f *netsRuleFile) pairNet(beforeNets, afterNets []any, k int) bool {
	if k >= len(beforeNets) || k >= len(afterNets) {
		return false
	}
	beforeNet, isNet := beforeNets[k].(*jsonObject)
	afterNet, bothNets := afterNets[k].(*jsonObject)
	if !isNet || !bothNets || !beforeNet.has("id") || beforeNet.stringAt("id") != afterNet.stringAt("id") {
		return false
	}
	pair := &netsRulePair{id: beforeNet.stringAt("id"), before: beforeNet, after: afterNet,
		projected: map[string]string{}, edited: map[string]bool{}}
	for _, key := range beforeNet.keys {
		if value, isString := beforeNet.vals[key].(string); isString && isNetsEditableField(key) {
			pair.projected[key] = f.fieldPathForms(key, value)
		}
	}
	f.pairs = append(f.pairs, pair)
	return true
}

// unionNetsKeys is a's keys in order, then b's keys a lacks.
func unionNetsKeys(a, b *jsonObject) []string {
	return append(slices.Clone(a.keys), slices.DeleteFunc(slices.Clone(b.keys), a.has)...)
}

// exactNetsValue is one differ line when key's value differs between the sides ("absent" names a missing one).
func exactNetsValue(label string, before, after *jsonObject, key string) []string {
	b, a := netsValueJSON(before, key), netsValueJSON(after, key)
	if b == a {
		return nil
	}
	return []string{fmt.Sprintf("%s: %s → %s, want %s", label, b, a, b)}
}

func netsValueJSON(net *jsonObject, key string) string {
	value, present := net.vals[key]
	if !present {
		return "absent"
	}
	return string(appendLawJSON(nil, value))
}

// fieldPathForms applies the path forms to a field: a patch's ---/+++ paths, any other field's whole value.
func (f *netsRuleFile) fieldPathForms(field, value string) string {
	if field != "patch" {
		return applyNetsFieldPathForms(field, value, f.m, f.sources.anchor)
	}
	lines := strings.SplitAfter(value, "\n")
	for k, line := range lines {
		if isNetsPatchFileHeader(lines, k) {
			marker, prefix, path, tail := splitNetsPatchHeader(line)
			lines[k] = marker + prefix + f.fieldPathForms("file", path) + tail
		}
	}
	return strings.Join(lines, "")
}

// applyEdit applies edits[i] to its net's projection as rule J's applyEdit does at a pointer; a patch takes
// the token rule on its frame and blocks (DA-9).
func (f *netsRuleFile) applyEdit(i int, edit lawEdit) string {
	notFound := fmt.Sprintf(`edits[%d]: "%s" not found in net %s %s`, i, edit.from, edit.net, edit.field)
	k := slices.IndexFunc(f.pairs, func(pair *netsRulePair) bool { return pair.id == edit.net })
	if k < 0 {
		return notFound
	}
	pair := f.pairs[k]
	original, isString := pair.before.vals[edit.field].(string)
	if !isString {
		return notFound
	}
	start, count := locateInLawValue(original, edit.from, edit.line)
	switch {
	case count == 0:
		return notFound
	case pair.after.vals[edit.field] == any(original):
		return fmt.Sprintf("edits[%d]: listed but %s.%s is unchanged", i, edit.net, edit.field)
	case count > 1:
		return fmt.Sprintf(`edits[%d]: "%s" occurs %d times in net %s %s; give its line`, i, edit.from, count,
			edit.net, edit.field)
	case f.fieldPathForms(edit.field, original) == replaceAt(original, start, edit.from, edit.to):
		return fmt.Sprintf("edits[%d]: the path forms already make this change", i)
	}
	current := pair.projected[edit.field]
	if start, count = locateInLawValue(current, edit.from, edit.line); count != 1 {
		return notFound
	}
	edited := replaceAt(current, start, edit.from, edit.to)
	ruled, editedRuled := current, edited
	if edit.field == "patch" {
		ruled, editedRuled = netsPatchTokenText(current), netsPatchTokenText(edited)
	}
	if reason, ok := applyTokenRule(ruled, editedRuled, renamePairs(f.m)); !ok {
		return fmt.Sprintf(`edits[%d]: "%s" → "%s" is not a rename under this map (%s)`, i, edit.from, edit.to, reason)
	}
	pair.projected[edit.field], pair.edited[edit.field] = edited, true
	return ""
}

// comparePair compares one net's fields, then for a changed mutation its reanchored mark and the ties.
func (f *netsRuleFile) comparePair(pair *netsRulePair, mutants netsMutantComparer) (differ []string, refusal string) {
	prefix := "net " + pair.id + ": "
	for _, key := range unionNetsKeys(pair.before, pair.after) {
		switch {
		case key == "reanchored":
		case isNetsEditableField(key):
			differ = append(differ, compareNetsField(pair, key)...)
		default:
			differ = append(differ, exactNetsValue(prefix+key, pair.before, pair.after, key)...)
		}
	}
	if len(differ) > 0 {
		return differ, ""
	}
	before, after := netsValueJSON(pair.before, "reanchored"), netsValueJSON(pair.after, "reanchored")
	if before != after && (before != "absent" || after != "true") {
		return []string{fmt.Sprintf("%sreanchored: %s → %s, want %s", prefix, before, after, before)}, ""
	}
	if !isNetsMutationChanged(pair) {
		return nil, ""
	}
	if after != "true" {
		return []string{prefix + "a mutation field changed and reanchored is not set"}, ""
	}
	return f.compareTies(pair, mutants)
}

// compareNetsField compares an editable field with its projection, a patch's hunk header numbers aside.
func compareNetsField(pair *netsRulePair, key string) []string {
	projected, projectable := pair.projected[key]
	if !projectable {
		return exactNetsValue("net "+pair.id+": "+key, pair.before, pair.after, key)
	}
	after, isString := pair.after.vals[key].(string)
	if isString && (after == projected || key == "patch" &&
		netsHunkHeader.ReplaceAllLiteralString(after, "@@ @@") ==
			netsHunkHeader.ReplaceAllLiteralString(projected, "@@ @@")) {
		return nil
	}
	if !pair.edited[key] && pair.after.vals[key] != pair.before.vals[key] {
		return []string{"net " + pair.id + ": " + key + " changed and no edits entry lists it"}
	}
	return []string{fmt.Sprintf("net %s: %s: %s → %s, want %s", pair.id, key, netsValueJSON(pair.before, key),
		netsValueJSON(pair.after, key), appendLawJSON(nil, projected))}
}

func isNetsMutationChanged(pair *netsRulePair) bool {
	return slices.ContainsFunc(unionNetsKeys(pair.before, pair.after), func(key string) bool {
		return isNetsMutationField(key) && netsValueJSON(pair.before, key) != netsValueJSON(pair.after, key)
	})
}

// compareTies is DA-9's hunk rule and the ties 1 and 2 for one net whose mutation changed.
func (f *netsRuleFile) compareTies(pair *netsRulePair, mutants netsMutantComparer) (differ []string, refusal string) {
	prefix := "net " + pair.id + ": "
	differ = f.compareHunkHeaders(pair)
	beforeMutant, beforeWhy := buildNetsMutant(pair.before, f.sources.before)
	afterMutant, afterWhy := buildNetsMutant(pair.after, f.sources.after)
	whys := f.anchorDifferences(pair)
	if len(whys) == 0 && beforeWhy+afterWhy != "" {
		whys = slices.DeleteFunc([]string{beforeWhy, afterWhy}, isNoNetsMessage)
	}
	for _, why := range whys {
		differ = append(differ, prefix+"the anchor is not the renamed source ("+why+")")
	}
	if len(differ) > 0 {
		return differ, ""
	}
	switch difference, refusal := mutants(pair.id, beforeMutant, afterMutant); {
	case refusal != "":
		return nil, refusal
	case difference != "":
		return []string{prefix + "the after mutant is not the before mutant renamed (" + difference + ")"}, ""
	}
	return nil, ""
}

// compareHunkHeaders is DA-9's hunk rule: a header's counts change exactly as the source changes the old block's.
func (f *netsRuleFile) compareHunkHeaders(pair *netsRulePair) (differ []string) {
	beforeHunks, _ := readNetsPatch(pair.before.stringAt("patch"))
	afterHunks, _ := readNetsPatch(pair.after.stringAt("patch"))
	for k := range min(len(beforeHunks), len(afterHunks)) {
		b, a := beforeHunks[k], afterHunks[k]
		sameCounts := netsLineCount(b.old) == netsLineCount(a.old) && netsLineCount(b.new) == netsLineCount(a.new)
		if (b.header != a.header || !sameCounts) && !f.isHeaderFollowingSource(b, a) {
			differ = append(differ, fmt.Sprintf("net %s: hunk %d header %s → %s does not follow the source",
				pair.id, k+1, b.header, a.header))
		}
	}
	return differ
}

func (f *netsRuleFile) isHeaderFollowingSource(before, after netsPatchHunk) bool {
	beforeOld, beforeNew := netsHunkCounts(before.header)
	afterOld, afterNew := netsHunkCounts(after.header)
	if afterOld != netsLineCount(after.old) || afterNew != netsLineCount(after.new) {
		return false
	}
	delta, known := f.sourceDelta(before)
	return known && afterOld-beforeOld == delta && afterNew-beforeNew == delta
}

// sourceDelta is how many lines the source diff adds to the before hunk's old block.
func (f *netsRuleFile) sourceDelta(hunk netsPatchHunk) (int, bool) {
	text := string(f.sources.before[hunk.path])
	starts := netsOccurrences(text, hunk.old, true)
	if len(starts) != 1 {
		return 0, false
	}
	first, count := netsLineOf(text, starts[0]), netsLineCount(hunk.old)
	afterFirst, kept := f.sources.afterLine(hunk.path, first)
	afterEnd, endKept := netsLineCount(string(f.sources.after[f.fieldPathForms("file", hunk.path)]))+1, true
	if first+count <= netsLineCount(text) {
		afterEnd, endKept = f.sources.afterLine(hunk.path, first+count)
	}
	return afterEnd - afterFirst - count, kept && endKept
}

// anchorDifferences is tie 1: a changed find or hunk old block occurs once at each side, where the source maps.
func (f *netsRuleFile) anchorDifferences(pair *netsRulePair) (whys []string) {
	if beforeFind, isFind := pair.before.vals["find"].(string); isFind && beforeFind != pair.after.stringAt("find") {
		whys = append(whys, f.anchorDifference("find", pair.before.stringAt("file"), pair.after.stringAt("file"), beforeFind,
			pair.after.stringAt("find")))
	}
	beforeHunks, _ := readNetsPatch(pair.before.stringAt("patch"))
	afterHunks, _ := readNetsPatch(pair.after.stringAt("patch"))
	for k := range min(len(beforeHunks), len(afterHunks)) {
		if b, a := beforeHunks[k], afterHunks[k]; b.old != a.old {
			whys = append(whys, f.anchorDifference(fmt.Sprintf("hunk %d", k+1), b.path, a.path, b.old, a.old))
		}
	}
	return slices.DeleteFunc(whys, isNoNetsMessage)
}

// anchorDifference is "" when the anchor ties to the source, else why not; a hunk's block takes whole lines.
func (f *netsRuleFile) anchorDifference(kind, beforePath, afterPath, beforeText, afterText string) string {
	wholeLines := kind != "find"
	beforeSource, afterSource := string(f.sources.before[beforePath]), string(f.sources.after[afterPath])
	beforeStarts := netsOccurrences(beforeSource, beforeText, wholeLines)
	if len(beforeStarts) != 1 {
		return fmt.Sprintf("the before %s occurs %d times in %s", kind, len(beforeStarts), beforePath)
	}
	afterStarts := netsOccurrences(afterSource, afterText, wholeLines)
	if len(afterStarts) != 1 {
		return fmt.Sprintf("the after %s occurs %d times in %s", kind, len(afterStarts), afterPath)
	}
	beforeLine, afterLine := netsLineOf(beforeSource, beforeStarts[0]), netsLineOf(afterSource, afterStarts[0])
	want, kept := f.sources.afterLine(beforePath, beforeLine)
	switch {
	case !kept:
		return fmt.Sprintf("line %d of %s has no after line", beforeLine, beforePath)
	case afterLine != want:
		return fmt.Sprintf("the after %s starts on line %d of %s; the source maps line %d to %d", kind, afterLine,
			afterPath, beforeLine, want)
	}
	return ""
}

// buildNetsMutant applies a net's mutation to its side's sources as gate/bench/mutate.py does (a find once in
// its file; each hunk's old block once as whole lines of the progressively mutated file), else says why.
func buildNetsMutant(net *jsonObject, sources map[string][]byte) (map[string][]byte, string) {
	mutant := map[string][]byte{}
	patch, isPatch := net.vals["patch"].(string)
	if !isPatch {
		path, find := net.stringAt("file"), net.stringAt("find")
		if starts := netsOccurrences(string(sources[path]), find, false); len(starts) != 1 {
			return nil, fmt.Sprintf("the find occurs %d times in %s, not exactly once", len(starts), path)
		}
		mutant[path] = []byte(strings.Replace(string(sources[path]), find, net.stringAt("replace"), 1))
		return mutant, ""
	}
	hunks, _ := readNetsPatch(patch)
	for _, hunk := range hunks {
		text := string(sources[hunk.path])
		if mutated, seen := mutant[hunk.path]; seen {
			text = string(mutated)
		}
		starts := netsOccurrences(text, hunk.old, true)
		if len(starts) != 1 {
			return nil, fmt.Sprintf("a hunk of %s occurs %d times, not exactly once", hunk.path, len(starts))
		}
		mutant[hunk.path] = []byte(replaceAt(text, starts[0], hunk.old, hunk.new))
	}
	return mutant, ""
}

// netsOccurrences returns where block starts in text, overlapping ones counted; wholeLines: at a line start.
func netsOccurrences(text, block string, wholeLines bool) (starts []int) {
	for at := 0; at <= len(text); {
		k := strings.Index(text[at:], block)
		if k < 0 {
			break
		}
		if start := at + k; !wholeLines || start == 0 || text[start-1] == '\n' {
			starts = append(starts, start)
		}
		at += k + 1
	}
	return starts
}

// netsLineOf is the 1-based line holding offset.
func netsLineOf(text string, offset int) int { return strings.Count(text[:offset], "\n") + 1 }

// netsLineCount is text's number of lines, a last one without its newline counted.
func netsLineCount(text string) int {
	count := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		count++
	}
	return count
}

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

// netsPatchTokenText is what the token rule reads of a patch: its frame, then each hunk's old block and new
// block (the line tags and the hunk headers left out).
func netsPatchTokenText(patch string) string {
	hunks, text := readNetsPatch(patch)
	for _, hunk := range hunks {
		text += hunk.old + hunk.new
	}
	return text
}
