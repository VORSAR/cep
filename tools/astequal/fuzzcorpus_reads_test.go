package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// corpusSides are the sides of a commit that moves p's FuzzA with its seed to q, code being a Go file both hold at at.
func corpusSides(at, code string) (before, after side) {
	sideOf := func(dir string) side {
		s := side{module: modulePath, tracked: map[string]bool{}, files: src(dir+"/a_test.go", fuzzTest(dir, "FuzzA"),
			dir+"/testdata/fuzz/FuzzA/s1", badSeed, at, code)}
		for name := range s.files {
			s.tracked[name] = true
		}
		s.changed = slices.DeleteFunc(slices.Sorted(maps.Keys(s.files)), func(name string) bool { return name == at })
		return s
	}
	return sideOf("p"), sideOf("q")
}

// Moving a corpus changes what code that lists its old or its new directory reads.
func TestCodeThatNamesAMovedCorpusRefusesTheMove(t *testing.T) {
	t.Parallel()
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q", decls: []string{"p/p.FuzzA"}}}}
	for _, tc := range []struct {
		name, at, code string
		named          []string // what the code names, as a refusal says it; nil for code that reads another place
	}{
		{"the directory", "p/b_test.go", `var _ = read("testdata/fuzz/FuzzA")`, []string{"testdata/fuzz/FuzzA"}},
		{"a seed", "p/b_test.go", `var _ = read("./testdata/fuzz/FuzzA/s1")`, []string{"./testdata/fuzz/FuzzA/s1"}},
		{"testdata whole", "p/b_test.go", `var _ = read("testdata")`, []string{"testdata"}},
		{"a pattern", "p/b_test.go", `var _ = read("testdata/*/*")`, []string{"testdata/*/*"}},
		{"a joined path", "p/b_test.go", `var _ = filepath.Join("testdata", "fuzz", name)`, []string{"testdata/fuzz"}},
		{"a joined end", "p/b_test.go", `var _ = filepath.Join(dir, "testdata/fuzz", name)`, []string{"testdata/fuzz"}},
		{"a format", "p/b_test.go", `var _ = fmt.Sprintf("%s/testdata/fuzz/%s", a, b)`,
			[]string{"%s/testdata/fuzz/%s"}},
		{"an embedded directory", "p/b.go", "//go:embed all:testdata\nvar _ embed.FS", []string{"testdata"}},
		{"an embedded pattern", "p/b.go", "//go:embed \"*\"\nvar _ embed.FS", []string{"*"}},
		{"another directory's path", "r/r_test.go", `var _ = read("../p/testdata/fuzz")`, []string{"../p/testdata/fuzz"}},
		{"a path from the root", "r/r_test.go", `var _ = filepath.Join(root, "p/testdata/fuzz/FuzzA")`,
			[]string{"p/testdata/fuzz/FuzzA"}},
		{"the new place", "q/b_test.go", `var _ = read("testdata/fuzz")`, []string{"testdata/fuzz"}},
		{"another testdata directory", "p/b_test.go", `var _ = filepath.Join("testdata", "golden", name)`, nil},
		{"a pattern of files", "p/b_test.go", `var _ = read("testdata/*.json")`, nil},
		{"another target's corpus", "r/r_test.go", `var _ = read("testdata/fuzz/FuzzA")`, nil},
		{"a comment", "p/b_test.go", "// The seeds are in testdata/fuzz/FuzzA.\nvar _ = 1", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before, after := corpusSides(tc.at, "package x\n\n"+tc.code+"\n")
			b, a, refused := pairCorpora(before, after, m)
			at := tc.at + ":3 names "
			names := func(line string) bool {
				return slices.ContainsFunc(tc.named, func(n string) bool { return strings.HasPrefix(line, at+n+", and ") })
			}
			if len(tc.named) == 0 && len(refused) > 0 || len(tc.named) > 0 && !slices.ContainsFunc(refused, names) ||
				slices.ContainsFunc(refused, func(line string) bool { return !names(line) }) {
				t.Errorf("refused %q, want lines naming %q", refused, tc.named)
			}
			if !slices.Equal(b.changed, []string{"p/a_test.go"}) || !slices.Equal(a.changed, []string{"q/a_test.go"}) {
				t.Errorf("changed %q and %q, want the test files alone", b.changed, a.changed)
			}
		})
	}
}

// A linked corpus directory is one tracked path, and its seeds lie elsewhere.
func TestFuzzTargetWithALinkedCorpusIsRefused(t *testing.T) {
	t.Parallel()
	before, after := fuzzSides(map[string]string{"shared/s1": badSeed}, map[string]string{
		"p/a_test.go": fuzzTest("p", "FuzzA")}, map[string]string{"q/a_test.go": fuzzTest("q", "FuzzA")})
	dir := gitRepo(t, filesOf(before))
	if err := os.MkdirAll(filepath.Join(dir, "p/testdata/fuzz"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../shared", filepath.Join(dir, "p/testdata/fuzz/FuzzA")); err != nil {
		t.Fatal(err)
	}
	from := commitFiles(t, dir, nil)
	files := filesOf(after)
	files[kindMapPath] = []byte(moveFuzzAMap)
	to := commitFiles(t, dir, files, "p/a_test.go")
	const want = "astequal: p/testdata/fuzz/FuzzA is no directory; the seed corpus of fuzz target FuzzA of p cannot be " +
		"read there\n"
	if code, stdout, _ := renamesIn(dir, kindMapPath, from, to); code != 2 || !strings.Contains(stdout, want) {
		t.Fatalf("exit %d, stdout %q; want exit 2 and %q", code, stdout, want)
	}
}
