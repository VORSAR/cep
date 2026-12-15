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

// startupRefusals refuses each start-up effect the before or after tree holds, for a map whose proof rests on there
// being none, and loads each tree into its side.
func (m *renameMap) startupRefusals(before, after *side, beforeTree, afterTree string) ([]string, error) {
	if !m.restsOnPureStartup() {
		return nil, nil
	}
	loader := startupfx.NewLoader() // both sides link the same libraries
	refusedBefore, err := sideStartupRefusals(loader, "before", before, beforeTree)
	if err != nil {
		return nil, err
	}
	refusedAfter, err := sideStartupRefusals(loader, "after", after, afterTree)
	return append(refusedBefore, refusedAfter...), err
}

// sideStartupRefusals loads the packages of the tree at dir into s, the side name, and refuses each start-up effect it
// holds: "<side>: <file>:<line>: <what it does>; the proof assumes …".
func sideStartupRefusals(loader *startupfx.Loader, name string, s *side, dir string) ([]string, error) {
	tree, err := loader.Load(dir)
	if err != nil {
		return nil, err
	}
	s.startup = tree
	var refused []string
	for _, f := range tree.Findings() {
		refused = append(refused, name+": "+f.String()+
			"; the proof assumes a start-up with no effects (archcheck's startup-effects check)")
	}
	return refused, nil
}
