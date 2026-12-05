package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// floorMoveVerdict runs compareKindSides over moveFixture-like sides of a move of TestA from p to q that also moves
// the pytests-runner floor 86 → 85 in the registry and, when lawToo, in the law, with the map's integer edits.
func floorMoveVerdict(t *testing.T, lawToo bool) renameOutcome {
	t.Helper()
	lawAfter := floorLaw
	edits := []lawEdit{floorEdit("gate/registry.json", "/rows/1/min_wants", 86, 85)}
	if lawToo {
		lawAfter = strings.Replace(floorLaw, `"row": "pytests-runner", "min_wants": 86`,
			`"row": "pytests-runner", "min_wants": 85`, 1)
		edits = append(edits, floorEdit("gate/law.json", "/instruments/1/min_wants", 86, 85))
	}
	registryAfter := strings.Replace(floorRegistry, `"min_wants": 86`, `"min_wants": 85`, 1)
	fset := token.NewFileSet()
	b := module(t, fset, "p/p.go", moveProd, "p/a_test.go", moveTestFile("p_test", "1")+
		"\nfunc TestB(t *testing.T) { _ = helper() }\n", "gate/registry.json", floorRegistry, "gate/law.json", floorLaw)
	a := module(t, fset, "p/p.go", moveProd, "p/a_test.go", stayBehindFile, "q/a_test.go", moveTestFile("q_test", "1"),
		"gate/registry.json", registryAfter, "gate/law.json", lawAfter)
	b.changed = []string{"gate/law.json", "gate/registry.json", "p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	m := testAMove(nil, helperCopy)
	m.edits = edits
	o, err := compareKindSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

func TestIntegerFloorEditUnpairedInAMoveIsRefused(t *testing.T) {
	t.Parallel()
	want := "edits[0]: min_wants of row pytests-runner moves 86 → 85 in gate/registry.json and not in gate/law.json"
	if o := floorMoveVerdict(t, false); !slices.Contains(o.refused, want) {
		t.Fatalf("refused %q, want it to hold %q", o.refused, want)
	}
	if o := floorMoveVerdict(t, true); slices.ContainsFunc(o.refused, func(s string) bool {
		return strings.Contains(s, "min_wants")
	}) {
		t.Fatalf("paired: refused %q, want no floor refusal", o.refused)
	}
}
