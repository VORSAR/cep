package main

import "github.com/vorsar/cep/tools/archcheck/startupfx"

// A proof that leaves a variable's place in the initialisation order, or the test binary it starts in, out of its
// compare holds only when no module code does more at start-up than compute its variables. The proof checks that rule
// itself, over the whole tree of each side it compares: the gate's archcheck row may never have judged either.

// restsOnPureStartup reports a map whose proof makes that assumption: a Go move, merge, removal or body change, whose
// compare relaxes the initialisation order (relaxedOrder), and a rename map with a reshape, whose compare does too.
// Any other rename compares every initialisation order exactly (orderRefusals), and a re-anchor changes no Go file.
func (m *renameMap) restsOnPureStartup() bool {
	switch m.kind() {
	case kindMove, kindMerge, kindRemoval, kindBodyChange:
		_, isPy := m.languages()
		return !isPy
	case kindRename:
		return len(m.reshapes) > 0
	}
	return false
}

// startupRefusals loads the packages of the before and after trees into their sides and refuses each start-up effect
// either holds, for a map whose proof rests on there being none: "<side>: <file>:<line>: <what it does>; the proof
// assumes …".
func (m *renameMap) startupRefusals(before, after *side, beforeTree, afterTree string) ([]string, error) {
	if !m.restsOnPureStartup() {
		return nil, nil
	}
	var refused []string
	for _, t := range []struct {
		name, dir string
		s         *side
	}{{"before", beforeTree, before}, {"after", afterTree, after}} {
		tree, err := startupfx.Load(t.dir)
		if err != nil {
			return nil, err
		}
		t.s.startup = tree
		for _, f := range tree.Findings() {
			refused = append(refused, t.name+": "+f.String()+
				"; the proof assumes a start-up with no effects (archcheck's startup-effects check)")
		}
	}
	return refused, nil
}
