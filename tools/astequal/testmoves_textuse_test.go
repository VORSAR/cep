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

// Each production function looks in the directory it is given, or for the name, in its own way.
func TestMoveGivingProductionAPathIsRefused(t *testing.T) {
	t.Parallel()
	wantTextLines(t, ofTestdata, []textCase{
		{"a file system", "", testBody(`if p.Has("testdata/cfg")` + failWhenOpen), "", nil},
		{"a command's directory", "", testBody(`if p.List("testdata/cfg") != ""` + failWhenOpen), "", nil},
		{"a command's argument", "", testBody(`if p.Cat("./testdata/cfg/bad.txt") != ""` + failWhenOpen), "", nil},
		{"a variable", "", testBody(`old := p.Dir; defer func() { p.Dir = old }(); p.Dir = "testdata/cfg"; if p.HasSet()` +
			failWhenOpen), "", nil},
		{"two constants joined", "", testBody(`const dir = "testdata/"; if p.Has(dir + "cfg")` + failWhenOpen), "", nil},
	})
	wantTextLines(t, textDiffers, []textCase{
		{"a name in a command", "", testBody(`if p.Cat("bad.txt") != ""` + failWhenOpen), "", nil},
		{"a directory's name", "", testBody(`if p.Has("sub")` + failWhenOpen), "", nil},
		{"a joined name", "path/filepath", testBody(`if p.Cat(filepath.Join("sub", "bad.txt")) != ""` + failWhenOpen), "", nil},
		{"a field", "", testBody(`if (p.Config{Root: "./sub"}).Open()` + failWhenOpen), "", nil},
		{"a table's field", "", testBody(`for _, tc := range []struct{ dir string }{{"./sub"}} { if p.Has(tc.dir)` + failWhenOpen +
			" }"), "", nil},
		{"a moved helper", "", "func has(dir string) bool { return p.Has(dir) }\n\n" + testBody(`if has("./sub")`+failWhenOpen), "",
			[]string{"TestP", "has"}},
		{"a helper's result", "", "func dir() string { return \"./sub\" }\n\n" + testBody(`if p.Has(dir())`+failWhenOpen), "",
			[]string{"TestP", "dir"}},
		{"a named result", "", "func dir() (d string) { d = \"./sub\"; return }\n\n" + testBody(`if p.Has(dir())`+failWhenOpen), "",
			[]string{"TestP", "dir"}},
		{"a method production may call", "", "type root struct{}\n\nfunc (root) Dir() string { return \"./sub\" }\n\n" +
			testBody(`var r interface{ Dir() string } = root{}; if p.Has(r.Dir())`+failWhenOpen), "", []string{"TestP", "root", "root.Dir"}},
		{"a map's key", "", testBody(`dirs := map[string]bool{}; dirs["./sub"] = true; for dir := range dirs { if p.Has(dir)` +
			failWhenOpen + " }"), "", nil},
		{"a closure", "", testBody(`has := func(dir string) bool { return p.Has(dir) }; if has("./sub")` + failWhenOpen), "", nil},
		{"a pointer", "", testBody(`dir := "./sub"; d := &dir; if p.Has(*d)` + failWhenOpen), "", nil},
		{"a writer", "fmt strings", testBody(`var b strings.Builder; fmt.Fprint(&b, "./sub"); if p.Has(b.String())` + failWhenOpen), "",
			nil},
		{"a package variable", "", "var dir = \"./sub\"\n\n" + testBody(`if p.Has(dir)`+failWhenOpen), "", []string{"TestP", "dir"}},
	})
}

// The path is edited to name the same file from q.
func TestMoveRebasingAPathForProductionIsEqual(t *testing.T) {
	t.Parallel()
	wantTextLines(t, "", []textCase{
		{"a path for production", "", testBody(`if !p.Stat("bad.txt") { t.Fatal("none") }`),
			testBody(`if !p.Stat("../p/bad.txt") { t.Fatal("none") }`), nil},
		{"a directory for production", "", testBody(`if !p.Has("sub") { t.Fatal("none") }`),
			testBody(`if !p.Has("../p/sub") { t.Fatal("none") }`), nil},
		{"paths in a table", "", testBody(`for _, tc := range []struct{ file string; opens bool }{{"bad.txt", true}} {
		if p.Stat(tc.file) != tc.opens { t.Errorf("%s", tc.file) }
	}`), testBody(`for _, tc := range []struct{ file string; opens bool }{{"../p/bad.txt", true}} {
		if p.Stat(tc.file) != tc.opens { t.Errorf("%s", tc.file) }
	}`), nil},
	})
}
