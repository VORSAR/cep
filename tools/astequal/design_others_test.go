package main

import "testing"

// loadedMap loads the map's JSON.
func loadedMap(t *testing.T, text string) *renameMap {
	t.Helper()
	m, err := loadMap("design.json", []byte(text))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	return m
}

func TestRenamedFlaggedUnexportEqual(t *testing.T) {
	t.Parallel()
	sources := []string{"p/a.go", "package p\n\nvar Anchor = 1\n\nfunc F() int { return Anchor }\n",
		"p/a_test.go", "package p\n\nvar _ = Anchor\n"}
	m := loadedMap(t, `{"schema": 1, "commit": "refactor: rename", "go": [{"pkg": "example.com/m/p", "object": "Anchor", `+
		`"to": "anchor", "unexport": true}]}`)
	wantCompareAndScanEqual(t, m, sources, respelled(sources, "Anchor", "anchor"))
}

// startNet is the net G5-43 as the fixture spells it: its replace spells start twice, the source's call and a
// string that is not the object.
func startNet(find, replace, reanchored string) string {
	return netsText(drainRetired, drainNet(map[string]string{"id": "G5-43", "file": "p/p.go", "find": find,
		"replace": replace, "pkg": "p", "test": "TestN", "guards": "N", "reanchored": reanchored}))
}

// startSide is p.start's package, named as given, with gate/nets.json.
func startSide(name, nets string) []string {
	return []string{"p/p.go", "package p\n\nfunc " + name + "() int { return 1 }\n\nvar N = " + name + "()\n", netsFile, nets}
}

// startMap renames p.start to begin: the edits take the net's calls, the kept entry the replace's string.
func startMap(t *testing.T) *renameMap {
	t.Helper()
	const edit = `{"file": "gate/nets.json", "net": "G5-43", "field": `
	return loadedMap(t, renameMapJSON("p", "start", "begin",
		`"edits": [`+edit+`"find", "from": "start", "to": "begin"}, `+
			edit+`"replace", "from": "N = start", "to": "N = begin"}]`,
		`"kept": [`+edit+`"replace", "index": 1, "context": "len(\"start\")"}]`))
}

func TestRenamedNetKeptAndEditsOnOneValueEqual(t *testing.T) {
	t.Parallel()
	before := startSide("start", startNet("var N = start()\n", "var N = start() + len(\"start\")\n", ""))
	after := startSide("begin", startNet("var N = begin()\n", "var N = begin() + len(\"start\")\n", "true"))
	wantCompareAndScanEqual(t, startMap(t), before, after)
}

func TestRenamedNetKeptIndexChangedUnequal(t *testing.T) {
	t.Parallel()
	before := startSide("start", startNet("var N = start()\n", "var N = start() + len(\"start\")\n", ""))
	after := startSide("begin", startNet("var N = begin()\n", "var N = begin() + len(\"begin\")\n", "true"))
	wantMapVerdict(t, startMap(t), before, after, 1, `net G5-43: replace: "var N = start() + len(\"start\")\n" → `+
		`"var N = begin() + len(\"begin\")\n", want "var N = begin() + len(\"start\")\n"`)
}
