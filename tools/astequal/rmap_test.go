package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fixtureDir holds the shared rename-map fixtures that both loaders, this Go one and the Python proof's, test
// against.
var fixtureDir = filepath.Join("testdata", "renamemap")

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func globFixtures(t *testing.T, kind string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(fixtureDir, kind, "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no %s fixtures: %v", kind, err)
	}
	return paths
}

// goFullWant is valid/go-full.json, a map holding every field but py, written out by hand.
func goFullWant() *renameMap {
	cep := "github.com/vorsar/cep"
	return &renameMap{
		schema: 1,
		commit: "refactor: the production names",
		goNames: []goRename{
			{pkg: cep + "/internal/text", object: "IngestFlags", path: objectPath{scope: []string{"IngestFlags"}},
				to: "HasInvisibles"},
			{pkg: cep, object: "row.what", path: objectPath{scope: []string{"row", "what"}}, to: "ownerLabel"},
			{pkg: cep, object: "row.put#what",
				path: objectPath{scope: []string{"row", "put"}, hasLocal: true, local: "what", member: []string{}},
				to:   "setter"},
			{pkg: cep + "/internal/runtime", object: "drain#n@2",
				path: objectPath{scope: []string{"drain"}, hasLocal: true, local: "n", ordinal: 2, ordinalText: "2",
					member: []string{}},
				to: "fired"},
			{pkg: cep + "/internal/plan", object: "Anchor", path: objectPath{scope: []string{"Anchor"}},
				to: "anchorPoint", unexport: true},
		},
		files:    []pathMove{{from: "internal/runtime/pulse.go", to: "internal/runtime/beat.go"}},
		packages: []pathMove{{from: "io", to: "cepio"}},
		literals: []literalEdit{{file: "internal/parser/parseerror.go", line: 196, from: `"PosElem"`,
			to: `"PositiveElem"`}},
		edits: []lawEdit{
			{file: "gate/nets.json", net: "<net id>", field: "find", hasNet: true, hasField: true,
				from: "w.what", to: "w.ownerLabel"},
			{file: "gate/nets.json", net: "<net id>", field: "guards", hasNet: true, hasField: true,
				from: "row.what", to: "row.ownerLabel"},
		},
		kept: []keptString{
			{file: "gate/runner/law.py", line: 722, index: 1, text: `"id"`},
			{file: "gate/nets.json", net: "<id>", field: "replace", index: 0,
				context: "\u2026start = time.monotonic()\u2026"},
		},
		scan: []string{"gate/proofs/drivers/test_api_planted.py"},
		text: []textFile{{file: "internal/parser/testdata/golden/x.golden", test: "TestGolden", flag: "-update",
			why: "error text names the type"}},
		checked: []string{"docs/sprints/s1-1c-7-record.md"},
	}
}

func TestRenameMapValidFixturesLoad(t *testing.T) {
	t.Parallel()
	loaded := map[string]*renameMap{}
	for _, path := range globFixtures(t, "valid") {
		m, err := loadMap(path, readFixture(t, path))
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		loaded[filepath.Base(path)] = m
	}
	if got, want := loaded["go-full.json"], goFullWant(); !reflect.DeepEqual(got, want) {
		t.Errorf("go-full.json:\n got %+v\nwant %+v", got, want)
	}
	ordinal := &renameMap{
		schema: 1,
		commit: "refactor(text): IngestFlags -> HasInvisibles",
		goNames: []goRename{{pkg: "github.com/vorsar/cep/internal/runtime", object: "F#x@2",
			path: objectPath{scope: []string{"F"}, hasLocal: true, local: "x", ordinal: 2, ordinalText: "2",
				member: []string{}},
			to: "y"}},
	}
	if got := loaded["local-ordinal.json"]; !reflect.DeepEqual(got, ordinal) {
		t.Errorf("local-ordinal.json:\n got %+v\nwant %+v", got, ordinal)
	}
	member := objectPath{scope: []string{"encode"}, hasLocal: true, local: "field", member: []string{"name"}}
	if m := loaded["local-type-member.json"]; m == nil || !reflect.DeepEqual(m.goNames[0].path, member) {
		t.Errorf("local-type-member.json: got %+v, want the path %+v", m, member)
	}
}

// invalidWant reads invalid.txt: one line per invalid fixture, <file name><TAB><message>.
func invalidWant(t *testing.T) map[string]string {
	t.Helper()
	want := map[string]string{}
	for line := range strings.Lines(string(readFixture(t, filepath.Join(fixtureDir, "invalid.txt")))) {
		name, msg, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok || msg == "" {
			t.Fatalf("invalid.txt: %q is not <file name><TAB><message>", line)
		}
		if _, dup := want[name]; dup {
			t.Fatalf("invalid.txt: %s listed twice", name)
		}
		want[name] = msg
	}
	return want
}

func TestRenameMapInvalidFixturesRefused(t *testing.T) {
	t.Parallel()
	want := invalidWant(t)
	seen := map[string]bool{}
	for _, path := range globFixtures(t, "invalid") {
		name := filepath.Base(path)
		msg, ok := want[name]
		if !ok {
			t.Errorf("%s: no line in invalid.txt", name)
			continue
		}
		seen[name] = true
		_, err := loadMap(path, readFixture(t, path))
		if err == nil {
			t.Errorf("%s: loaded; want %q", name, msg)
			continue
		}
		full := "map " + path + ": " + msg
		// not-json.json's message carries the decoder's text; only its prefix is shared by both loaders.
		if got := err.Error(); got != full && (name != "not-json.json" || !strings.HasPrefix(got, full)) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, full)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if !seen[name] {
			t.Errorf("invalid.txt: %s names no fixture", name)
		}
	}
}

// mapNamePattern is a rename map's file name: TG, TP, L1 to L6 or X, a dash, a decimal from 1 without leading
// zeros, then .json.
var mapNamePattern = regexp.MustCompile(`^(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json$`)

// mapDirProblems loads every *.json in dir as a rename map and names each one that is misnamed or refused; a
// missing directory holds no maps.
func mapDirProblems(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if !mapNamePattern.MatchString(e.Name()) {
			problems = append(problems, e.Name()+": not <lane>-<n>.json")
		}
		path := filepath.Join(dir, e.Name())
		if _, err := loadMap(path, readFixture(t, path)); err != nil {
			problems = append(problems, err.Error())
		}
	}
	return problems
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test's directory")
		}
		dir = parent
	}
}

func TestRenameMapCommittedMapsLoad(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot(t), "docs", "sprints", "s1-1c-12-renames")
	if problems := mapDirProblems(t, dir); len(problems) > 0 {
		t.Errorf("committed rename maps:\n%s", strings.Join(problems, "\n"))
	}
	t.Run("misnamed and refused maps fail", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		good := readFixture(t, filepath.Join(fixtureDir, "valid", "go-minimal.json"))
		files := map[string]string{"TG-01.json": string(good), "X-1.json": string(good), "L1-2.json": "[]\n"}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		want := []string{
			"map " + filepath.Join(dir, "L1-2.json") + ": the top level is not an object",
			"TG-01.json: not <lane>-<n>.json",
		}
		if got := mapDirProblems(t, dir); !slices.Equal(got, want) {
			t.Errorf("got %q\nwant %q", got, want)
		}
	})
}
