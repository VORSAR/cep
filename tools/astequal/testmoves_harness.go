package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// harnessLines are K5's harness checks over H of each move's from and to at both sides: check 1, from's testmain,
// init and blank vars before equal to's after, adding goleak's VerifyTestMain allowed (stricter); check 2, each flag
// the moved code reads keeps its flag call and is registered once at to; check 3, a move commit changes no harness,
// the moved and copied flag variables left out.
func (mp *moveProof) harnessLines() (printed, differ, refused []string) {
	dirs := map[string]bool{}
	for _, mv := range mp.m.moves {
		dirs[mv.from], dirs[mv.to] = true, true
	}
	kb, ka := newSymbolicKeyer(mp.bc, map[string]string{}), newSymbolicKeyer(mp.ac, map[string]string{})
	rb, ra := rewriteToSymbolicKeys(mp.bc, kb, dirs), rewriteToSymbolicKeys(mp.ac, ka, dirs)
	defer restoreSpellings(rb)
	defer restoreSpellings(ra)
	hb, ha := map[string]harness{}, map[string]harness{}
	for dir := range dirs {
		hb[dir], ha[dir] = harnessOf(rb, dir), harnessOf(ra, dir)
	}
	moved := map[string]string{} // a moved or copied flag variable's before key → its after key
	for _, p := range mp.pairs {
		if p.before != nil && p.after != nil {
			moved[packageRelative(kb.key(p.before), p.before.Pkg().Path())] =
				packageRelative(ka.key(p.after), p.after.Pkg().Path())
		}
	}
	for _, mv := range mp.m.moves {
		p, d, r := entryHarnessLines(mv, hb[mv.from], ha[mv.to], moved)
		printed, differ, refused = append(printed, p...), append(differ, d...), append(refused, r...)
	}
	return printed, append(differ, harnessChangeLines(dirs, hb, ha, moved)...), refused
}

// entryHarnessLines are checks 1 and 2 for one move: from's harness before (b) against to's after (a).
func entryHarnessLines(mv testMove, b, a harness, moved map[string]string) (printed, differ, refused []string) {
	at := fmt.Sprintf("harness %s -> %s: ", mv.from, mv.to)
	if mv.from != mv.to {
		switch {
		case b.testmain == a.testmain:
		case b.testmain == "absent" && a.goleakOnly:
			printed = append(printed, at+"adds goleak's VerifyTestMain (stricter)")
		default:
			differ = append(differ, fmt.Sprintf("%stestmain: before %s; after %s", at, b.testmainSource,
				a.testmainSource))
		}
		if !slices.Equal(b.inits, a.inits) {
			differ = append(differ, fmt.Sprintf("%sinit: before %s; after %s", at, listSource(b.initSources),
				listSource(a.initSources)))
		}
		if !slices.Equal(b.blanks, a.blanks) {
			differ = append(differ, fmt.Sprintf("%sblank vars: before %s; after %s", at, listSource(b.blankSources),
				listSource(a.blankSources)))
		}
		differ = append(differ, helperLines(at, b, a)...)
	}
	for _, before := range slices.Sorted(maps.Keys(b.flags)) {
		after, isMoved := moved[before]
		if isMoved && b.flags[before] != a.flags[after] {
			differ = append(differ, fmt.Sprintf("%sflag %s: before %s; after %s", at, strings.TrimPrefix(before, "§."),
				b.flagSources[before], cmp.Or(a.flagSources[after], "absent")))
		}
	}
	return printed, differ, registeredTwice(mv.to, a)
}

// helperLines name each helper the two harnesses reach whose body differs, or that only one reaches.
func helperLines(at string, b, a harness) []string {
	keys := slices.AppendSeq(slices.Collect(maps.Keys(b.helpers)), maps.Keys(a.helpers))
	var differ []string
	for _, key := range slices.Compact(slices.Sorted(slices.Values(keys))) {
		if b.helpers[key] != a.helpers[key] {
			differ = append(differ, fmt.Sprintf("%shelper %s: before %s; after %s", at, strings.TrimPrefix(key, "§."),
				cmp.Or(b.helperSources[key], "absent"), cmp.Or(a.helperSources[key], "absent")))
		}
	}
	return differ
}

// registeredTwice refuses a flag name two variables of to's binary register after the move.
func registeredTwice(to string, a harness) []string {
	count := map[string]int{}
	for _, name := range a.flagNames {
		count[name]++
	}
	var refused []string
	for _, name := range slices.Sorted(maps.Keys(count)) {
		if count[name] > 1 {
			refused = append(refused, fmt.Sprintf("harness %s: flag %s is registered twice after the move", to, name))
		}
	}
	return refused
}

// listSource prints a part's sources, "none" for none.
func listSource(sources []string) string {
	if len(sources) == 0 {
		return "none"
	}
	return strings.Join(sources, " | ")
}

// harnessChangeLines is check 3: H of each directory equal at both sides, the moved and copied flags left out.
func harnessChangeLines(dirs map[string]bool, hb, ha map[string]harness, moved map[string]string) []string {
	exempt := map[string]bool{}
	for before, after := range moved {
		exempt[before], exempt[after] = true, true
	}
	var differ []string
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		for _, part := range harnessParts(hb[dir], ha[dir], exempt) {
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
	bHelpers, aHelpers := maps.Clone(b.helpers), maps.Clone(a.helpers)
	maps.DeleteFunc(bHelpers, notMoved)
	maps.DeleteFunc(aHelpers, notMoved)
	if !maps.Equal(bHelpers, aHelpers) {
		parts = append(parts, "helpers")
	}
	bFlags, aFlags := maps.Clone(b.flags), maps.Clone(a.flags)
	maps.DeleteFunc(bFlags, notMoved)
	maps.DeleteFunc(aFlags, notMoved)
	if !maps.Equal(bFlags, aFlags) {
		parts = append(parts, "flags")
	}
	return parts
}
