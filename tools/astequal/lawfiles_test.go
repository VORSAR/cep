package main

import (
	"slices"
	"testing"
)

// lawModule is the module path the rule-J tests' path forms anchor to.
const lawModule = "github.com/vorsar/cep"

func checkRuleJ(t *testing.T, path, before, after string, m *renameMap, wantDiffer, wantRefused []string) {
	t.Helper()
	differ, refused := compareRuleJ(path, []byte(before), []byte(after), m, pathFormsAnchor{module: lawModule})
	if !slices.Equal(differ, wantDiffer) || !slices.Equal(refused, wantRefused) {
		t.Errorf("compareRuleJ(%s) =\n differ %q\n refused %q\nwant\n differ %q\n refused %q",
			path, differ, refused, wantDiffer, wantRefused)
	}
}

// admStreamMap renames the field admStream to admitStream, with the given edits.
func admStreamMap(edits ...lawEdit) *renameMap {
	return &renameMap{
		goNames: []goRename{{pkg: "github.com/vorsar/cep/internal/plan", object: "state.admStream",
			path: parseObjectPath("state.admStream"), to: "admitStream"}},
		edits: edits,
	}
}

func registryEdit(pointer, from, to string) lawEdit {
	return lawEdit{file: "gate/registry.json", pointer: pointer, hasPointer: true, from: from, to: to}
}

const registryBefore = `{"schema": 1, "rows": [{"id": "unit", "timeout_s": 120, "blocking": true, "needs": null,
 "guards": "admStream 0 holds after a drain"}]}`

const registryAfterEdited = `{"schema": 1, "rows": [{"id": "unit", "timeout_s": 120, "blocking": true, "needs": null,
 "guards": "admitStream 0 holds after a drain"}]}`

// TestRenamedRegistryTimeoutChangedUnequal is design note §6 case 23 (rule J): a number changed beside a rename.
func TestRenamedRegistryTimeoutChangedUnequal(t *testing.T) {
	t.Parallel()
	after := `{"schema": 1, "rows": [{"id": "unit", "timeout_s": 240, "blocking": true, "needs": null,
 "guards": "admitStream 0 holds after a drain"}]}`
	m := admStreamMap(registryEdit("/rows/0/guards", "admStream", "admitStream"))
	checkRuleJ(t, "gate/registry.json", registryBefore, after, m,
		[]string{"gate/registry.json: /rows/0/timeout_s: 120 → 240, want 120"}, nil)
}

// TestRenamedLawCodeChangedUnequal is design note §6 case 23 (rule J): a law entry's string changed with no edit.
func TestRenamedLawCodeChangedUnequal(t *testing.T) {
	t.Parallel()
	before := `{"schema": 1, "paths": [{"path": "gate/nets.json", "kind": "nets"}, {"path": "api/", "kind": "golden"}]}`
	after := `{"schema": 1, "paths": [{"path": "gate/nets.json", "kind": "nets"}, {"path": "api/", "kind": "goldens"}]}`
	checkRuleJ(t, "gate/law.json", before, after, admStreamMap(),
		[]string{`gate/law.json: /paths/1/kind: "golden" → "goldens", want "golden"`}, nil)
}

func TestRenamedRegistryEditListedEqual(t *testing.T) {
	t.Parallel()
	m := admStreamMap(registryEdit("/rows/0/guards", "admStream", "admitStream"))
	checkRuleJ(t, "gate/registry.json", registryBefore, registryAfterEdited, m, nil, nil)
	// The same edit, located by its line within the value.
	before := `{"rows": [{"guards": "drain\nadmStream 0 holds;\nadmStream 1 holds"}]}`
	after := `{"rows": [{"guards": "drain\nadmitStream 0 holds;\nadmStream 1 holds"}]}`
	byLine := registryEdit("/rows/0/guards", "admStream", "admitStream")
	byLine.line = 2
	checkRuleJ(t, "gate/registry.json", before, after, admStreamMap(byLine), nil, nil)
	// Without its edit the same change differs.
	checkRuleJ(t, "gate/registry.json", registryBefore, registryAfterEdited, admStreamMap(), []string{
		`gate/registry.json: /rows/0/guards: "admStream 0 holds after a drain" → "admitStream 0 holds after a drain", ` +
			`want "admStream 0 holds after a drain"`}, nil)
}

// launcherMove is a .py files move whose path reaches gate/law.json.
var launcherMove = []pathMove{{from: "gate/bench/launcher.py", to: "gate/bench/proc.py"}}

const lawLauncherBefore = `{"paths": [{"path": "gate/bench/launcher.py", "kind": "driver", "note": "see gate/bench/launcher.py"},
 {"path": "gate.bench.launcher.main", "kind": "entry"}]}`

const lawLauncherAfter = `{"paths": [{"path": "gate/bench/proc.py", "kind": "driver", "note": "see gate/bench/launcher.py"},
 {"path": "gate.bench.proc.main", "kind": "entry"}]}`

func TestRenamedPathFormSubstitutedEqual(t *testing.T) {
	t.Parallel()
	checkRuleJ(t, "gate/law.json", lawLauncherBefore, lawLauncherAfter, &renameMap{files: launcherMove}, nil, nil)
	// The prose holding the path is not substituted: changing it differs.
	after := `{"paths": [{"path": "gate/bench/proc.py", "kind": "driver", "note": "see gate/bench/proc.py"},
 {"path": "gate.bench.proc.main", "kind": "entry"}]}`
	checkRuleJ(t, "gate/law.json", lawLauncherBefore, after, &renameMap{files: launcherMove}, []string{
		`gate/law.json: /paths/0/note: "see gate/bench/launcher.py" → "see gate/bench/proc.py", want "see gate/bench/launcher.py"`},
		nil)
}

func TestRenamedEditPathFormsAlreadyMakeRefused(t *testing.T) {
	t.Parallel()
	m := &renameMap{files: launcherMove, edits: []lawEdit{
		{file: "gate/law.json", pointer: "/paths/1/path", hasPointer: true, from: "launcher", to: "proc"},
	}}
	checkRuleJ(t, "gate/law.json", lawLauncherBefore, lawLauncherAfter, m, nil,
		[]string{"edits[0]: the path forms already make this change"})
}

func TestRenamedEditNotFoundRefused(t *testing.T) {
	t.Parallel()
	m := admStreamMap(
		registryEdit("/rows/0/id", "admStream", "admitStream"),
		registryEdit("/rows/3/guards", "admStream", "admitStream"),
		registryEdit("/rows/0/timeout_s", "admStream", "admitStream"),
		lawEdit{file: "gate/law.json", pointer: "/rows/0/guards", hasPointer: true, from: "admStream", to: "admitStream"},
		registryEdit("/rows/0/guards", "admStream", "admitStream"),
	)
	checkRuleJ(t, "gate/registry.json", registryBefore, registryAfterEdited, m, nil, []string{
		`edits[0]: "admStream" not found in gate/registry.json /rows/0/id`,
		`edits[1]: "admStream" not found in gate/registry.json /rows/3/guards`,
		`edits[2]: "admStream" not found in gate/registry.json /rows/0/timeout_s`,
	})
}

func TestRenamedEditNotARenameRefused(t *testing.T) {
	t.Parallel()
	after := `{"schema": 1, "rows": [{"id": "unit", "timeout_s": 120, "blocking": true, "needs": null,
 "guards": "admissionFlow 0 holds after a drain"}]}`
	m := admStreamMap(registryEdit("/rows/0/guards", "admStream", "admissionFlow"))
	checkRuleJ(t, "gate/registry.json", registryBefore, after, m, nil, []string{
		`edits[0]: "admStream" → "admissionFlow" is not a rename under this map ` +
			`(admStream → admissionFlow is not a pair of the map)`})
}

func TestRenamedEditListedUnchangedRefused(t *testing.T) {
	t.Parallel()
	m := admStreamMap(registryEdit("/rows/0/guards", "admStream", "admitStream"))
	checkRuleJ(t, "gate/registry.json", registryBefore, registryBefore, m, nil,
		[]string{"edits[0]: listed but gate/registry.json /rows/0/guards is unchanged"})
}

func TestRuleJKeyOrderChangedUnequal(t *testing.T) {
	t.Parallel()
	before := `{"timeouts": {"unit": 1, "race": 2.5}}`
	after := `{"timeouts": {"race": 2.5, "unit": 1}}`
	checkRuleJ(t, "gate/registry.json", before, after, admStreamMap(), []string{
		`gate/registry.json: /timeouts: {"unit":1,"race":2.5} → {"race":2.5,"unit":1}, want {"unit":1,"race":2.5}`}, nil)
}

func TestRuleJDuplicateKeyRefused(t *testing.T) {
	t.Parallel()
	checkRuleJ(t, "gate/law.json", `{"paths": [{"path": "a", "path": "b"}]}`, `{"paths": []}`, admStreamMap(), nil,
		[]string{`gate/law.json: duplicate key "path"`})
	checkRuleJ(t, "gate/law.json", `{"paths": []}`, `{"paths": [], "paths": []}`, admStreamMap(), nil,
		[]string{`gate/law.json: duplicate key "paths"`})
}

func TestRuleJImportRulesKeySubstituted(t *testing.T) {
	t.Parallel()
	m := &renameMap{packages: []pathMove{{from: "io", to: "cepio"}}}
	before := `{"module": "github.com/vorsar/cep", "allow": {"": ["internal/plan", "io"], "io": [], "io/*": ["", "io"],
 "iox": ["io/fs"]}}`
	after := `{"module": "github.com/vorsar/cep", "allow": {"": ["internal/plan", "cepio"], "cepio": [], "cepio/*": ["", "cepio"],
 "iox": ["io/fs"]}}`
	checkRuleJ(t, importRulesFile, before, after, m, nil, nil)
	// A key the path forms move, left unmoved, differs at its object.
	unmoved := `{"module": "github.com/vorsar/cep", "allow": {"": ["internal/plan", "cepio"], "cepio": [], "io/*": ["", "cepio"],
 "iox": ["io/fs"]}}`
	checkRuleJ(t, importRulesFile, before, unmoved, m, []string{importRulesFile + `: /allow: ` +
		`{"":["internal/plan","io"],"io":[],"io/*":["","io"],"iox":["io/fs"]} → ` +
		`{"":["internal/plan","cepio"],"cepio":[],"io/*":["","cepio"],"iox":["io/fs"]}, ` +
		`want {"":["internal/plan","cepio"],"cepio":[],"cepio/*":["","cepio"],"iox":["io/fs"]}`}, nil)
}
