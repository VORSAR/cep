package main

import (
	"fmt"
	"maps"
	"slices"
)

// harnessChangeDiffer is K5's harness check 3: a move commit changes no harness, so H of each move's from and to is
// equal at both sides, the flags of the moved and copied flag variables left out (check 2 judges those).
func (mp *moveProof) harnessChangeDiffer() []string {
	dirs := map[string]bool{}
	for _, mv := range mp.m.moves {
		dirs[mv.from], dirs[mv.to] = true, true
	}
	kb, ka := newSymbolicKeyer(mp.bc, map[string]string{}), newSymbolicKeyer(mp.ac, map[string]string{})
	rb, ra := rewriteToSymbolicKeys(mp.bc, kb, dirs), rewriteToSymbolicKeys(mp.ac, ka, dirs)
	defer restoreSpellings(rb)
	defer restoreSpellings(ra)
	moved := map[string]bool{} // the moved and copied declarations' package-relative keys
	for _, p := range mp.pairs {
		if p.before != nil {
			moved[packageRelative(kb.key(p.before), p.before.Pkg().Path())] = true
		}
		if p.after != nil {
			moved[packageRelative(ka.key(p.after), p.after.Pkg().Path())] = true
		}
	}
	var differ []string
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		for _, part := range harnessParts(harnessOf(rb, dir), harnessOf(ra, dir), moved) {
			differ = append(differ, fmt.Sprintf("harness %s: %s changed in a move commit", dir, part))
		}
	}
	return differ
}

// harnessParts names the parts in which two harnesses differ, in H's order, the flags of moved left out.
func harnessParts(b, a harness, moved map[string]bool) []string {
	var parts []string
	if b.testmain != a.testmain {
		parts = append(parts, "testmain")
	}
	if !slices.Equal(b.inits, a.inits) {
		parts = append(parts, "init")
	}
	if !slices.Equal(b.blanks, a.blanks) {
		parts = append(parts, "blank vars")
	}
	notMoved := func(key, _ string) bool { return moved[key] }
	bFlags, aFlags := maps.Clone(b.flags), maps.Clone(a.flags)
	maps.DeleteFunc(bFlags, notMoved)
	maps.DeleteFunc(aFlags, notMoved)
	if !maps.Equal(bFlags, aFlags) {
		parts = append(parts, "flags")
	}
	return parts
}
