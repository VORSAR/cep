package main

// compareTestMoves is K5 for every Go moves entry: the declarations resolved at both sides, the closure map, the moved
// and copied declarations compared pairwise under it, the qualifiers, the harness, the row kinds and the path literals.
func compareTestMoves(_, _ *typeCheckedSide, _, _ side, _ *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	return exemptions{}, nil, nil, []string{"move is not built"}
}
