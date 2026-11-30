package main

import (
	"encoding/json/v2"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// sharedOthersRoot is the shared other-file fixture set (design note §3.8), a slash path from the
// repository root; the Python proof reads the same cases, so one rule has two implementations and
// one fixture set.
const sharedOthersRoot = "gate/bench/tests/testdata/renamecheck/others"

// sharedOthersCase is one cases.json entry: the case directory, the rule (J or T) that compares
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
		tracked[filepath.ToSlash(relative)] = true
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return tracked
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
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

// TestSharedOthersFixtures runs every shared case through the Go rule J or rule T and requires the
// case's exit and lines exactly (design note §3.8).
func TestSharedOthersFixtures(t *testing.T) {
	t.Parallel()
	manifest := readSharedOthersManifest(t)
	for _, fixture := range manifest.Cases {
		t.Run(fixture.Dir, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(sharedOthersDir(), filepath.FromSlash(fixture.Dir))
			m, err := loadMap(fixture.Dir, readCaseFile(t, dir, "map.json"))
			if err != nil {
				t.Fatalf("loadMap: %v", err)
			}
			file := filepath.FromSlash(fixture.File)
			before := readCaseFile(t, dir, "before", file)
			after := readCaseFile(t, dir, "after", file)
			var differ, refused []string
			switch fixture.Rule {
			case "J":
				anchor := pathFormsAnchor{module: manifest.Module, trackedBefore: trackedFilesUnder(t, filepath.Join(dir, "before"))}
				differ, refused = compareRuleJ(fixture.File, before, after, m, anchor)
			case "T":
				differ, refused = compareRuleT(fixture.File, before, after, m)
			default:
				t.Fatalf("rule %q is neither J nor T", fixture.Rule)
			}
			exit, lines := sharedOthersVerdict(differ, refused)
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
