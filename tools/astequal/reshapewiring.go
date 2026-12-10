package main

import "slices"

// reshapeJudgement is what a rename map's reshapes add to the rename path: the other files judged with the entries'
// accounted paths taken out, the moved tests the order check skips, and the proof's lines.
type reshapeJudgement struct {
	others                   otherFilesJudgement
	orderSkip                map[string]bool
	printed, differ, refused []string
}

// judgeReshapes proves a rename map's reshapes once both sides are type-checked (sides holds the before side as
// loaded, before movedSide, and both type checks) and judges the other files again with each entry's deleted and added
// files taken out of cloned changed lists, so unpairedPaths refuses only a file no entry explains; the compared
// directories still come from the full lists. With no reshapes it returns others unchanged and no skip.
func judgeReshapes(sides typedSides, originalMap, m *renameMap, others otherFilesJudgement) reshapeJudgement {
	if len(m.reshapes) == 0 {
		return reshapeJudgement{others: others}
	}
	var j reshapeJudgement
	var accounted map[string]bool
	accounted, j.orderSkip, j.printed, j.differ, j.refused = compareReshapes(sides.beforeTypeChecked,
		sides.afterTypeChecked, m)
	before, after := sides.before, sides.after
	drop := func(p string) bool { return accounted[p] }
	before.changed = slices.DeleteFunc(slices.Clone(before.changed), drop)
	after.changed = slices.DeleteFunc(slices.Clone(after.changed), drop)
	j.others = judgeOtherFiles(before, after, originalMap)
	return j
}
