package main

import (
	"slices"
	"strings"

	"github.com/vorsar/cep/tools/archcheck/startupfx"
)

// No proof compares everything a start-up's order decides: a move leaves variables out of the compared order, a package
// rename changes the order in which a binary starts its packages, and every change of an import may. Each holds only
// when no module code does more at start-up than compute its variables. The proof checks that rule itself, over the
// whole tree of each side it compares: the gate's archcheck row may never have judged either.

// changesGo reports a commit that adds, deletes or changes a Go file.
func changesGo(before, after *side) bool {
	isGo := func(name string) bool { return strings.HasSuffix(name, ".go") }
	return slices.ContainsFunc(before.changed, isGo) || slices.ContainsFunc(after.changed, isGo)
}

// startupRefusals refuses each start-up effect the before or after tree holds, for a commit that changes a Go file, and
// loads each tree into its side.
func startupRefusals(before, after *side, beforeTree, afterTree string) ([]string, error) {
	if !changesGo(before, after) {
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
