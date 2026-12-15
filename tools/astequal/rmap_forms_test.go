package main

import (
	"reflect"
	"slices"
	"testing"
)

// Reshapes, the Python test move, a proof's exceptions and the empty from or to of a subtest edit, with the cases
// test_rename_map.py's ReshapesTestMovesAndExceptionsTest holds for the Python loader, so the two loaders give one
// message for one map.

const (
	formReshape   = `{"dir": "internal/event", "from": ["s3_2b_2_test.go"], "to": ["decode_test.go", "object_test.go"]}`
	formTestMove  = `{"from": "gate.runner.tests.test_gomods", "to": "gate.runner.tests.test_deps", "decls": ["BuiltMark"]}`
	formException = `{"unit": "internal/expr/compare_test.go:41", "reason": "no repository mutation reaches it"}`
	formPlant     = `"docs/sprints/s1-1c-13-plants/G5-7.json"`
	formNulls     = `"go:github.com/vorsar/cep/internal/expr.TestCompareNulls"`
	formRemoved   = `"id": "go:github.com/vorsar/cep/internal/validate.TestValidCorpus", "what": "test"`
	formChanged   = `"id": ` + formNulls + `, "finding": "G8-41"`
	formNetsTest  = `"file": "gate/nets.json", "net": "G2-98"`
)

// schemaTwoMap is a map of schema 2 holding lists, a JSON object's members written in source order.
func schemaTwoMap(lists string) []byte {
	return []byte(`{"schema": 2, "commit": "test(x): one change", ` + lists + `}`)
}

func TestRenameMapHoldsReshapesAndExceptions(t *testing.T) {
	t.Parallel()
	m, err := loadMap("m.json", schemaTwoMap(`"reshapes": [`+formReshape+`, {"dir": ".", "from": ["s3_2b_2_test.go"], `+
		`"to": ["decode_test.go", "object_test.go"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := []testReshape{
		{dir: "internal/event", from: []string{"s3_2b_2_test.go"}, to: []string{"decode_test.go", "object_test.go"}},
		{dir: ".", from: []string{"s3_2b_2_test.go"}, to: []string{"decode_test.go", "object_test.go"}},
	}
	if !reflect.DeepEqual(m.reshapes, want) {
		t.Errorf("reshapes:\n got %+v\nwant %+v", m.reshapes, want)
	}
	proof := `"proof": {"plants": [` + formPlant + `], "exceptions": [` + formException +
		`, {"unit": "a_test.go:7", "reason": "no repository mutation reaches it"}]}`
	held := []plantException{
		{unit: "internal/expr/compare_test.go:41", reason: "no repository mutation reaches it"},
		{unit: "a_test.go:7", reason: "no repository mutation reaches it"},
	}
	changed, err := loadMap("m.json", schemaTwoMap(`"changed": [{`+formChanged+`, `+proof+`}]`))
	if err != nil {
		t.Fatal(err)
	}
	if got := changed.changed[0].exceptions; !reflect.DeepEqual(got, held) {
		t.Errorf("changed exceptions:\n got %+v\nwant %+v", got, held)
	}
	removed, err := loadMap("m.json", schemaTwoMap(`"removed": [{`+formRemoved+`, `+proof+`}]`))
	if err != nil {
		t.Fatal(err)
	}
	if got := removed.removed[0].exceptions; !reflect.DeepEqual(got, held) {
		t.Errorf("removed exceptions:\n got %+v\nwant %+v", got, held)
	}
	plain, err := loadMap("m.json", schemaTwoMap(`"changed": [{`+formChanged+`, "proof": {"plants": [`+formPlant+`]}}]`))
	if err != nil || plain.changed[0].exceptions != nil {
		t.Errorf("a proof with no exceptions: got %v, %+v", err, plain)
	}
}

func TestRenameMapReshapesTestMovesAndExceptionsBesideTheOtherKeys(t *testing.T) {
	t.Parallel()
	goRename := `"go": [{"pkg": "github.com/vorsar/cep/internal/runtime", "object": "drain", "to": "flush"}]`
	pyRename := `"py": [{"module": "gate.runner.tests.test_x", "object": "wrapper", "to": "files_wrapper"}]`
	goMove := `"moves": [{"from": ".", "to": "conformance", "decls": ["cep_test.TestX"]}]`
	netsTest := formNetsTest + `, "field": "test"`
	pyCopy := `{"from": "gate.runner.tests.test_rows_go", "to": "gate.runner.tests.support_rows", "decls": [], ` +
		`"copies": [{"from": "gate.runner.tests.test_rows_go:wrapper", "to": "gate.runner.tests.support_rows:wrapper"}]}`
	cases := []struct{ lists, want string }{
		{`"reshapes": []`, "nothing to rename"},
		{`"reshapes": [` + formReshape + `], ` + pyRename, "a map renames in one language; split the commit"},
		{`"reshapes": [` + formReshape + `], ` + goRename, ""},
		{`"reshapes": [` + formReshape + `], ` + goMove, "a rename and a move in one map; split the commit"},
		{`"reshapes": [` + formReshape + `], "edits": [{` + formNetsTest + `, "field": "pkg", "from": ".", "to": "x"}]`,
			"edits[0]: gate/nets.json is edited only in the coordinator's re-anchor map"},
		{`"reshapes": [{"dir": "../x", "from": "x", "to": ["a_test.go"]}]`,
			`reshapes[0]: "../x" is not a clean repo-relative directory`},
		{`"reshapes": [{"dir": "internal/event", "from": ["x.py", "y.go"], "to": ["a_test.go"]}]`,
			"reshapes[0]: reshapes is Go's; a Python module split is a test move"},
		{`"reshapes": [{"dir": "internal/event", "from": ["y.go", "x.py"], "to": ["a_test.go"]}]`,
			`reshapes[0]: "y.go" is not a test file name`},
		{`"reshapes": [{"dir": "internal/event", "from": ["a_test.go"], "to": [".x_test.go"]}]`,
			`reshapes[0]: ".x_test.go" is a file go ignores`},
		{`"reshapes": [{"dir": "internal/event", "from": ["a_test.go"], "to": ["_test.go"]}]`,
			`reshapes[0]: "_test.go" is a file go ignores`},
		{`"reshapes": [{"dir": "internal/event", "from": ["s3_2b_2_test.go"], "to": ["s3_2b_2_test.go"]}]`, ""},
		{`"reshapes": [` + formReshape + `, {"dir": "internal/event", "from": ["x_test.go"], ` +
			`"to": ["decode_test.go", "object_test.go"]}]`, "reshapes[1]: internal/event/decode_test.go listed twice"},
		{`"reshapes": [{"dir": "a", "from": ["x_test.go"], "to": ["y_test.go"]}, ` +
			`{"dir": "b", "from": ["x_test.go"], "to": ["y_test.go"]}]`, ""},
		{`"moves": [` + formTestMove + `]`, ""},
		{`"moves": [` + formTestMove + `, ` + pyCopy + `]`, ""},
		{`"moves": [{"from": "gate.runner.tests.test_gomods", "to": "gate.proofs.drivers.helpers", ` +
			`"decls": ["BuiltMark"]}]`, ""},
		{`"moves": [{"from": "gate.proofs.drivers.helpers", "to": "gate.runner.tests.test_deps", ` +
			`"decls": ["BuiltMark"]}]`, "moves[0]: a test move takes tests from a test module"},
		{`"moves": [{"from": "gate.runner.tests.support_deps", "to": "gate.runner.tests.test_deps", ` +
			`"decls": ["BuiltMark"]}]`, "moves[0]: a test move takes tests from a test module"},
		{`"moves": [{"from": "gate.runner.tests.test_gomods", "to": "gate.runner.tests.test_deps", ` +
			`"decls": ["BuiltMark", "BuiltMark"]}]`, "moves[0]: decls[1]: BuiltMark listed twice"},
		{`"moves": [{"from": "gate.runner.tests.test_gomods", "to": "gate.runner.tests.test_deps", ` +
			`"decls": ["BuiltMark"], "qualifiers": {"a": ""}}]`, "moves[0]: qualifiers is Go's"},
		{`"edits": [{` + formNetsTest + `, "field": "subtest", "from": "", "to": "race"}]`, ""},
		{`"edits": [{` + formNetsTest + `, "field": "subtest", "from": "race", "to": ""}]`, ""},
		{`"edits": [{` + formNetsTest + `, "field": "subtest", "from": "", "to": ""}]`,
			"edits[0]: from and to are the same"},
		{`"edits": [{` + netsTest + `, "from": "", "to": "TestB"}]`,
			"edits[0]: only subtest is added or dropped by an empty from or to"},
		{`"edits": [{` + formNetsTest + `, "field": "py", "from": "TestA", "to": ""}]`,
			"edits[0]: only subtest is added or dropped by an empty from or to"},
		{`"changed": [{` + formChanged + `, "proof": {"exceptions": [` + formException + `], "plants": [` + formPlant + `]}}]`,
			""},
		{`"changed": [{` + formChanged + `, "proof": {"exceptions": [` + formException + `]}}]`,
			"changed[0]: proof names plants"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [], "exceptions": [{"unit": "a_test.go:1", ` +
			`"reason": ""}]}}]`, "changed[0]: exceptions[0]: reason must be a non-empty string"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [` + formException +
			`, "x"]}}]`, "changed[0]: exceptions must be a non-empty array of objects"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": {}}}]`,
			"changed[0]: exceptions must be a non-empty array of objects"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go:1", ` +
			`"reason": 1}]}}]`, "changed[0]: exceptions[0]: reason must be a non-empty string"},
		{`"removed": [{` + formRemoved + `, "proof": {"plants": [` + formPlant + `], "exceptions": [` + formException + `]}}]`,
			""},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go:7", ` +
			`"reason": "r"}]}}]`, ""},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "internal/x/a_test.go:120", ` +
			`"reason": "r"}]}}]`, ""},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go:0", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go:07", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go:x", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": ":7", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "../a_test.go:7", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"changed": [{` + formChanged + `, "proof": {"plants": [` + formPlant + `], "exceptions": [{"unit": "a_test.go:7:", ` +
			`"reason": "r"}]}}]`, "changed[0]: exceptions[0]: unit must be <file>:<line>"},
		{`"removed": [{` + formRemoved + `, "proof": {"plants": [` + formPlant + `], "covered": "unchanged"}}]`,
			"removed[0]: proof names plants or covered"},
		{`"removed": [{` + formRemoved + `, "proof": {"exceptions": [` + formException + `]}}]`,
			"removed[0]: proof names plants or covered"},
	}
	for _, c := range cases {
		_, err := loadMap("m.json", schemaTwoMap(c.lists))
		want := ""
		if c.want != "" {
			want = "map m.json: " + c.want
		}
		if got := errorText(err); got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.lists, got, want)
		}
	}
	v1 := []byte(`{"schema": 1, "commit": "test(x): one change", "reshapes": [` + formReshape + `], ` + goRename + `}`)
	if _, err := loadMap("m.json", v1); errorText(err) != "map m.json: reshapes needs schema 2" {
		t.Errorf("a schema-1 map with reshapes: got %v", err)
	}
}

// v2EditableFields repeats editableFields' entries: a field a rename may edit, a re-anchor may edit too.
func TestASchemaTwoMapMayEditEveryFieldARenameMayEdit(t *testing.T) {
	if n := len(editableFields); len(v2EditableFields) <= n || !slices.Equal(v2EditableFields[:n], editableFields) {
		t.Errorf("v2EditableFields %q, want editableFields %q first, then more", v2EditableFields, editableFields)
	}
}
