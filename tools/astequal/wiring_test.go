package main

import (
	"go/token"
	"maps"
	"slices"
	"testing"
)

// packageMoveWorld is a map moving the package io to cepio, run through scanAfterSide: the before side's files (path,
// source pairs), the after side's changed files, and the map's members besides schema, commit and packages.
type packageMoveWorld struct {
	before  []string
	changed map[string]string
	members string
}

// movedPackage loads the world's map and type-checks its before side.
func (w packageMoveWorld) movedPackage(t *testing.T) (*typeCheckedSide, side, *renameMap, []target) {
	t.Helper()
	fset := token.NewFileSet()
	s := module(t, fset, w.before...)
	bc, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	m, err := loadMap("move.json", []byte(`{"schema": 1, "commit": "refactor: move", `+
		`"packages": [{"from": "io", "to": "cepio"}]`+w.members+`}`))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	targets, resolveRefused := bc.resolveTargets(m)
	if len(resolveRefused) > 0 {
		t.Fatalf("resolve: %q", resolveRefused)
	}
	return bc, s, m, targets
}

// expectPackageMove compares scanAfterSide's refused lines with the hand-written want.
func expectPackageMove(t *testing.T, w packageMoveWorld, want ...string) {
	t.Helper()
	bc, before, m, targets := w.movedPackage(t)
	after := before
	after.files = maps.Clone(before.files)
	for name, body := range w.changed {
		after.files[name] = []byte(body)
	}
	if got := scanAfterSide(bc, before, after, m, targets).refused; !slices.Equal(got, want) {
		t.Errorf("scanAfterSide refused: got %q, want %q", got, want)
	}
}

const (
	// layerRules names the directory io by its bare spelling on line 3.
	layerRules      = "tools/layers/main.go"
	layerRulesBody  = "package main\n\nvar top = \"io\"\n"
	layerRulesMoved = "package main\n\nvar top = \"cepio\"\n"
	scanLayerRules  = `, "scan": ["` + layerRules + `"]`
	// layerLiteral edits the bare spelling.
	layerLiteral = `, "literals": [{"file": "` + layerRules + `", "line": 3, "from": "\"io\"", "to": "\"cepio\""}]`
	bareLeftover = `leftover ` + layerRules + `:3: "io" (string)`
)

func TestPackageMoveBareLiteralInScanListEqual(t *testing.T) {
	t.Parallel()
	expectPackageMove(t, packageMoveWorld{before: []string{layerRules, layerRulesBody},
		changed: map[string]string{layerRules: layerRulesMoved}, members: layerLiteral + scanLayerRules})
}

func TestPackageMoveBareLiteralOutsideScanListRefused(t *testing.T) {
	t.Parallel()
	expectPackageMove(t, packageMoveWorld{before: []string{layerRules, layerRulesBody},
		changed: map[string]string{layerRules: layerRulesMoved}, members: layerLiteral},
		`literals[0]: `+layerRules+`:3: "io" → "cepio" is outside the leftover scan of the packages move io → cepio `+
			`(not inside an old path form that the edit turns into the move's new form)`)
}

func TestPackageMoveBareEditInScanListEqual(t *testing.T) {
	t.Parallel()
	const law = "{\n  \"layers\": [\"io\"]\n}\n"
	expectPackageMove(t, packageMoveWorld{before: []string{importRules, law},
		changed: map[string]string{importRules: "{\n  \"layers\": [\"cepio\"]\n}\n"},
		members: `, "edits": [{"file": "` + importRules + `", "pointer": "/layers/0", "from": "io", "to": "cepio"}], ` +
			`"scan": ["` + importRules + `"]`})
}

func TestPackageMoveBareStringLeftInScanListRefused(t *testing.T) {
	t.Parallel()
	w := packageMoveWorld{before: []string{layerRules, layerRulesBody}, members: scanLayerRules}
	expectPackageMove(t, w, bareLeftover)
	w.members += `, "kept": [{"file": "` + layerRules + `", "line": 3, "index": 0, "text": "\"io\""}]`
	expectPackageMove(t, w)
}

// TestPackageMoveBareNeedleSearchesStringsOnly holds io as an import path, in a comment and as a qualifier of a
// scan-listed Go file beside the one string that is a leftover; a Python file's string is one, its comment and its
// code are not.
func TestPackageMoveBareNeedleSearchesStringsOnly(t *testing.T) {
	t.Parallel()
	const gate = "gate/layers.py"
	expectPackageMove(t, packageMoveWorld{
		before: []string{
			layerRules, "package main\n\nimport \"io\"\n\n// the io layer\nvar _ io.Reader\n\nvar top = \"io\"\n",
			gate, "# the io layer\nTOP = \"io\"\nSEP = io.sep\n",
		},
		members: `, "scan": ["` + layerRules + `", "` + gate + `"]`,
	}, `leftover `+gate+`:2: "io" (string)`, `leftover `+layerRules+`:8: "io" (string)`)
}

// TestPackageMoveBareNeedleOnlyInScanList holds the bare spelling in p/p.go, in the fixed set of the renamed p.table
// but not in the map's scan list: only the scan-listed file's is a leftover.
func TestPackageMoveBareNeedleOnlyInScanList(t *testing.T) {
	t.Parallel()
	const wire = "\nconst wire = \"io\"\n"
	expectPackageMove(t, packageMoveWorld{
		before:  []string{"p/p.go", tableDecl + wire, "q/q.go", otherTable, layerRules, layerRulesBody},
		changed: map[string]string{"p/p.go": "package p\n\nfunc isComposite() int { return 1 }\n" + wire},
		members: `, "go": [{"pkg": "example.com/m/p", "object": "table", "to": "isComposite"}]` + scanLayerRules,
	}, bareLeftover)
}

func TestScanFixedSetHoldsScanListWithoutGoTarget(t *testing.T) {
	t.Parallel()
	w := packageMoveWorld{before: []string{layerRules, layerRulesBody}, members: scanLayerRules}
	bc, before, m, targets := w.movedPackage(t)
	if got := scanFixedSet(bc, before, m, targets); !maps.Equal(got, map[string]bool{layerRules: true}) {
		t.Errorf("scanFixedSet: got %v, want only %s", got, layerRules)
	}
}
