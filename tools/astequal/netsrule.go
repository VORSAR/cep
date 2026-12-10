package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// netsSources is what rule N reads beside gate/nets.json: the text of every file a net's mutation names, at each side
// by that side's path; per changed source file (by its before path) the map from its 1-based before lines to its after
// lines, a file absent keeping its lines; and the path forms' anchor.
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

// netsMutantComparer is tie 2, the mutant compare: the rename compare of a net's before and after mutants (the sources
// its mutation names, mutated, by path at each side): difference the differing key, or refused the exit-2 messages, one
// line each.
type netsMutantComparer func(netID string, before, after map[string][]byte) (difference string, refused []string)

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

// compareRuleN is rule N (gate/nets.json): the nets paired by id in order, retired equal, each net's fields equal to
// their projections, a changed mutation reanchored with its hunk headers following the source (the hunk rule), and the
// three ties: 1 the anchor is the renamed source (anchorDifferences); 2 the mutant is the renamed mutant (mutants
// decides it); 3 every change is listed and every listed field changed (applyEdit, compareNetsField). Any refusal
// (exit 2) is returned alone.
func compareRuleN(before, after []byte, m *renameMap, sources netsSources,
	mutants netsMutantComparer) (differ, refused []string) {
	beforeTop, beforeRefusal := decodeLawFile(netsFile, before)
	afterTop, afterRefusal := decodeLawFile(netsFile, after)
	if refused = slices.DeleteFunc([]string{beforeRefusal, afterRefusal}, isNoNetsMessage); len(refused) > 0 {
		return nil, refused
	}
	file := &netsRuleFile{m: m, sources: sources}
	differ = file.pairNets(beforeTop, afterTop)
	reanchor := m.kind() == kindReanchor
	for i, edit := range m.edits {
		switch {
		case edit.file != netsFile:
		case reanchor && isReanchorJudgedField(edit.field):
			file.leaveToReanchor(edit)
		default:
			refused = append(refused, file.applyEdit(i, edit))
		}
	}
	if refused = slices.DeleteFunc(refused, isNoNetsMessage); len(refused) > 0 {
		return nil, refused
	}
	for _, pair := range file.pairs {
		pairDiffer, pairRefused := file.comparePair(pair, mutants)
		differ, refused = append(differ, pairDiffer...), append(refused, pairRefused...)
	}
	if refused = slices.DeleteFunc(refused, isNoNetsMessage); len(refused) > 0 {
		return nil, refused
	}
	return differ, nil
}

// leaveToReanchor takes a re-anchor's edit of a field its own proofs judge (compareReanchor, and
// gate/bench/renamecheck.py for py) out of rule N: the edited net's after side reads its before value there.
func (f *netsRuleFile) leaveToReanchor(edit lawEdit) {
	for _, pair := range f.pairs {
		if pair.id != edit.net {
			continue
		}
		if value, held := pair.before.vals[edit.field]; held {
			pair.after.vals[edit.field] = value
		} else {
			delete(pair.after.vals, edit.field)
		}
	}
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
// the token rule on its frame and blocks; its hunk numbers are the hunk rule's.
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
func (f *netsRuleFile) comparePair(pair *netsRulePair, mutants netsMutantComparer) (differ, refused []string) {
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
		return differ, nil
	}
	before, after := netsValueJSON(pair.before, "reanchored"), netsValueJSON(pair.after, "reanchored")
	if before != after && (before != "absent" || after != "true") {
		return []string{fmt.Sprintf("%sreanchored: %s → %s, want %s", prefix, before, after, before)}, nil
	}
	if !isNetsMutationChanged(pair) {
		return nil, nil
	}
	if after != "true" {
		return []string{prefix + "a mutation field changed and reanchored is not set"}, nil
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

// compareTies is the hunk rule and the ties 1 and 2 for one net whose mutation changed.
func (f *netsRuleFile) compareTies(pair *netsRulePair, mutants netsMutantComparer) (differ, refused []string) {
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
		return differ, nil
	}
	switch difference, mutantRefused := mutants(pair.id, beforeMutant, afterMutant); {
	case len(mutantRefused) > 0:
		return nil, mutantRefused
	case difference != "":
		return []string{prefix + "the after mutant is not the before mutant renamed (" + difference + ")"}, nil
	}
	return nil, nil
}

// compareHunkHeaders is the hunk rule: a header's counts change exactly as the source changes the old block's.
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
