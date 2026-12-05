package main

// compareMerges proves each merges entry: every dropped copy equal to the kept one, the dropped copies gone after, the
// kept copy unchanged, and every other compared declaration equal with each use of a dropped copy read as a use of the
// kept one.
func compareMerges(_, _ *typeCheckedSide, _, _ side, _ *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	return exemptions{}, nil, nil, []string{"merge is not built"}
}
