package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The rule-N tests' world: internal/plan/state.go declares state.admStream, renamed to admitStream by
// admStreamMap; the net G5-58 plants into drain's assignment on line 8.
const (
	drainSourceBefore = "package plan\n\ntype state struct {\n\tadmStream int\n}\n\nfunc drain(s *state) {\n\ts.admStream = 0\n}\n"
	drainSourceAfter  = "package plan\n\ntype state struct {\n\tadmitStream int\n}\n\nfunc drain(s *state) {\n\ts.admitStream = 0\n}\n"
	drainSourcePath   = "internal/plan/state.go"
	drainRetired      = `[{"from": "docs/sprints/x.json#1", "reason": "a control"}]`
)

// drainNet is the net G5-58 in the real file's key order, each value overridden by changes; an empty value drops
// its key, and reanchored is written bare.
func drainNet(changes map[string]string) string {
	values := map[string]string{"id": "G5-58", "from": "docs/sprints/x.json#0", "file": drainSourcePath,
		"find": "\ts.admStream = 0\n", "replace": "\ts.admStream = 1\n", "pkg": "internal/plan", "test": "TestDrain",
		"timeout": "60s", "expect": "caught", "guards": "admStream 0 holds after a drain"}
	maps.Copy(values, changes)
	var fields []string
	for _, key := range []string{"id", "from", "file", "find", "replace", "patch", "pkg", "test", "timeout", "expect",
		"guards", "reanchored"} {
		switch value := values[key]; {
		case value == "":
		case key == "reanchored":
			fields = append(fields, strconv.Quote(key)+": "+value)
		default:
			fields = append(fields, strconv.Quote(key)+": "+strconv.Quote(value))
		}
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// netsText is a gate/nets.json holding the nets and retired.
func netsText(retired string, nets ...string) string {
	return `{"schema": 1, "nets": [` + strings.Join(nets, ", ") + `], "retired": ` + retired + "}"
}

// drainReanchored is the net G5-58 after the rename: find and replace renamed, reanchored set, guards as given.
func drainReanchored(guards string) map[string]string {
	return map[string]string{"find": "\ts.admitStream = 0\n", "replace": "\ts.admitStream = 1\n", "guards": guards,
		"reanchored": "true"}
}

func netsEdit(field, from, to string) lawEdit {
	return lawEdit{file: netsFile, net: "G5-58", field: field, hasNet: true, hasField: true, from: from, to: to}
}

// drainEdits are the find and replace edits of the rename.
func drainEdits() []lawEdit {
	return []lawEdit{netsEdit("find", "admStream", "admitStream"), netsEdit("replace", "admStream", "admitStream")}
}

func drainSources(after string, lineMaps map[string]map[int]int) netsSources {
	return netsSources{
		before:   map[string][]byte{drainSourcePath: []byte(drainSourceBefore)},
		after:    map[string][]byte{drainSourcePath: []byte(after)},
		lineMaps: lineMaps,
		anchor:   pathFormsAnchor{module: lawModule},
	}
}

func sameMutantsRenamed(string, map[string][]byte, map[string][]byte) (difference string, refused []string) {
	return "", nil
}

func checkRuleN(t *testing.T, before, after string, m *renameMap, sources netsSources, wantDiffer,
	wantRefused []string) {
	t.Helper()
	differ, refused := compareRuleN([]byte(before), []byte(after), m, sources, sameMutantsRenamed)
	if !slices.Equal(differ, wantDiffer) || !slices.Equal(refused, wantRefused) {
		t.Errorf("compareRuleN =\n differ %q\n refused %q\nwant\n differ %q\n refused %q", differ, refused, wantDiffer,
			wantRefused)
	}
}

func TestRenamedNetEditListedEqual(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(map[string]string{"reanchored": "true"}))
	after := netsText(drainRetired, drainNet(drainReanchored("admitStream 0 holds after a drain")))
	m := admStreamMap(append(drainEdits(), netsEdit("guards", "admStream", "admitStream"))...)
	checkRuleN(t, before, after, m, drainSources(drainSourceAfter, nil), nil, nil)
}

func TestRenamedNetEditUnlistedUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admStream 0 holds after a drain")))
	m := admStreamMap(netsEdit("find", "admStream", "admitStream"))
	checkRuleN(t, before, after, m, drainSources(drainSourceAfter, nil),
		[]string{"net G5-58: replace changed and no edits entry lists it"}, nil)
}

func TestRenamedNetEditNotARenameRefused(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(map[string]string{"find": "\ts.admissionStream = 0\n",
		"reanchored": "true"}))
	m := admStreamMap(netsEdit("find", "admStream", "admissionStream"))
	checkRuleN(t, before, after, m, drainSources(drainSourceAfter, nil), nil, []string{
		`edits[0]: "admStream" → "admissionStream" is not a rename under this map (admStream → admissionStream is not a pair of the map)`})
}

// TestRenamedNetReplaceBeyondSubstitutionUnequal: under rule N a replace changed beyond its listed edit is a
// difference.
func TestRenamedNetReplaceBeyondSubstitutionUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	changes := drainReanchored("admStream 0 holds after a drain")
	changes["replace"] = "\ts.admitStream = 2\n"
	after := netsText(drainRetired, drainNet(changes))
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(drainSourceAfter, nil), []string{
		`net G5-58: replace: "\ts.admStream = 1\n" → "\ts.admitStream = 2\n", want "\ts.admitStream = 1\n"`}, nil)
}

func TestRenamedNetAnchorNotTiedToSourceUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admStream 0 holds after a drain")))
	moved := strings.Replace(drainSourceAfter, "func drain", "// drain empties the stream.\nfunc drain", 1)
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(moved, nil), []string{
		"net G5-58: the anchor is not the renamed source (the after find starts on line 9 of internal/plan/state.go; " +
			"the source maps line 8 to 8)"}, nil)
}

func TestRenamedNetGuardsChangedUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admitStream 0 holds after a drain")))
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(drainSourceAfter, nil),
		[]string{"net G5-58: guards changed and no edits entry lists it"}, nil)
}

func TestRenamedNetGuardsLeftAloneEqual(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admStream 0 holds after a drain")))
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(drainSourceAfter, nil), nil, nil)
}

// TestRenamedNetGuardsEditEqual: the net G5-58's guards sentence names the renamed field and is edited by its entry.
func TestRenamedNetGuardsEditEqual(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admitStream 0 holds after a drain")))
	m := admStreamMap(append(drainEdits(), netsEdit("guards", "admStream", "admitStream"))...)
	checkRuleN(t, before, after, m, drainSources(drainSourceAfter, nil), nil, nil)
}

// TestRenamedNetGuardsEditNotARenameRefused: a guards edit goes through edits and is held to the token rule; no net
// is exempt.
func TestRenamedNetGuardsEditNotARenameRefused(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admitted stream 0 holds after a drain")))
	m := admStreamMap(append(drainEdits(), netsEdit("guards", "admStream", "admitted stream"))...)
	checkRuleN(t, before, after, m, drainSources(drainSourceAfter, nil), nil, []string{
		`edits[2]: "admStream" → "admitted stream" is not a rename under this map (runs differ in number)`})
}

func TestRenamedNetTestFieldChangedUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	changes := drainReanchored("admStream 0 holds after a drain")
	changes["test"] = "TestDrainAdmit"
	after := netsText(drainRetired, drainNet(changes))
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(drainSourceAfter, nil),
		[]string{`net G5-58: test: "TestDrain" → "TestDrainAdmit", want "TestDrain"`}, nil)
}

func TestRenamedNetRetiredReasonChangedUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(`[{"from": "docs/sprints/x.json#1", "reason": "a controller"}]`, drainNet(nil))
	checkRuleN(t, before, after, admStreamMap(), drainSources(drainSourceBefore, nil), []string{
		`retired: [{"from":"docs/sprints/x.json#1","reason":"a control"}] → ` +
			`[{"from":"docs/sprints/x.json#1","reason":"a controller"}], want ` +
			`[{"from":"docs/sprints/x.json#1","reason":"a control"}]`}, nil)
}

func TestRenamedNetReanchoredByEditsEqual(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admStream 0 holds after a drain")))
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(drainSourceAfter, nil), nil, nil)
	if !strings.Contains(after, `"reanchored": true`) || strings.Contains(before, "reanchored") {
		t.Fatalf("the fixture does not add reanchored: %s", after)
	}
}

func TestRenamedNetChangedWithoutReanchoredUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	changes := drainReanchored("admStream 0 holds after a drain")
	changes["reanchored"] = ""
	after := netsText(drainRetired, drainNet(changes))
	checkRuleN(t, before, after, admStreamMap(drainEdits()...), drainSources(drainSourceAfter, nil),
		[]string{"net G5-58: a mutation field changed and reanchored is not set"}, nil)
}

// The rewrap world: renaming admStream rewraps drain's call over two lines (line 8 becomes 8-9; 9 becomes 10).
const (
	rewrapSourceBefore = "package plan\n\ntype state struct {\n\tadmStream int\n}\n\n" +
		"func drain(s *state, a, b int) {\n\ts.admStream = compute(a, b)\n}\n"
	rewrapSourceAfter = "package plan\n\ntype state struct {\n\tadmitStream int\n}\n\n" +
		"func drain(s *state, a, b int) {\n\ts.admitStream = compute(a,\n\t\tb)\n}\n"
	rewrapPatchHead = "--- a/internal/plan/state.go\n+++ b/internal/plan/state.go\n"
	rewrapPatchBody = "-\ts.admStream = compute(a, b)\n+\ts.admStream = compute(b, a)\n"
	rewrapPatchTo   = "-\ts.admitStream = compute(a,\n-\t\tb)\n+\ts.admitStream = compute(b,\n+\t\ta)\n"
)

func rewrapSources() netsSources {
	return netsSources{
		before:   map[string][]byte{drainSourcePath: []byte(rewrapSourceBefore)},
		after:    map[string][]byte{drainSourcePath: []byte(rewrapSourceAfter)},
		lineMaps: map[string]map[int]int{drainSourcePath: {1: 1, 2: 2, 3: 3, 4: 4, 5: 5, 6: 6, 7: 7, 8: 8, 9: 10}},
		anchor:   pathFormsAnchor{module: lawModule},
	}
}

// patchNet is the net G5-58 planting by a patch instead of find and replace.
func patchNet(patch string, reanchored bool) string {
	changes := map[string]string{"file": "", "find": "", "replace": "", "patch": patch}
	if reanchored {
		changes["reanchored"] = "true"
	}
	return drainNet(changes)
}

func TestRenamedNetHunkCountFollowsSourceEqual(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -8,1 +8,1 @@\n"+rewrapPatchBody, false))
	after := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -8,2 +8,2 @@\n"+rewrapPatchTo, true))
	m := admStreamMap(netsEdit("patch", rewrapPatchBody, rewrapPatchTo))
	checkRuleN(t, before, after, m, rewrapSources(), nil, nil)
}

// TestRenamedNetHunkCountNotFromSourceUnequal: a hunk header's line counts may change only as the source diff changes
// the hunk's old block; here the new count moved by other than the source's.
func TestRenamedNetHunkCountNotFromSourceUnequal(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -8,1 +8,1 @@\n"+rewrapPatchBody, false))
	after := netsText(drainRetired, patchNet(rewrapPatchHead+"@@ -8,2 +8,3 @@\n"+rewrapPatchTo, true))
	m := admStreamMap(netsEdit("patch", rewrapPatchBody, rewrapPatchTo))
	checkRuleN(t, before, after, m, rewrapSources(),
		[]string{"net G5-58: hunk 1 header @@ -8,1 +8,1 @@ → @@ -8,2 +8,3 @@ does not follow the source"}, nil)
}

// TestRenamedNetRewrappedAnchorEqual: a find rewrapped as the source was, its edit equal ignoring spacing.
func TestRenamedNetRewrappedAnchorEqual(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(map[string]string{"find": "\ts.admStream = compute(a, b)\n",
		"replace": "\ts.admStream = compute(b, a)\n"}))
	after := netsText(drainRetired, drainNet(map[string]string{"find": "\ts.admitStream = compute(a,\n\t\tb)\n",
		"replace": "\ts.admitStream = compute(b, a)\n", "reanchored": "true"}))
	m := admStreamMap(netsEdit("find", "admStream = compute(a, b)", "admitStream = compute(a,\n\t\tb)"),
		netsEdit("replace", "admStream", "admitStream"))
	checkRuleN(t, before, after, m, rewrapSources(), nil, nil)
}

func TestRenamedNetEditListedUnchangedRefused(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admStream 0 holds after a drain")))
	m := admStreamMap(append(drainEdits(), netsEdit("guards", "admStream", "admitStream"))...)
	checkRuleN(t, before, after, m, drainSources(drainSourceAfter, nil), nil,
		[]string{"edits[2]: listed but G5-58.guards is unchanged"})
}

// TestRenamedNetMutantComparerConsulted is tie 2, the mutant compare: the comparer gets both mutants and decides.
func TestRenamedNetMutantComparerConsulted(t *testing.T) {
	t.Parallel()
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(drainReanchored("admStream 0 holds after a drain")))
	wantBefore := strings.Replace(drainSourceBefore, "admStream = 0", "admStream = 1", 1)
	wantAfter := strings.Replace(drainSourceAfter, "admitStream = 0", "admitStream = 1", 1)
	refusal := "net G5-58: the mutant does not type-check at before; prove it by nets-anchors and list it for the reviewers"
	compareRefused := []string{"net G5-58: the mutant compare refused: go[0]: example.com/m/p has no object base",
		"net G5-58: the mutant compare refused: go[1]: example.com/m/p has no object step"}
	for _, tc := range []struct {
		name, difference                 string
		refused, wantDiffer, wantRefused []string
	}{
		{name: "same", wantDiffer: nil},
		{name: "not the same", difference: "state.admitStream",
			wantDiffer: []string{"net G5-58: the after mutant is not the before mutant renamed (state.admitStream)"}},
		{name: "refused", refused: []string{refusal}, wantRefused: []string{refusal}},
		{name: "refused line by line", refused: compareRefused, wantRefused: compareRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var consulted []string
			comparer := func(id string, beforeMutant, afterMutant map[string][]byte) (string, []string) {
				consulted = append(consulted, id)
				if string(beforeMutant[drainSourcePath]) != wantBefore || string(afterMutant[drainSourcePath]) != wantAfter {
					t.Errorf("mutants %q, %q; want %q, %q", beforeMutant, afterMutant, wantBefore, wantAfter)
				}
				return tc.difference, tc.refused
			}
			differ, refused := compareRuleN([]byte(before), []byte(after), admStreamMap(drainEdits()...),
				drainSources(drainSourceAfter, nil), comparer)
			if !slices.Equal(consulted, []string{"G5-58"}) || !slices.Equal(differ, tc.wantDiffer) ||
				!slices.Equal(refused, tc.wantRefused) {
				t.Errorf("consulted %q, differ %q, refused %q; want [G5-58], %q, %q", consulted, differ, refused,
					tc.wantDiffer, tc.wantRefused)
			}
		})
	}
}

// TestRenamedNetPkgUnderPackagesMoveEqual is rule N's path forms on a net's bare pkg and file:
// a packages move internal/plan → internal/planner takes pkg "internal/plan" to "internal/planner" and the file
// under it to its moved path, with no edits entry.
func TestRenamedNetPkgUnderPackagesMoveEqual(t *testing.T) {
	t.Parallel()
	const movedSourcePath = "internal/planner/state.go"
	before := netsText(drainRetired, drainNet(nil))
	after := netsText(drainRetired, drainNet(map[string]string{"file": movedSourcePath, "pkg": "internal/planner",
		"reanchored": "true"}))
	m := &renameMap{packages: []pathMove{{from: "internal/plan", to: "internal/planner"}}}
	sources := netsSources{
		before: map[string][]byte{drainSourcePath: []byte(drainSourceBefore)},
		after:  map[string][]byte{movedSourcePath: []byte(drainSourceBefore)},
		anchor: pathFormsAnchor{module: lawModule},
	}
	checkRuleN(t, before, after, m, sources, nil, nil)
}
