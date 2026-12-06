package main

import (
	"bytes"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// schemaOneReplayCases is the number of schema-1 replay cases: each a schema-1 fixture of testdata/renamemap/valid/
// with a side pair, so an empty set is red.
const schemaOneReplayCases = 4

// schemaOneReplay is one schema-1 fixture map over a side pair, with its exit derived by hand from S1.1c-12's rules.
type schemaOneReplay struct {
	name, fixture string
	before        []string // path, source pairs
	after         []string
	exit          int
}

// textPackage is internal/text declaring the function name, called once, returning value.
func textPackage(name, value string) []string {
	return []string{"internal/text/text.go", "package text\n\nfunc " + name + "() int { return " + value + " }\n\n" +
		"var flags = " + name + "()\n"}
}

// schemaOneReplays are the replay cases: the fixture's rename equal, the same rename with a body change, a fixture
// naming no package of the sides, and an unexport.
var schemaOneReplays = []schemaOneReplay{
	{"rename equal", "go-minimal.json", textPackage("IngestFlags", "1"), textPackage("HasInvisibles", "1"), 0},
	{"rename with a body change", "go-minimal.json", textPackage("IngestFlags", "1"),
		textPackage("HasInvisibles", "2"), 1},
	{"no such package", "swap.json", textPackage("IngestFlags", "1"), textPackage("IngestFlags", "1"), 2},
	{"unexport", "unexport.json",
		[]string{"internal/plan/plan.go", "package plan\n\ntype Anchor int\n\nvar first Anchor\n"},
		[]string{"internal/plan/plan.go", "package plan\n\ntype anchorPoint int\n\nvar first anchorPoint\n"}, 0},
}

// replayedMap loads a valid/ fixture, its packages rebased from github.com/vorsar/cep onto the test module.
func replayedMap(t *testing.T, fixture string) *renameMap {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "renamemap", "valid", fixture))
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadMap(fixture, data)
	if err != nil {
		t.Fatalf("loadMap %s: %v", fixture, err)
	}
	for i := range m.goNames {
		m.goNames[i].pkg = strings.Replace(m.goNames[i].pkg, "github.com/vorsar/cep", modulePath, 1)
	}
	return m
}

// dispatchedOutput is the verdict through compareRevisionSides' branch for a rename-kind map: the kind's dispatch,
// the schema-2 checks and printOutcome.
func dispatchedOutput(t *testing.T, c schemaOneReplay) (int, string) {
	t.Helper()
	m := replayedMap(t, c.fixture)
	if k := m.kind(); k != kindRename {
		t.Fatalf("%s: a schema-1 map is dispatched as %s", c.name, k)
	}
	fset := token.NewFileSet()
	b, a := module(t, fset, c.before...), module(t, fset, c.after...)
	v, _, err := compareRenamedSides(b, a, m, fset)
	if err != nil {
		t.Fatalf("%s: compareRenamedSides: %v", c.name, err)
	}
	o, err := withRenameV2Checks(v, b, a, m, fset)
	if err != nil {
		t.Fatalf("%s: withRenameV2Checks: %v", c.name, err)
	}
	var out bytes.Buffer
	return printOutcome(o, &out), out.String()
}

// v1Output is the verdict of S1.1c-12's path: compareRenamedSides printed by printRenameVerdict.
func v1Output(t *testing.T, c schemaOneReplay) (int, string) {
	t.Helper()
	fset := token.NewFileSet()
	v, _, err := compareRenamedSides(module(t, fset, c.before...), module(t, fset, c.after...),
		replayedMap(t, c.fixture), fset)
	if err != nil {
		t.Fatalf("%s: compareRenamedSides: %v", c.name, err)
	}
	var out bytes.Buffer
	return printRenameVerdict(v, &out), out.String()
}

func TestSchemaOneVerdictsUnchanged(t *testing.T) {
	t.Parallel()
	if len(schemaOneReplays) != schemaOneReplayCases || schemaOneReplayCases < 1 {
		t.Fatalf("%d replay cases, pinned %d (at least 1)", len(schemaOneReplays), schemaOneReplayCases)
	}
	for _, c := range schemaOneReplays {
		code, out := dispatchedOutput(t, c)
		v1Code, v1Out := v1Output(t, c)
		if code != v1Code || out != v1Out || code != c.exit {
			t.Errorf("%s (%s): dispatched exit %d %q; v1 exit %d %q; want both exit %d, line for line equal",
				c.name, c.fixture, code, out, v1Code, v1Out, c.exit)
		}
	}
}
