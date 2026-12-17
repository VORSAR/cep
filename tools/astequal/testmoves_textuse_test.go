package main

import (
	"slices"
	"strings"
	"testing"
)

// openingProd is production code that opens what it is given in each way a program can.
const openingProd = `package p

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

type Config struct{ Root, Name string }

var Dir = "/"

func Stat(name string) bool { _, err := os.Stat(name); return err == nil }

func Has(dir string) bool { _, err := fs.Stat(os.DirFS(dir), "bad.txt"); return err == nil }

func HasSet() bool { return Has(Dir) }

func List(dir string) string { c := exec.Command("ls"); c.Dir = dir; b, _ := c.Output(); return string(b) }

func Cat(name string) string { b, _ := exec.Command("cat", name).Output(); return string(b) }

func FromEnv() bool { _, err := os.Stat(filepath.Join(os.Getenv("CFG"), "bad.txt")); return err == nil }

func (c Config) Open() bool { _, err := os.Stat(filepath.Join(c.Root, "x.txt")); return err == nil }

func Name() string { return "bad.txt" }

func Upper(s string) string { return s }
`

// textCase is a move of TestP, or of the other declarations named, from p to q: before is the moved code and after
// the same code there, the same when it is empty.
type textCase struct {
	name, imports, before, after string
	decls                        []string
}

// textLines are the lines of the move, beside the files p and q hold.
func (tc textCase) textLines(t *testing.T) []string {
	t.Helper()
	both := []string{"p/p.go", openingProd, "q/q.go", "package q\n", "p/bad.txt", "x\n", "p/sub/bad.txt", "x\n",
		"p/testdata/cfg/bad.txt", "x\n", "q/testdata/cfg/ok.txt", "x\n", "q/sub/ok.txt", "x\n", "docs/x.md", "x\n"}
	after := tc.after
	if after == "" {
		after = tc.before
	}
	decls := tc.decls
	if decls == nil {
		decls = []string{"TestP"}
	}
	mv := testMove{from: "p", to: "q"}
	for _, d := range decls {
		mv.decls = append(mv.decls, "p/p_test."+d)
	}
	o := runMoveOutcome(t, append([]string{"p/a_test.go", importerFile("p_test", tc.imports, tc.before)}, both...),
		append([]string{"q/a_test.go", importerFile("q_test", tc.imports, after)}, both...), mv)
	return slices.Concat(o.differ, o.refused)
}

// wantTextLines runs each case; want is what its lines must hold one of, "" when there must be none.
func wantTextLines(t *testing.T, want string, cases []textCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			lines := tc.textLines(t)
			found := slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, want) })
			if want == "" && len(lines) > 0 || want != "" && !found {
				t.Errorf("lines %q, want one holding %q, or none for none", lines, want)
			}
		})
	}
}

const (
	textDiffers  = "differs from p/p_test."
	ofTestdata   = "reads p/testdata/cfg"
	failWhenOpen = " { t.Fatal(\"ran\") }"
)

// The functions of package testing that print nothing hand their argument to the code that runs next, so the moved
// test looks for a file in q that is in p.
func TestMoveGivingPackageTestingAPathIsRefused(t *testing.T) {
	t.Parallel()
	wantTextLines(t, ofTestdata, []textCase{
		{"a working directory", "", testBody(`t.Chdir("testdata/cfg"); if p.Stat("x.txt")` + failWhenOpen), "", nil},
		{"a variable", "", testBody(`t.Setenv("CFG", "testdata/cfg"); if p.FromEnv()` + failWhenOpen), "", nil},
		{"a seed", "", "func FuzzP(f *testing.F) { f.Add(\"testdata/cfg/bad.txt\"); f.Fuzz(func(t *testing.T, name string) " +
			"{ if p.Stat(name)" + failWhenOpen + " }) }\n", "", []string{"FuzzP"}},
	})
	wantTextLines(t, textDiffers, []textCase{
		{"a dotted working directory", "", testBody(`t.Chdir("./sub"); if p.Stat("x.txt")` + failWhenOpen), "", nil},
		{"a working directory's name", "", testBody(`t.Chdir("sub"); if p.Stat("x.txt")` + failWhenOpen), "", nil},
		{"a dotted variable", "", testBody(`t.Setenv("CFG", "./sub"); if p.FromEnv()` + failWhenOpen), "", nil},
		{"a variable in a helper", "", "func set(tb testing.TB, dir string) { tb.Setenv(\"CFG\", dir) }\n\n" +
			testBody(`set(t, "./sub"); if p.FromEnv()`+failWhenOpen), "", []string{"TestP", "set"}},
		{"a helper that is given the function", "", "func with(set func(string), dir string) { set(dir) }\n\n" +
			testBody(`with(t.Chdir, "sub"); if p.Stat("x.txt")`+failWhenOpen), "", []string{"TestP", "with"}},
	})
}

func TestMoveGivingPackageTestingNoPathIsEqual(t *testing.T) {
	t.Parallel()
	wantTextLines(t, "", []textCase{
		{"a new working directory", "", testBody(`t.Chdir(t.TempDir()); t.Setenv("MODE", p.Upper("fast"))`), "", nil},
		{"a seed", "", "func FuzzP(f *testing.F) { f.Add(\"a/b\"); f.Fuzz(func(t *testing.T, s string) { _ = p.Upper(s) }) }\n",
			"", []string{"FuzzP"}},
		{"a rebased working directory", "", testBody(`t.Chdir("../docs"); _ = p.Upper("x")`), "", nil},
		{"a message", "", testBody(`if p.Stat(t.TempDir()) { t.Skipf("no %s", "./bad") }; t.Run("./bad", func(t *testing.T) {})`),
			"", nil},
	})
}
