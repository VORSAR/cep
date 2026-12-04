package main

import (
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"
)

// leftoverWorld is one rename for the leftover scan: the before side's Go files (path, source pairs, type-checked)
// and other files, the after side's changed files (every other file unchanged), the map's JSON and the fixed set.
type leftoverWorld struct {
	goBefore    []string
	otherBefore map[string]string
	changed     map[string]string
	mapJSON     string
	fixedSet    []string
}

// scan type-checks the before side, resolves the map, builds the needles and scans the after side: the needle
// report, the refused lines and the checked lines.
func (w leftoverWorld) scan(t *testing.T) (report, refused, checked []string) {
	t.Helper()
	fset := token.NewFileSet()
	s := module(t, fset, w.goBefore...)
	bc, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	m, err := loadMap("leftover.json", []byte(w.mapJSON))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	targets, resolveRefused := bc.resolveTargets(m)
	if len(resolveRefused) > 0 {
		t.Fatalf("resolve: %q", resolveRefused)
	}
	for name, body := range w.otherBefore {
		s.files[name] = []byte(body)
	}
	before := s.files
	after := maps.Clone(before)
	for name, body := range w.changed {
		after[name] = []byte(body)
	}
	fixed := map[string]bool{}
	for _, p := range w.fixedSet {
		fixed[p] = true
	}
	needles, report := leftoverNeedles(bc, s, m, targets, nil)
	refused, checked = scanLeftovers(before, after, fixed, needles, m)
	return report, refused, checked
}

// expectScan runs the world and compares each list with its hand-written want.
func expectScan(t *testing.T, w leftoverWorld, wantReport, wantRefused, wantChecked []string) {
	t.Helper()
	report, refused, checked := w.scan(t)
	for _, c := range []struct {
		what      string
		got, want []string
	}{{"report", report, wantReport}, {"refused", refused, wantRefused}, {"checked", checked, wantChecked}} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: got %q, want %q", c.what, c.got, c.want)
		}
	}
}

// renameMapJSON is a map renaming one Go object, with extra top-level members (`"kept": […]`) appended.
func renameMapJSON(pkg, object, to string, extra ...string) string {
	members := append([]string{`"schema": 1`, `"commit": "refactor: rename"`,
		`"go": [{"pkg": "example.com/m/` + pkg + `", "object": "` + object + `", "to": "` + to + `"}]`}, extra...)
	return "{" + strings.Join(members, ", ") + "}"
}

// pendingWorld renames p.Pending to Waiting; q declares another Pending, so the spelling is scoped.
func pendingWorld(pBefore, pAfter string) leftoverWorld {
	return leftoverWorld{
		goBefore: []string{"p/p.go", pBefore, "q/q.go", "package q\n\nvar Pending = 2\n"},
		changed:  map[string]string{"p/p.go": pAfter},
		mapJSON:  renameMapJSON("p", "Pending", "Waiting"),
		fixedSet: []string{"p/p.go"},
	}
}

const scopedPending = "scoped: Pending (1 other declarations)"

func TestRenamedLeftInDriverStringRefused(t *testing.T) {
	t.Parallel()
	const driver = "gate/proofs/drivers/test_p.py"
	w := pendingWorld("package p\n\nfunc Pending() int { return 1 }\n", "package p\n\nfunc Waiting() int { return 1 }\n")
	w.otherBefore = map[string]string{driver: "import unittest\n\nPLANT = \"return Pending()\"\n"}
	w.fixedSet = append(w.fixedSet, driver)
	expectScan(t, w, []string{scopedPending},
		[]string{`leftover gate/proofs/drivers/test_p.py:3: "Pending" (string)`}, nil)
	w.changed[driver] = "import unittest\n\nPLANT = \"return Waiting()\"\n"
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

func TestRenamedLeftInDiffStringRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc Pending() int { return 1 }\n\nconst label = \"Pending\"\n"
	w := pendingWorld(before, "package p\n\nfunc Waiting() int { return 1 }\n\nconst label = \"Pending\"\n")
	expectScan(t, w, []string{scopedPending}, []string{`leftover p/p.go:5: "Pending" (string)`}, nil)
	w = pendingWorld(before, "package p\n\nfunc Waiting() int { return 1 }\n\nconst label = \"Waiting\"\n")
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

func TestRenamedLeftInCheckedFileEqual(t *testing.T) {
	t.Parallel()
	const record = "docs/sprints/old.md"
	w := pendingWorld("package p\n\nfunc Pending() int { return 1 }\n", "package p\n\nfunc Waiting() int { return 1 }\n")
	w.otherBefore = map[string]string{record: "# Record\n\nRenamed p.Pending.\n"}
	w.mapJSON = renameMapJSON("p", "Pending", "Waiting", `"checked": ["`+record+`"]`)
	expectScan(t, w, []string{scopedPending}, nil, []string{"checked docs/sprints/old.md:3: p.Pending"})
	w.mapJSON = renameMapJSON("p", "Pending", "Waiting")
	expectScan(t, w, []string{scopedPending}, []string{`leftover docs/sprints/old.md:3: "p.Pending" (qualified)`}, nil)
}

func TestRenamedDistinctiveLeftInDocRefused(t *testing.T) {
	t.Parallel()
	const guide = "docs/guide.md"
	w := leftoverWorld{
		goBefore: []string{
			"p/p.go", "package p\n\nfunc defaultFactory() int { return 1 }\n\nvar Made = defaultFactory()\n",
		},
		otherBefore: map[string]string{guide: "# Guide\n\nThe engine calls defaultFactory once.\n"},
		changed: map[string]string{
			"p/p.go": "package p\n\nfunc newFactory() int { return 1 }\n\nvar Made = newFactory()\n",
		},
		mapJSON: renameMapJSON("p", "defaultFactory", "newFactory"),
	}
	expectScan(t, w, []string{"distinctive: defaultFactory"},
		[]string{`leftover docs/guide.md:3: "defaultFactory" (distinctive)`}, nil)
	w.changed[guide] = "# Guide\n\nThe engine calls newFactory once.\n"
	expectScan(t, w, []string{"distinctive: defaultFactory"}, nil, nil)
}

func TestRenamedCommonNameLeftOutsideReachEqual(t *testing.T) {
	t.Parallel()
	w := leftoverWorld{
		goBefore: []string{
			"p/p.go", "package p\n\ntype T struct{ name string }\n\nfunc (t T) Label() string { return t.name }\n",
			"q/q.go", "package q\n\nfunc Greet(name string) string { return \"name: \" + name }\n",
		},
		changed: map[string]string{
			"p/p.go": "package p\n\ntype T struct{ label string }\n\nfunc (t T) Label() string { return t.label }\n",
		},
		mapJSON:  renameMapJSON("p", "T.name", "label"),
		fixedSet: []string{"p/p.go"},
	}
	expectScan(t, w, []string{"scoped: name (1 other declarations)"}, nil, nil)
	w.fixedSet = append(w.fixedSet, "q/q.go") // the same string inside the reach is a hit
	expectScan(t, w, []string{"scoped: name (1 other declarations)"}, []string{`leftover q/q.go:3: "name" (string)`}, nil)
}

func TestRenamedReceiverFormInUnscopedDriverRefused(t *testing.T) {
	t.Parallel()
	const driver = "gate/proofs/drivers/test_api_planted.py"
	w := leftoverWorld{
		goBefore: []string{
			"p/p.go", "package p\n\ntype AppHandle struct{}\n\nfunc (a *AppHandle) Start() int { return 1 }\n",
			"q/q.go", "package q\n\nfunc Start() {}\n",
		},
		otherBefore: map[string]string{driver: "PLANT = \"func (a *AppHandle) Start() int {\"\n"},
		changed: map[string]string{
			"p/p.go": "package p\n\ntype AppHandle struct{}\n\nfunc (a *AppHandle) Run() int { return 1 }\n",
		},
		mapJSON: renameMapJSON("p", "AppHandle.Start", "Run"),
	}
	const scoped = "scoped: Start (1 other declarations)"
	expectScan(t, w, []string{scoped},
		[]string{`leftover gate/proofs/drivers/test_api_planted.py:1: "*AppHandle) Start(" (qualified)`}, nil)
	w.changed[driver] = "PLANT = \"func (a *AppHandle) Run() int {\"\n"
	expectScan(t, w, []string{scoped}, nil, nil)
}

func TestRenamedCommentSpellingIgnoredEqual(t *testing.T) {
	t.Parallel()
	// a Go comment is searched by no needle (the reviewers read comments), the qualified and the distinctive spelling
	// included; a '#' comment of other text is searched by those two (TestRenamedQualifiedInYamlCommentRefused)
	w := leftoverWorld{
		goBefore: []string{"p/p.go", "package p\n\nfunc Pending() int { return 1 }\n"},
		changed: map[string]string{
			"p/p.go": "package p\n\n// Waiting was p.Pending; \"Pending\" in a comment.\nfunc Waiting() int { return 1 }\n",
		},
		mapJSON:  renameMapJSON("p", "Pending", "Waiting"),
		fixedSet: []string{"p/p.go"},
	}
	expectScan(t, w, []string{"distinctive: Pending"}, nil, nil)
}

func TestRenamedQualifiedInYamlCommentRefused(t *testing.T) {
	t.Parallel()
	const workflow = ".github/workflows/x.yml"
	w := pendingWorld("package p\n\nfunc Pending() int { return 1 }\n", "package p\n\nfunc Waiting() int { return 1 }\n")
	w.otherBefore = map[string]string{workflow: "jobs:\n  bench:\n    # runs p.Pending first\n    runs-on: x\n"}
	expectScan(t, w, []string{scopedPending}, []string{`leftover .github/workflows/x.yml:3: "p.Pending" (qualified)`}, nil)
	w.changed[workflow] = "jobs:\n  bench:\n    # runs p.Waiting first\n    runs-on: x\n"
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

func TestRenamedBareInYamlCommentEqual(t *testing.T) {
	t.Parallel()
	const workflow = ".github/workflows/x.yml"
	w := pendingWorld("package p\n\nfunc Pending() int { return 1 }\n", "package p\n\nfunc Waiting() int { return 1 }\n")
	w.otherBefore = map[string]string{workflow: "jobs:\n  bench:\n    # Pending runs first\n    runs-on: x\n"}
	w.fixedSet = append(w.fixedSet, workflow)
	expectScan(t, w, []string{scopedPending}, nil, nil)
	// the witness that the file is in the fixed set and scanned: the same spelling in the line's code is a hit
	w.changed[workflow] = "jobs:\n  bench:\n    name: Pending  # Pending runs first\n    runs-on: x\n"
	expectScan(t, w, []string{scopedPending}, []string{`leftover .github/workflows/x.yml:3: "Pending" (string)`}, nil)
}

func TestRenamedDistinctiveInShellCommentRefused(t *testing.T) {
	t.Parallel()
	const script = "scripts/x.sh"
	w := leftoverWorld{
		goBefore: []string{
			"p/p.go", "package p\n\nfunc defaultFactory() int { return 1 }\n\nvar Made = defaultFactory()\n",
		},
		otherBefore: map[string]string{script: "#!/bin/sh\n# builds through defaultFactory\nexit 0\n"},
		changed: map[string]string{
			"p/p.go": "package p\n\nfunc newFactory() int { return 1 }\n\nvar Made = newFactory()\n",
		},
		mapJSON: renameMapJSON("p", "defaultFactory", "newFactory"),
	}
	expectScan(t, w, []string{"distinctive: defaultFactory"},
		[]string{`leftover scripts/x.sh:2: "defaultFactory" (distinctive)`}, nil)
	w.changed[script] = "#!/bin/sh\n# builds through newFactory\nexit 0\n"
	expectScan(t, w, []string{"distinctive: defaultFactory"}, nil, nil)
}

// keptWorld renames p.Pending to Waiting, the after side keeping the string the kept entries name.
func keptWorld(pBefore, pAfter string, kept ...string) leftoverWorld {
	w := pendingWorld(pBefore, pAfter)
	w.mapJSON = renameMapJSON("p", "Pending", "Waiting", `"kept": [`+strings.Join(kept, ", ")+`]`)
	return w
}

func TestRenamedKeptStringEqual(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc Pending() int { return 1 }\n\nconst wire = \"Pending\"\n"
	kept := `{"file": "p/p.go", "line": 5, "index": 0, "text": "\"Pending\""}`
	w := keptWorld(before, "package p\n\nfunc Waiting() int { return 1 }\n\nconst wire = \"Pending\"\n", kept)
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

func TestRenamedKeptStringChangedRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc Pending() int { return 1 }\n\nconst wire = \"Pending\"\n"
	kept := `{"file": "p/p.go", "line": 5, "index": 0, "text": "\"Pending\""}`
	w := keptWorld(before, "package p\n\nfunc Waiting() int { return 1 }\n\nconst wire = \"Pending now\"\n", kept)
	expectScan(t, w, []string{scopedPending}, []string{`leftover p/p.go:5: "Pending" (string)`,
		"kept[0]: matches no occurrence of an old spelling at p/p.go:5"}, nil)
}

func TestRenamedKeptIdenticalTokensWrongIndexRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc Pending() int { return 1 }\n\nvar pair = [2]string{\"Pending\", \"Pending\"}\n"
	const after = "package p\n\nfunc Waiting() int { return 1 }\n\nvar pair = [2]string{\"Waiting\", \"Pending\"}\n"
	w := keptWorld(before, after, `{"file": "p/p.go", "line": 5, "index": 0, "text": "\"Pending\""}`)
	expectScan(t, w, []string{scopedPending}, []string{`leftover p/p.go:5: "Pending" (string)`,
		"kept[0]: matches no occurrence of an old spelling at p/p.go:5"}, nil)
	w = keptWorld(before, after, `{"file": "p/p.go", "line": 5, "index": 1, "text": "\"Pending\""}`)
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

func TestRenamedKeptBeforeLineAfterRewrapEqual(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc Pending(a, b int) int { return a + b }\n\nconst wire = \"Pending\"\n"
	const after = "package p\n\nfunc Waiting(\n\ta, b int) int { return a + b }\n\nconst wire = \"Pending\"\n"
	w := keptWorld(before, after, `{"file": "p/p.go", "line": 5, "index": 0, "text": "\"Pending\""}`)
	expectScan(t, w, []string{scopedPending}, nil, nil)
	w = keptWorld(before, after, `{"file": "p/p.go", "line": 6, "index": 0, "text": "\"Pending\""}`) // the after line
	expectScan(t, w, []string{scopedPending}, []string{`leftover p/p.go:6: "Pending" (string)`,
		"kept[0]: matches no occurrence of an old spelling at p/p.go:6"}, nil)
}

// netsWorld renames p.start to begin (q declares another start); the net G5-43-x plants into p.
func netsWorld(findAfter string, kept ...string) leftoverWorld {
	nets := func(find, replace string) string {
		return "{\n  \"schema\": 1,\n  \"nets\": [\n    {\n      \"id\": \"G5-43-x\",\n      \"find\": \"" + find +
			"\",\n      \"replace\": \"" + replace + "\"\n    }\n  ],\n  \"retired\": []\n}\n"
	}
	return leftoverWorld{
		goBefore: []string{
			"p/p.go", "package p\n\nfunc start() int { return 1 }\n\nvar N = start()\n",
			"q/q.go", "package q\n\nfunc start() {}\n",
		},
		otherBefore: map[string]string{netsFile: nets("start(); start()", "start(); stop()")},
		changed: map[string]string{
			"p/p.go": "package p\n\nfunc begin() int { return 1 }\n\nvar N = begin()\n",
			netsFile: nets(findAfter, "begin(); stop()"),
		},
		mapJSON:  renameMapJSON("p", "start", "begin", `"kept": [`+strings.Join(kept, ", ")+`]`),
		fixedSet: []string{"p/p.go", netsFile + "#G5-43-x"},
	}
}

func TestRenamedNetKeptByIndexEqual(t *testing.T) {
	t.Parallel()
	kept := `{"file": "gate/nets.json", "net": "G5-43-x", "field": "find", "index": 1, "context": "; start()"}`
	expectScan(t, netsWorld("begin(); start()", kept), []string{"scoped: start (1 other declarations)"}, nil, nil)
}

func TestRenamedNetOccurrenceNeitherEditedNorKeptRefused(t *testing.T) {
	t.Parallel()
	expectScan(t, netsWorld("begin(); start()"), []string{"scoped: start (1 other declarations)"},
		[]string{`leftover gate/nets.json:6: "start" (string)`}, nil)
	kept := `{"file": "gate/nets.json", "net": "G5-43-x", "field": "find", "index": 0, "context": "start(); "}`
	expectScan(t, netsWorld("begin(); start()", kept), []string{"scoped: start (1 other declarations)"},
		[]string{`leftover gate/nets.json:6: "start" (string)`, "kept[0]: matches no occurrence in net G5-43-x find"},
		nil)
}

func TestRenamedStutterModuleNameKeptEqual(t *testing.T) {
	t.Parallel()
	const importer = "package x\n\nimport \"example.com/m/anchors\"\n\nvar _ = anchors.Total\n"
	w := leftoverWorld{
		goBefore: []string{
			"anchors/anchors.go", "package anchors\n\nfunc anchors() int { return 1 }\n\nvar Total = anchors()\n",
			"cmd/x/x.go", importer,
		},
		changed: map[string]string{
			"anchors/anchors.go": "package anchors\n\nfunc check() int { return 1 }\n\nvar Total = check()\n",
		},
		mapJSON:  renameMapJSON("anchors", "anchors", "check"),
		fixedSet: []string{"anchors/anchors.go", "cmd/x/x.go"},
	}
	// the package clause of anchors and the import in cmd/x share the spelling
	const scoped = "scoped: anchors (2 other declarations)"
	expectScan(t, w, []string{scoped}, nil, nil)
	w.changed["cmd/x/x.go"] = importer + "\nconst plant = \"anchors.anchors()\"\n"
	expectScan(t, w, []string{scoped}, []string{`leftover cmd/x/x.go:7: "anchors.anchors" (qualified)`}, nil)
}

func TestRenamedKeptMatchingNoOccurrenceRefused(t *testing.T) {
	t.Parallel()
	const before = "package p\n\nfunc Pending() int { return 1 }\n\nconst wire = \"Pending\"\n\nconst other = \"other\"\n"
	const after = "package p\n\nfunc Waiting() int { return 1 }\n\nconst wire = \"Pending\"\n\nconst other = \"other\"\n"
	w := keptWorld(before, after, `{"file": "p/p.go", "line": 7, "index": 0, "text": "\"other\""}`)
	expectScan(t, w, []string{scopedPending}, []string{`leftover p/p.go:5: "Pending" (string)`,
		"kept[0]: matches no occurrence of an old spelling at p/p.go:7"}, nil)
	w = keptWorld(before, after, `{"file": "p/p.go", "line": 5, "index": 0, "text": "\"Pending\""}`)
	expectScan(t, w, []string{scopedPending}, nil, nil)
	const scoped = "scoped: start (1 other declarations)"
	stale := `{"file": "gate/nets.json", "net": "G5-43-x", "field": "replace", "index": 1, "context": "x"}`
	expectScan(t, netsWorld("begin(); start()", stale), []string{scoped},
		[]string{`leftover gate/nets.json:6: "start" (string)`, "kept[0]: matches no occurrence in net G5-43-x replace"},
		nil)
	live := `{"file": "gate/nets.json", "net": "G5-43-x", "field": "find", "index": 1, "context": "; start()"}`
	expectScan(t, netsWorld("begin(); start()", live), []string{scoped}, nil, nil)
}
