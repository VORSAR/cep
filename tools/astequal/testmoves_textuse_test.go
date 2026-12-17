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

const Sub = "sub"

func Stat(name string) bool { _, err := os.Stat(name); return err == nil }

func Has(dir string) bool { _, err := fs.Stat(os.DirFS(dir), "bad.txt"); return err == nil }

func HasSet() bool { return Has(Dir) }

func List(dir string) string { c := exec.Command("ls"); c.Dir = dir; b, _ := c.Output(); return string(b) }

func Cat(name string) string { b, _ := exec.Command("cat", name).Output(); return string(b) }

func FromEnv() bool { dir, ok := os.LookupEnv("CFG"); return ok && Stat(filepath.Join(dir, "bad.txt")) }

func (c Config) Open() bool { _, err := os.Stat(filepath.Join(c.Root, "x.txt")); return err == nil }

func Name() string { return "bad.txt" }

func Upper(s string) string { return s }

func IsOrOpens(name, want string) bool { return name == want || want == "" && Stat(name) }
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
	wantTextLines(t, "uses production code that calls os/exec.Command", []textCase{
		{"a name in a command", "", testBody(`if p.Cat("bad.txt") != ""` + failWhenOpen), "", nil},
	})
	wantTextLines(t, textDiffers, []textCase{
		{"a directory's name", "", testBody(`if p.Has("sub")` + failWhenOpen), "", nil},
		{"a joined name", "path/filepath", testBody(`if p.Stat(filepath.Join("sub", "bad.txt"))` + failWhenOpen), "", nil},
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
		{"production's constant", "", testBody(`if p.Has(p.Sub)` + failWhenOpen), "", nil},
		{"a flag", "", testBody(`if p.Has(p.Upper("-dir=./sub"))` + failWhenOpen), "", nil},
		{"a subtest's name", "strings", testBody(`t.Run("sub", func(t *testing.T) { if p.Has(strings.TrimPrefix(t.Name(), "TestP/"))` +
			failWhenOpen + " })"), "", nil},
		{"a package variable", "", "var dir = \"./sub\"\n\n" + testBody(`if p.Has(dir)`+failWhenOpen), "", []string{"TestP", "dir"}},
	})
}

// The path is edited to name the same file from q.
func TestMoveRebasingAPathForProductionIsEqual(t *testing.T) {
	t.Parallel()
	wantTextLines(t, "", []textCase{
		{"a path for production", "", testBody(`if !p.Stat("./bad.txt") { t.Fatal("none") }`),
			testBody(`if !p.Stat("../p/bad.txt") { t.Fatal("none") }`), nil},
		{"a directory for production", "", testBody(`if !p.Has("./sub") { t.Fatal("none") }`),
			testBody(`if !p.Has("../p/sub") { t.Fatal("none") }`), nil},
		{"paths in a table", "", testBody(`for _, tc := range []struct{ file string; opens bool }{{"./bad.txt", true}} {
		if p.Stat(tc.file) != tc.opens { t.Errorf("%s", tc.file) }
	}`), testBody(`for _, tc := range []struct{ file string; opens bool }{{"../p/bad.txt", true}} {
		if p.Stat(tc.file) != tc.opens { t.Errorf("%s", tc.file) }
	}`), nil},
	})
}

// The text decides a comparison's result, so an edit of it changes the test though another text names a file.
func TestMoveEditingComparedTextDiffers(t *testing.T) {
	t.Parallel()
	const opens = `_ = p.Stat("/none"); `
	edit := func(name, imports, code string, decls ...string) textCase {
		return textCase{name, imports, strings.ReplaceAll(code, "%", "bad.txt"), strings.ReplaceAll(code, "%", "../p/bad.txt"), decls}
	}
	wantTextLines(t, textDiffers, []textCase{
		edit("a local", "", testBody(opens+`want := "%"; if got := p.Name(); got == want`+failWhenOpen)),
		edit("a case", "", testBody(opens+`switch p.Name() { case "%": t.Fatal("ran") }`)),
		edit("a table's field", "", testBody(opens+`for _, tc := range []struct{ want string }{{"%"}} { if p.Name() == tc.want`+
			failWhenOpen+" }")),
		edit("a list", "slices", testBody(opens+`if slices.Contains([]string{"%"}, p.Name())`+failWhenOpen)),
		edit("a helper's argument", "", "func same(got, want string) bool { return got == want }\n\n"+
			testBody(opens+`if same(p.Name(), "%")`+failWhenOpen), "TestP", "same"),
		edit("a closure's argument", "", testBody(opens+`same := func(got, want string) bool { return got == want }; `+
			`if same(p.Name(), "%")`+failWhenOpen)),
		edit("a constant", "", "const want = \"%\"\n\n"+testBody(opens+`if p.Name() == want`+failWhenOpen), "TestP", "want"),
		edit("a map's key", "", testBody(opens+`if map[string]bool{p.Name(): true}["%"]`+failWhenOpen)),
		edit("production's argument", "", testBody(opens+`if p.Upper("%") == p.Name()`+failWhenOpen)),
		edit("the argument of production that may open it", "strings",
			testBody(`if p.IsOrOpens(strings.ToLower("BAD.TXT"), "%")`+failWhenOpen)),
		edit("an opened name compared too", "", testBody(`name := "%"; _ = p.Stat(name); if name == p.Name()`+failWhenOpen)),
	})
}

func TestMoveOfComparedTextIsEqual(t *testing.T) {
	t.Parallel()
	wantTextLines(t, "", []textCase{
		{"a table", "fmt strings", testBody(`for _, tc := range []struct{ name, want string }{{"./bad", "../q"}, {name: "sub", want: "."}} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, _ := strings.Cut(p.Upper("x")+fmt.Sprintf("%s", tc.name), ".")
			if strings.HasPrefix(got, tc.want) { t.Errorf("%s: got %q, want %q", tc.name, got, tc.want) }
		})
	}`), "", nil},
		{"a struct that holds another of its type", "", "type node struct {\n\ttext string\n\tnext *node\n}\n\n" +
			testBody(`n := &node{text: "sub"}; for range 3 { n = &node{next: n} }; if n.text == p.Upper("x") { t.Error(n.next.text) }`), "",
			[]string{"TestP", "node"}},
		{"a moved helper", "", "func same(t *testing.T, got, want string) { if got != want { t.Error(got, want) } }\n\n" +
			testBody(`same(t, p.Upper("x"), "./bad")`), "", []string{"TestP", "same"}},
		{"a separator", "strings", testBody(`_ = strings.Split(p.Upper("a.b"), ".")`), "", nil},
		{"a command in a new directory", "os/exec", testBody(`c := exec.Command("ls", "./"); c.Dir = t.TempDir(); if c.Run() != nil { t.Error(p.Upper("x")) }`),
			"", nil},
		{"a file system's name", "io/fs os", testBody(`root, _ := os.OpenRoot(t.TempDir()); if _, err := root.Stat("bad.txt"); err == nil { t.Error(p.Upper("x")) }
	if _, err := fs.Stat(root.FS(), "sub"); err == nil { t.Error("./sub") }`), "", nil},
	})
}

// Each looks for a file of p, and of q after the move.
func TestMoveNamingAFileByALibrarysLookupDiffers(t *testing.T) {
	t.Parallel()
	const differs = "q/q_test.TestP differs from p/p_test.TestP moved"
	wantOwnPlaces(t, []ownPlace{
		{"exec.LookPath", "\t\"os/exec\"\n", testBody("_, _ = exec.LookPath(\"./bad.sh\")"), differs, nil},
		{"exec.LookPath of testdata", "\t\"os/exec\"\n", testBody("_, _ = exec.LookPath(\"testdata/bad.sh\")"), "reads p/testdata/bad.sh", nil},
		{"os.Chown", "\t\"os\"\n", testBody("_ = os.Chown(\"bad.txt\", -1, -1)"), differs, nil},
		{"os.Lchown", "\t\"os\"\n", testBody("_ = os.Lchown(\"bad.txt\", -1, -1)"), differs, nil},
	})
	wantOwnPlaces(t, []ownPlace{
		{"a command of the system", "\t\"os/exec\"\n", testBody("_, _ = exec.LookPath(\"/bin/ls\")\n\tname := \"go\"\n\t" +
			"_, _ = exec.LookPath(name)"), "", nil},
		{"a file of its own", "\t\"os\"\n", testBody("_ = os.Lchown(t.TempDir(), -1, -1)"), "", nil},
	})
}
