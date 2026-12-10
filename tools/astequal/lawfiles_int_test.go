package main

import (
	"slices"
	"strings"
	"testing"
)

// floorEdit is an integer min_wants edit of file at pointer.
func floorEdit(file, pointer string, from, to int) lawEdit {
	return lawEdit{file: file, pointer: pointer, hasPointer: true, isInt: true, fromInt: from, toInt: to}
}

const (
	floorRegistry = `{"schema": 1, "rows": [{"id": "unit", "expected_scope": ["git", "x"], "min_wants": 3}, ` +
		`{"id": "pytests-runner", "expected_scope": ["git", "y"], "min_wants": 86}]}`
	floorLaw = `{"schema": 1, "instruments": [{"id": "i-unit", "row": "unit", "min_wants": 3}, ` +
		`{"id": "i-runner", "row": "pytests-runner", "min_wants": 86}]}`
)

func TestIntegerFloorEditIsApplied(t *testing.T) {
	t.Parallel()
	after := strings.Replace(floorRegistry, `"min_wants": 86`, `"min_wants": 85`, 1)
	m := &renameMap{schema: 2, edits: []lawEdit{floorEdit("gate/registry.json", "/rows/1/min_wants", 86, 85)}}
	checkRuleJ(t, "gate/registry.json", floorRegistry, after, m, nil, nil)
	checkRuleJ(t, "gate/registry.json", floorRegistry, after, &renameMap{schema: 2},
		[]string{"gate/registry.json: /rows/1/min_wants: 86 → 85, want 86"}, nil)
}

func TestIntegerEditAgainstAnotherValueIsRefused(t *testing.T) {
	t.Parallel()
	after := strings.Replace(floorRegistry, `"min_wants": 86`, `"min_wants": 84`, 1)
	m := &renameMap{schema: 2, edits: []lawEdit{floorEdit("gate/registry.json", "/rows/1/min_wants", 85, 84)}}
	checkRuleJ(t, "gate/registry.json", floorRegistry, after, m, nil,
		[]string{"edits[0]: gate/registry.json /rows/1/min_wants holds 86, not 85"})
}

func TestIntegerFloorEditsPairAcrossRegistryAndLaw(t *testing.T) {
	t.Parallel()
	registry := floorEdit("gate/registry.json", "/rows/1/min_wants", 86, 85)
	law := floorEdit("gate/law.json", "/instruments/1/min_wants", 86, 85)
	otherRow := floorEdit("gate/law.json", "/instruments/0/min_wants", 86, 85)
	for _, c := range []struct {
		name  string
		edits []lawEdit
		want  []string
	}{
		{"paired", []lawEdit{registry, law}, nil},
		{"the law edit missing", []lawEdit{registry}, []string{"edits[0]: min_wants of row pytests-runner moves " +
			"86 → 85 in gate/registry.json and not in gate/law.json"}},
		{"the registry edit missing", []lawEdit{{file: "gate/nets.json"}, law}, []string{"edits[1]: min_wants of " +
			"row pytests-runner moves 86 → 85 in gate/law.json and not in gate/registry.json"}},
		{"the law edit on another row", []lawEdit{registry, otherRow}, []string{
			"edits[0]: min_wants of row pytests-runner moves 86 → 85 in gate/registry.json and not in gate/law.json",
			"edits[1]: min_wants of row unit moves 86 → 85 in gate/law.json and not in gate/registry.json",
		}},
	} {
		if got := minWantsPairRefusals([]byte(floorRegistry), []byte(floorLaw), c.edits); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
