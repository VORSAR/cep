package main

import (
	"maps"
	"slices"
	"strings"
)

// compareGolden is rule G's check 2 in the core (design note §2.9): when api/exports.golden changed and both sides
// hold it, the before golden's entries projected per object (projectGolden) and compared with the after golden's as
// sorted multisets (compareGoldenEntries). A projection that fails is the refusal. Check 1, the golden regenerated,
// runs in the adapter (goldenRegenerationRefusal), which alone has the after side's tree.
func compareGolden(bc *typeCheckedSide, before, after side, targets []target, spellings map[string]string) (
	differ []string, refusal string) {
	if !slices.Contains(before.changed, goldenPath) && !slices.Contains(after.changed, goldenPath) {
		return nil, ""
	}
	beforeGolden, inBefore := before.files[goldenPath]
	afterGolden, inAfter := after.files[goldenPath]
	if !inBefore || !inAfter {
		return nil, "" // an added or deleted golden is judged with the unpaired paths
	}
	projected, err := projectGolden(bc, beforeGolden, targets, spellings)
	if err != nil {
		return nil, err.Error()
	}
	return compareGoldenEntries(projected, goldenEntryTexts(afterGolden)), ""
}

// leftoverScanResult is the leftover scan's part of the verdict (design note §2.10).
type leftoverScanResult struct {
	// refused holds the leftover hits and kept entries naming no occurrence, then the import-fence refusals.
	refused []string
	// checked holds the hits in checked files; report the "distinctive: <old>" and "scoped: <old> (…)" lines.
	checked, report []string
}

// scanAfterSide is the leftover scan at the after side, run once the compare found no difference: the needles of
// every mapped object and move (leftoverNeedles, judged on the before side), its fixed set (scanFixedSet, over the
// before side's gate/nets.json and gate/proofs/drivers/** files), scanLeftovers over every
// after-side file but the rename maps (which spell the old names by design), every literals and edits entry held to
// that scan (editScopeRefusals), and the before side's tools/importcheck/rules.json fences when the side holds it.
// Every object a mapped one links to is itself a map entry (§2.5), so the targets are the scan's own objects.
func scanAfterSide(bc *typeCheckedSide, before, after side, m *renameMap, targets []target) leftoverScanResult {
	needles, report := leftoverNeedles(bc, before, m, targets, nil)
	fixedSet := scanFixedSet(bc, before, m, targets)
	scanned := maps.Clone(after.files)
	maps.DeleteFunc(scanned, func(name string, _ []byte) bool { return isRenameMap(name) })
	refused, checked := scanLeftovers(before.files, scanned, fixedSet, needles, m)
	refused = append(refused, editScopeRefusals(m, targets, before, needles, fixedSet)...)
	if rules, ok := before.files[importRulesFile]; ok {
		refused = append(refused, fenceRefusals(m, targets, rules, before.module)...)
	}
	return leftoverScanResult{refused: refused, checked: checked, report: report}
}

// scanFixedSet is the leftover scan's fixed set: the map's scan paths, with or without a Go target, and the union of
// every target's (leftoverFixedSet).
func scanFixedSet(bc *typeCheckedSide, before side, m *renameMap, targets []target) map[string]bool {
	fixed := scanList(m)
	for _, tg := range targets {
		maps.Copy(fixed, leftoverFixedSet(bc, tg, before.files[netsFile], before.files, m))
	}
	return fixed
}

// isRenameMap reports a rename map's path (design note §1.1).
func isRenameMap(name string) bool {
	rest, ok := strings.CutPrefix(name, renameMapDir)
	return ok && renameMapName.MatchString(rest)
}
