package main

import (
	"go/token"
	"maps"
	"slices"
	"strings"
)

// judgeNets is rule N (design note §2.9) wired to one commit's sides: gate/nets.json's bytes at each side, the
// sources of every net whose mutation changed, the line maps of their changed files, and the rename compare of each
// such net's mutants (tie 2). A needed source a side does not hold is refused before rule N runs.
func judgeNets(beforeNets, afterNets []byte, before, after side, m *renameMap) (differ, refused []string) {
	anchor := pathFormsAnchor{before.module, before.tracked}
	sources := netsSources{before: map[string][]byte{}, after: map[string][]byte{}, lineMaps: map[string]map[int]int{},
		anchor: anchor}
	beforePaths, afterPaths := changedNetPaths(beforeNets, afterNets), changedNetPaths(afterNets, beforeNets)
	refused = append(loadNetSources(beforePaths, before, "before", sources.before),
		loadNetSources(afterPaths, after, "after", sources.after)...)
	if len(refused) > 0 {
		return nil, refused
	}
	for _, p := range beforePaths {
		beforeSource, afterSource := sources.before[p], after.files[applyNetsFieldPathForms("file", p, m, anchor)]
		if afterSource != nil && string(beforeSource) != string(afterSource) {
			sources.lineMaps[p] = sourceLineMap(beforeSource, afterSource)
		}
	}
	return compareRuleN(beforeNets, afterNets, m, sources, renamedMutantComparer(before, after, m))
}

// loadNetSources copies each path's bytes from the side into sources; a path the side does not hold is refused.
func loadNetSources(paths []string, s side, sideName string, sources map[string][]byte) (refused []string) {
	for _, p := range paths {
		body, ok := s.files[p]
		if !ok {
			refused = append(refused, p+" changed but its bytes were not loaded at the "+sideName+" side")
			continue
		}
		sources[p] = body
	}
	return refused
}

// changedNetPaths is every path the mutation of a net of nets names (its file, or each +++ path of its patch) when
// that net's mutation fields differ from the same id's in other, or other has no such net; sorted, each once. A
// file that does not decode names nothing (rule N refuses it).
func changedNetPaths(nets, other []byte) []string {
	mutations := netMutationsByID(other)
	var paths []string
	for _, net := range decodedNets(nets) {
		if mutation, paired := mutations[net.stringAt("id")]; paired && mutation == netMutation(net) {
			continue
		}
		if patch, isPatch := net.vals["patch"].(string); isPatch {
			hunks, _ := readNetsPatch(patch)
			for _, hunk := range hunks {
				paths = append(paths, hunk.path)
			}
			continue
		}
		paths = append(paths, net.stringAt("file"))
	}
	return slices.Compact(slices.Sorted(slices.Values(paths)))
}

// decodedNets is the nets array's objects of a gate/nets.json; nil when it does not decode.
func decodedNets(nets []byte) (objects []*jsonObject) {
	top, refusal := decodeLawFile(netsFile, nets)
	topObject, isObject := top.(*jsonObject)
	if refusal != "" || !isObject {
		return nil
	}
	for _, net := range topObject.listAt("nets") {
		if object, isNet := net.(*jsonObject); isNet {
			objects = append(objects, object)
		}
	}
	return objects
}

// netMutationsByID maps each net's id to its mutation fields' canonical text.
func netMutationsByID(nets []byte) map[string]string {
	mutations := map[string]string{}
	for _, net := range decodedNets(nets) {
		mutations[net.stringAt("id")] = netMutation(net)
	}
	return mutations
}

// netMutation is a net's mutation fields as one text, each field's JSON in a fixed order.
func netMutation(net *jsonObject) string {
	var fields []string
	for _, field := range []string{"file", "find", "replace", "patch", "pkg"} {
		fields = append(fields, netsValueJSON(net, field))
	}
	return strings.Join(fields, "\x00")
}

// pythonNetRefusal, mutantTypeCheckRefusal and mutantCompareRefusal are tie 2's refusals (design note §2.9 rule N);
// mutantCompareRefusal is one line of a refused rename compare of two mutants that type-check, under the net's id.
func pythonNetRefusal(netID string) string {
	return "net " + netID + ": a Python net under a Go map; the Python proof judges it"
}

func mutantTypeCheckRefusal(netID, sideName string) string {
	return "net " + netID + ": the mutant does not type-check at " + sideName +
		"; prove it by nets-anchors and list it for the reviewers"
}

func mutantCompareRefusal(netID, line string) string {
	return "net " + netID + ": the mutant compare refused: " + line
}

// renamedMutantComparer is tie 2 for one commit: each side with the net's mutated files swapped in, both
// type-checked on the compare's file set (side.fileSet: the external importer's positions are in it, and on a new
// one an imported object's position can fall in a module file and read as a module object), then the rename
// compare of the two (compareCheckedMutants). A Python net (one language per map) or a mutant that does not
// type-check at a side is refused.
func renamedMutantComparer(before, after side, m *renameMap) netsMutantComparer {
	return func(netID string, beforeMutant, afterMutant map[string][]byte) (difference string, refused []string) {
		mutated := slices.Concat(slices.Collect(maps.Keys(beforeMutant)), slices.Collect(maps.Keys(afterMutant)))
		if slices.ContainsFunc(mutated, func(p string) bool { return strings.HasSuffix(p, ".py") }) {
			return "", []string{pythonNetRefusal(netID)}
		}
		mutantBefore, mutantAfter := movedSide(withMutant(before, beforeMutant), m), withMutant(after, afterMutant)
		fset := before.fileSet
		if fset == nil {
			fset = token.NewFileSet()
		}
		bc, err := checkSide(mutantBefore, fset)
		if err != nil {
			return "", []string{mutantTypeCheckRefusal(netID, "before")}
		}
		ac, err := checkSide(mutantAfter, fset)
		if err != nil {
			return "", []string{mutantTypeCheckRefusal(netID, "after")}
		}
		return compareCheckedMutants(netID, typedSides{mutantBefore, mutantAfter, bc, ac}, movedMap(before, m))
	}
}

// compareCheckedMutants is the rename compare (§2.3) of two type-checked mutants under the map as movedMap names it:
// the go[] entries resolved and the listed Go literals located at the before mutant, then, those refusing nothing,
// the literals applied and the canonical forms compared (compareRewritten, whose refusal is a differing order when
// nothing else differs). Each refusal line is refused under the net's id (mutantCompareRefusal), in its order;
// else the first differing key is the difference.
func compareCheckedMutants(netID string, mutants typedSides, moved *renameMap) (difference string, refused []string) {
	bc := mutants.beforeTypeChecked
	targets, compareRefused := bc.resolveTargets(moved)
	literals, literalRefused := locateGoLiterals(bc, mutants.before, mutants.after, moved)
	if compareRefused = append(compareRefused, literalRefused...); len(compareRefused) == 0 {
		applyGoLiterals(literals)
		v := compareRewritten(mutants, targets, newSpellings(targets, moved))
		compareRefused = v.refused
		if len(v.differ) > 0 {
			difference = strings.TrimSuffix(v.differ[0], " differs")
		}
	}
	if len(compareRefused) == 0 {
		return difference, nil
	}
	for _, line := range compareRefused {
		refused = append(refused, mutantCompareRefusal(netID, line))
	}
	return "", refused
}

// withMutant is s with the mutated files in place of its own, each also in its changed list.
func withMutant(s side, mutant map[string][]byte) side {
	s.files = maps.Clone(s.files)
	maps.Copy(s.files, mutant)
	s.changed = slices.Compact(slices.Sorted(slices.Values(slices.Concat(s.changed, slices.Collect(maps.Keys(mutant))))))
	return s
}

// sourceLineMap is the line diff of a changed source file (design note §2.9 rule N, tie 1): each 1-based before line
// a longest common subsequence of whole lines keeps maps to its after line; a changed block between kept lines maps
// line by line when both sides of it have the same number of lines (a rename in place), else only its first line to
// the after block's first line (a rewrap). The line after the last maps too, so a block's end is always known.
func sourceLineMap(before, after []byte) map[int]int {
	b, a := strings.SplitAfter(string(before), "\n"), strings.SplitAfter(string(after), "\n")
	common := make([][]int32, len(b)+1) // common[i][j]: the longest common subsequence of b[i:] and a[j:]
	for i := range common {
		common[i] = make([]int32, len(a)+1)
	}
	for i := len(b) - 1; i >= 0; i-- {
		for j := len(a) - 1; j >= 0; j-- {
			if b[i] == a[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	lines := map[int]int{}
	blockBefore, blockAfter := 0, 0 // where the current changed block starts
	for i, j := 0, 0; i < len(b) && j < len(a); {
		switch {
		case b[i] == a[j]:
			mapChangedBlock(lines, blockBefore, i, blockAfter, j)
			lines[i+1] = j + 1
			i, j = i+1, j+1
			blockBefore, blockAfter = i, j
		case common[i+1][j] >= common[i][j+1]:
			i++
		default:
			j++
		}
	}
	return lines
}

// mapChangedBlock maps the before lines [fromBefore, toBefore) of a changed block to the after lines
// [fromAfter, toAfter) (0-based): line by line when the lengths agree, else the first line only.
func mapChangedBlock(lines map[int]int, fromBefore, toBefore, fromAfter, toAfter int) {
	switch {
	case fromBefore == toBefore || fromAfter == toAfter:
	case toBefore-fromBefore == toAfter-fromAfter:
		for k := range toBefore - fromBefore {
			lines[fromBefore+k+1] = fromAfter + k + 1
		}
	default:
		lines[fromBefore+1] = fromAfter + 1
	}
}
