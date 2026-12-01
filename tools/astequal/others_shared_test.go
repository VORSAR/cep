package main

import (
	"encoding/json/v2"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sharedOthersRoot is the shared other-file fixture set (design note §3.8), a slash path from the
// repository root; the Python proof reads the same cases, so one rule has two implementations and
// one fixture set.
const sharedOthersRoot = "gate/bench/tests/testdata/renamecheck/others"

// sharedOthersCase is one cases.json entry: the case directory, the rule (one of sharedRules) that judges
// the file, the file's slash path under the case's before/ and after/, and the expected verdict.
type sharedOthersCase struct {
	Dir   string   `json:"dir"`
	Rule  string   `json:"rule"`
	File  string   `json:"file"`
	Exit  int      `json:"exit"`
	Lines []string `json:"lines"`
}

// sharedOthersManifest is cases.json: the layout prose, the module the path forms anchor on, and
// the cases.
type sharedOthersManifest struct {
	Layout string             `json:"layout"`
	Module string             `json:"module"`
	Cases  []sharedOthersCase `json:"cases"`
}

// sharedOthersDir is the fixture set's directory as the package's tests see it.
func sharedOthersDir() string {
	return filepath.Join("..", "..", filepath.FromSlash(sharedOthersRoot))
}

// readSharedOthersManifest decodes cases.json, refusing an unknown key so a misspelt field cannot
// read as an empty expectation, and an empty case list so the fixture test cannot pass vacuously.
func readSharedOthersManifest(t *testing.T) sharedOthersManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(sharedOthersDir(), "cases.json"))
	if err != nil {
		t.Fatalf("read %s/cases.json: %v", sharedOthersRoot, err)
	}
	var manifest sharedOthersManifest
	if err := json.Unmarshal(data, &manifest, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("decode %s/cases.json: %v", sharedOthersRoot, err)
	}
	if len(manifest.Cases) == 0 {
		t.Fatalf("%s/cases.json lists no case", sharedOthersRoot)
	}
	return manifest
}

// pythonFixtureSuffix ends a Python fixture's name on disk: the gate allows only test modules under a tests directory,
// so a case's x.py is stored as x.py.txt.
const pythonFixtureSuffix = ".txt"

// trackedFilesUnder is every file under root as a slash path relative to root: a case's before
// side as the path forms see the tracked tree.
func trackedFilesUnder(t *testing.T, root string) map[string]bool {
	t.Helper()
	tracked := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		tracked[caseFileName(filepath.ToSlash(relative))] = true
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return tracked
}

// caseFileName is the name a fixture stands for: a stored x.py.txt is the case's x.py.
func caseFileName(stored string) string {
	if strings.HasSuffix(stored, ".py"+pythonFixtureSuffix) {
		return strings.TrimSuffix(stored, pythonFixtureSuffix)
	}
	return stored
}

// sharedOthersVerdict is the tool's verdict from a rule's two lists: exit 2 with the refusals when
// any, else exit 1 with the differences when any, else exit 0 with no line.
func sharedOthersVerdict(differ, refused []string) (exit int, lines []string) {
	switch {
	case len(refused) > 0:
		return 2, refused
	case len(differ) > 0:
		return 1, differ
	}
	return 0, []string{}
}

// readCaseFile reads one file of a case, failing the test when it is missing.
func readCaseFile(t *testing.T, elem ...string) []byte {
	t.Helper()
	path := filepath.Join(elem...)
	if strings.HasSuffix(path, ".py") {
		path += pythonFixtureSuffix
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

// readCaseTree is every file under one side of a case (before or after), as slash path → text.
func readCaseTree(t *testing.T, dir, sideName string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for name := range trackedFilesUnder(t, filepath.Join(dir, sideName)) {
		files[name] = readCaseFile(t, dir, sideName, filepath.FromSlash(name))
	}
	return files
}

// sharedRule judges one case's file by one rule of the shared set.
type sharedRule func(t *testing.T, fixture sharedOthersCase, dir, module string, m *renameMap) (exit int, lines []string)

// sharedRules is the shared set's rules by name; a case naming another fails.
func sharedRules() map[string]sharedRule {
	return map[string]sharedRule{"J": judgeSharedRuleJ, "T": judgeSharedRuleT, "N": judgeSharedRuleN,
		"other-files": judgeSharedOtherFiles, "edit-scope": judgeSharedEditScope}
}

func judgeSharedRuleJ(t *testing.T, fixture sharedOthersCase, dir, module string, m *renameMap) (int, []string) {
	t.Helper()
	before, after := readCaseTree(t, dir, "before"), readCaseTree(t, dir, "after")
	anchor := pathFormsAnchor{module: module, trackedBefore: trackedFilesUnder(t, filepath.Join(dir, "before"))}
	return sharedOthersVerdict(compareRuleJ(fixture.File, before[fixture.File], after[fixture.File], m, anchor))
}

func judgeSharedRuleT(t *testing.T, fixture sharedOthersCase, dir, _ string, m *renameMap) (int, []string) {
	t.Helper()
	before, after := readCaseTree(t, dir, "before"), readCaseTree(t, dir, "after")
	return sharedOthersVerdict(compareRuleT(fixture.File, before[fixture.File], after[fixture.File], m))
}

// judgeSharedRuleN is rule N with the case's other files as the nets' sources and the mutants taken as equal (tie 2
// is each language's own compare).
func judgeSharedRuleN(t *testing.T, fixture sharedOthersCase, dir, module string, m *renameMap) (int, []string) {
	t.Helper()
	before, after := readCaseTree(t, dir, "before"), readCaseTree(t, dir, "after")
	sources := netsSources{before: before, after: after, lineMaps: map[string]map[int]int{},
		anchor: pathFormsAnchor{module: module, trackedBefore: trackedFilesUnder(t, filepath.Join(dir, "before"))}}
	return sharedOthersVerdict(compareRuleN(before[fixture.File], after[fixture.File], m, sources, sameMutantsRenamed))
}

// judgeSharedOtherFiles judges every file that differs between the sides; at exit 0 the lines are the files read by
// the reviewers.
func judgeSharedOtherFiles(t *testing.T, _ sharedOthersCase, dir, module string, m *renameMap) (int, []string) {
	t.Helper()
	before := side{files: readCaseTree(t, dir, "before"), tracked: trackedFilesUnder(t, filepath.Join(dir, "before")), module: module}
	after := side{files: readCaseTree(t, dir, "after"), tracked: trackedFilesUnder(t, filepath.Join(dir, "after")), module: module}
	for name, body := range before.files {
		if string(body) != string(after.files[name]) {
			before.changed = append(before.changed, name)
		}
	}
	after.changed = before.changed
	judged := judgeOtherFiles(before, after, m)
	exit, lines := sharedOthersVerdict(judged.differ, judged.refused)
	if exit == 0 {
		lines = append(lines, judged.read...)
	}
	return exit, lines
}

// judgeSharedEditScope is the leftover scan of the after side, with every literals and edits entry held to it.
func judgeSharedEditScope(t *testing.T, _ sharedOthersCase, dir, _ string, m *renameMap) (int, []string) {
	t.Helper()
	fset := token.NewFileSet()
	sideOf := func(name string) side {
		var pairs []string
		for path, body := range readCaseTree(t, dir, name) {
			pairs = append(pairs, path, string(body))
		}
		return module(t, fset, pairs...)
	}
	before, after := sideOf("before"), sideOf("after")
	checked, err := checkSide(before, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	targets, refused := checked.resolveTargets(m)
	if len(refused) > 0 {
		t.Fatalf("resolveTargets: %q", refused)
	}
	return sharedOthersVerdict(nil, scanAfterSide(checked, before, after, m, targets).refused)
}

// TestSharedOthersFixtures runs every shared case through the Go proof's rule and requires the
// case's exit and lines exactly (design note §3.8).
func TestSharedOthersFixtures(t *testing.T) {
	t.Parallel()
	manifest := readSharedOthersManifest(t)
	for _, fixture := range manifest.Cases {
		t.Run(fixture.Dir, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(sharedOthersDir(), filepath.FromSlash(fixture.Dir))
			judge, known := sharedRules()[fixture.Rule]
			if !known {
				t.Fatalf("rule %q is none of the shared rules", fixture.Rule)
			}
			mapName := "map.json"
			if fixture.Rule == "edit-scope" {
				mapName = "map.go.json"
			}
			m, err := loadMap(fixture.Dir, readCaseFile(t, dir, mapName))
			if err != nil {
				t.Fatalf("loadMap: %v", err)
			}
			exit, lines := judge(t, fixture, dir, manifest.Module, m)
			if exit != fixture.Exit || !slices.Equal(lines, fixture.Lines) {
				t.Errorf("%s under rule %s = exit %d %q, want exit %d %q", fixture.File, fixture.Rule, exit, lines, fixture.Exit, fixture.Lines)
			}
		})
	}
}

// TestSharedOthersManifestListsEveryDirectory: every case directory is listed in cases.json, and
// every listed directory is present.
func TestSharedOthersManifestListsEveryDirectory(t *testing.T) {
	t.Parallel()
	manifest := readSharedOthersManifest(t)
	entries, err := os.ReadDir(sharedOthersDir())
	if err != nil {
		t.Fatalf("read %s: %v", sharedOthersRoot, err)
	}
	var present []string
	for _, entry := range entries {
		if entry.IsDir() {
			present = append(present, entry.Name())
		}
	}
	var listed []string
	for _, fixture := range manifest.Cases {
		listed = append(listed, fixture.Dir)
	}
	slices.Sort(listed)
	if !slices.Equal(listed, present) {
		t.Errorf("cases.json lists %q; the case directories are %q", listed, present)
	}
}
