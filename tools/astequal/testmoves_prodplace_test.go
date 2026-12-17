package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// placeProd is production code that reads its working directory in each way a program can, with no text of the caller.
const placeProd = `package p

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type Store struct{ Root, Name string }

func (s Store) Has() bool { return Stat(filepath.Join(s.Root, "bad.txt")) }

type Opener interface{ Has() bool }

func Open(root string) Opener { return Store{Root: root} }

func Run(o Opener) bool { return o.Has() }

func Stat(name string) bool { _, err := os.Stat(name); return err == nil }

func HasBad() bool { _, err := os.Stat("bad.txt"); return err == nil }

var name = "bad.txt"

func HasNamed() bool { _, err := os.Stat(name); return err == nil }

func HasNumbered(i int) bool { _, err := os.Stat(fmt.Sprintf("sub/%d.txt", i)); return err == nil }

func HasDefault() bool { return Store{Root: "sub"}.Has() }

func In(dir string) bool { path := dir + "/"; _, err := os.Stat(path + "bad.txt"); return err == nil }

func Cwd() string { d, _ := os.Getwd(); return d }

func Abs(name string) string { d, _ := filepath.Abs(name); return d }

func Cmd(name string) *exec.Cmd { return exec.Command(name) }

func List(dir string) string { c := exec.Command("ls"); c.Dir = dir; b, _ := c.Output(); return string(b) }

func Temp() string { d, _ := os.MkdirTemp("", "x"); return d }

func Sub() (dir string) { dir = "sub"; return }

func Env() bool { return Stat(filepath.Join(os.Getenv("CFG"), "bad.txt")) }

func Upper(s string) string { return s }
`

// placeLines are the lines of the move of TestP, or of the declarations named, whose code is body, from p to q.
func placeLines(t *testing.T, body string, decls ...string) []string {
	t.Helper()
	both := []string{"p/p.go", placeProd, "q/q.go", "package q\n", "p/bad.txt", "x\n"}
	mv := testMove{from: "p", to: "q", decls: []string{"p/p_test.TestP"}}
	for _, d := range decls {
		mv.decls = append(mv.decls, "p/p_test."+d)
	}
	o := runMoveOutcome(t, append([]string{"p/a_test.go", importerFile("p_test", "", body)}, both...),
		append([]string{"q/a_test.go", importerFile("q_test", "", body)}, both...), mv)
	return slices.Concat(o.differ, o.refused)
}

// Each test finds p's bad.txt, or p's own path, before the move and not after it.
func TestMoveUsingProductionThatReadsItsDirectoryIsRefused(t *testing.T) {
	t.Parallel()
	const uses, leaves = "TestP uses production code that ", "TestP leaves "
	for _, tc := range []struct {
		name, body, want string
		decls            []string
	}{
		{"a name of its own", testBody("if p.HasBad()" + failWhenOpen), uses + "opens a relative name (p/p.go:", nil},
		{"a variable's name", testBody("if p.HasNamed()" + failWhenOpen), uses + "opens a relative name (p/p.go:", nil},
		{"a format's name", testBody("if p.HasNumbered(1)" + failWhenOpen), uses + "opens a relative name (p/p.go:", nil},
		{"a field's default", testBody("if p.HasDefault()" + failWhenOpen), uses + "opens a relative name (p/p.go:", nil},
		{"its directory", testBody(`if p.Cwd() != ""` + failWhenOpen), uses + "calls os.Getwd (p/p.go:", nil},
		{"a name a function returns", testBody("if p.In(p.Sub())" + failWhenOpen), uses + "opens a relative name (p/p.go:", nil},
		{"a variable of the environment", testBody("if p.Env()" + failWhenOpen),
			uses + "starts a path with a variable of the environment (p/p.go:", nil},
		{"a command", testBody(`b, _ := p.Cmd("ls").Output(); if len(b) > 0` + failWhenOpen),
			uses + "calls os/exec.Command (p/p.go:", nil},
		{"through an interface", testBody(`if p.Run(p.Store{})` + failWhenOpen), leaves + "Root empty", nil},
		{"a moved helper", "func cwd() string { return p.Cwd() }\n\n" + testBody(`if cwd() != ""`+failWhenOpen),
			"cwd uses production code that calls os.Getwd (p/p.go:", []string{"cwd"}},
		{"an unset field", testBody("if (p.Store{Name: \"x\"}).Has()" + failWhenOpen), leaves + "Root empty", nil},
		{"an unset variable", testBody("var s p.Store; if s.Has()" + failWhenOpen), leaves + "Root empty", nil},
		{"a new store", testBody("if new(p.Store).Has()" + failWhenOpen), leaves + "Root empty", nil},
		{"an empty field", testBody(`if (p.Store{Root: ""}).Has()` + failWhenOpen), leaves + "Root empty", nil},
		{"an empty argument", testBody(`if p.Open("").Has()` + failWhenOpen), leaves + "root empty", nil},
		{"an empty directory", testBody(`if p.List("") != ""` + failWhenOpen), leaves + "dir empty", nil},
		{"an empty name made absolute", testBody(`if p.Abs("") != ""` + failWhenOpen), leaves + "name empty", nil},
		{"an empty start of a name", testBody(`root := ""; if p.In(root)` + failWhenOpen), leaves + "dir empty", nil},
		{"a table's empty field", testBody("for _, tc := range []struct{ name, root string }{{name: \"x\"}} { if p.In(tc.root)" +
			failWhenOpen + " }"), leaves + "root empty", nil},
		{"a helper's empty argument", "func in(root string) bool { return p.In(root) }\n\n" + testBody(`if in("")`+failWhenOpen),
			leaves + "root empty", []string{"in"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			lines := placeLines(t, tc.body, tc.decls...)
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, tc.want) }) {
				t.Errorf("lines %q, want one holding %q", lines, tc.want)
			}
		})
	}
}

func TestMoveUsingProductionWithADirectoryOfItsOwnIsEqual(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a store":             testBody("if (p.Store{Root: t.TempDir()}).Has() || p.Run(p.Open(t.TempDir())) { t.Error(p.Temp()) }"),
		"a store set later":   testBody("var s p.Store; s.Root = t.TempDir(); if s.Has() { t.Error(s.Root) }"),
		"a command":           testBody("if p.List(t.TempDir()) != p.Upper(\"\") { t.Error(p.Abs(t.TempDir())) }"),
		"a name that is none": testBody("if p.Stat(\"\") { t.Error(\"a file with no name\") }"),
		"a table":             testBody("for _, tc := range []struct{ name, root string }{{root: t.TempDir()}} { if p.In(tc.root) { t.Error(tc.name) } }"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if lines := placeLines(t, body); len(lines) > 0 {
				t.Errorf("lines %q, want none", lines)
			}
		})
	}
}

// The two TestMains are equal, and each sets the variable for its own directory.
func TestMoveBetweenTestMainsThatReadTheirDirectoryThroughProductionDiffers(t *testing.T) {
	t.Parallel()
	lines := func(call string) []string {
		file := func(pkg string) string {
			return importerFile(pkg, "os", "func TestMain(m *testing.M) { _ = "+call+"; os.Exit(m.Run()) }\n")
		}
		test := func(pkg string) string {
			return "package " + pkg + "\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {}\n"
		}
		both := []string{"p/p.go", placeProd, "q/q.go", "package q\n", "p/m_test.go", file("p_test"), "q/m_test.go", file("q_test")}
		o := runMoveOutcome(t, append([]string{"p/a_test.go", test("p_test")}, both...),
			append([]string{"q/a_test.go", test("q_test")}, both...), testMove{from: "p", to: "q", decls: []string{"p/p_test.TestP"}})
		return slices.Concat(o.differ, o.refused)
	}
	const want = "testmain uses production code that calls os.Getwd (p/p.go:"
	if got := lines("p.Cwd()"); !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, want) }) {
		t.Errorf("lines %q, want one holding %q", got, want)
	}
	if got := lines("p.Temp()"); len(got) > 0 {
		t.Errorf("a temporary directory: lines %q, want none", got)
	}
}

// Two moved tests use the same production code, and the first of the map is told of, whatever order a run takes.
func TestMoveTellsWhichTestUsesProductionCodeFirst(t *testing.T) {
	t.Parallel()
	const call = "{ if p.In(p.Sub()) { t.Fatal(\"ran\") } }\n"
	lines := placeLines(t, "func TestP(t *testing.T) "+call+"\nfunc TestR(t *testing.T) "+call+"\nfunc TestS(t *testing.T) "+call,
		"TestR", "TestS")
	var uses []string
	for _, l := range lines {
		if strings.Contains(l, "uses production code") {
			uses = append(uses, l)
		}
	}
	const want = "moves[0]: decls[0]: p/p_test.TestP uses production code that opens a relative name (p/p.go:"
	if len(uses) != 1 || !strings.HasPrefix(uses[0], want) {
		t.Errorf("uses %q, want one starting %q", uses, want)
	}
}

// A move within p changes no directory, and the move to q does, though both tests use the same production code.
func TestMoveWithinADirectoryHidesNoUseOfAnotherMove(t *testing.T) {
	t.Parallel()
	const testS = "func TestS(t *testing.T) { if %Cwd() == \"\" { t.Fatal(\"none\") } }\n"
	testP := "func TestP(t *testing.T) { if p.Cwd() == \"\" { t.Fatal(\"none\") } }\n"
	both := []string{"p/p.go", placeProd, "q/q.go", "package q\n", "p/b_test.go", "package p\n"}
	fset := token.NewFileSet()
	b, _ := builtSide(t, fset, append([]string{"p/a_test.go", importerFile("p_test", "", testP),
		"p/s_test.go", "package p\n\nimport \"testing\"\n\n" + strings.ReplaceAll(testS, "%", "")}, both...))
	a, _ := builtSide(t, fset, append([]string{"q/a_test.go", importerFile("q_test", "", testP),
		"p/s_test.go", importerFile("p_test", "", strings.ReplaceAll(testS, "%", "p."))}, both...))
	o, err := compareKindSides(b, a, &renameMap{schema: 2, moves: []testMove{
		{from: "p", to: "p", decls: []string{"p/p.TestS"}, qualifiers: map[string]string{"p": "p"}, qualifierKeys: []string{"p"}},
		{from: "p", to: "q", decls: []string{"p/p_test.TestP"}},
	}}, fset)
	if err != nil {
		t.Fatal(err)
	}
	const want = "moves[1]: decls[0]: p/p_test.TestP uses production code that calls os.Getwd (p/p.go:"
	if !slices.ContainsFunc(o.refused, func(l string) bool { return strings.HasPrefix(l, want) }) ||
		slices.ContainsFunc(o.refused, func(l string) bool { return strings.HasPrefix(l, "moves[0]") }) {
		t.Errorf("differ %q, refused %q; want a refusal starting %q and none of moves[0]", o.differ, o.refused, want)
	}
}
