package main

// compareRemovals proves each removed entry with a go: id: the test declared before and absent after, the
// declarations only it used removed with it, and every assertion unit it held printed for the ledger's plants.
func compareRemovals(_, _ *typeCheckedSide, _, _ side, _ *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	return exemptions{}, nil, nil, []string{"removal is not built"}
}

// compareChanged proves each changed entry with a go: id: only listed tests and the helpers only they reach differ,
// and the assertion units each group touches, adds and keeps printed for the ledger's plants.
func compareChanged(_, _ *typeCheckedSide, _, _ side, _ *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	return exemptions{}, nil, nil, []string{"body change is not built"}
}
