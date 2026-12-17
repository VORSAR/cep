package main

import (
	"slices"
	"strings"
	"testing"
)

// textMove moves TestP, whose body is before and then after, to q beside the tracked files, and returns the lines.
func textMove(t *testing.T, before, after string) []string {
	t.Helper()
	differ, refused := readMoveLines(t, before, after, "p/bad", "p/a.cep", "docs/x.md")
	return slices.Concat(differ, refused)
}

// No file function reads any of these, so each is text.
func TestMoveOfTextShapedLikeAPathIsEqual(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a separator":          `_ = strings.Split("a.b", ".")`,
		"a message":            `t.Fatal("./bad")`,
		"a looked-for message": `out := "open ./a"; _ = strings.Contains(out, "./a")`,
		"the parent":           `if len("..") == 2 { _ = ".." }`,
		"a directory's name":   `_ = strings.ToUpper("testdata")`,
		"a separator beside a file opened by name":  `name := t.TempDir(); _, _ = os.ReadFile(name); _ = strings.Split("a.b", ".")`,
		"a comparison beside a file opened by name": `name := t.TempDir(); _, _ = os.ReadFile(name); _ = t.Name() == "./bad"`,
		"a message beside a file opened by name":    `name := t.TempDir(); _, _ = os.ReadFile(name); t.Log("./bad", ".")`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if lines := textMove(t, body, body); len(lines) > 0 {
				t.Fatalf("lines %q, want none", lines)
			}
		})
	}
}

// The text is edited as a path would be, though no file function reads it.
func TestMoveEditingTextShapedLikeAPathDiffers(t *testing.T) {
	t.Parallel()
	const byName = `name := t.TempDir(); _, _ = os.ReadFile(name); `
	for name, body := range map[string]string{
		"a message":            `t.Fatal("./%")`,
		"a looked-for message": `out := "open ./bad"; _ = strings.Contains(out, "./%")`,
		"text in a local":      `out := "./%"; _ = strings.ToUpper(out)`,
		"a comparison beside a file opened by name": byName + `_ = t.Name() == "./%"`,
		"a message beside a file opened by name":    byName + `t.Log("./%")`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lines := textMove(t, strings.ReplaceAll(body, "%", "bad"), strings.ReplaceAll(body, "./%", "../p/bad"))
			if len(lines) == 0 || lines[0] != "q/q_test.TestP differs from p/p_test.TestP moved" {
				t.Fatalf("lines %q, want TestP differs", lines)
			}
		})
	}
}

// A path the code opens is compared as a path, through a local too.
func TestMoveOfAPathOpenedByNameIsReadAsAPath(t *testing.T) {
	t.Parallel()
	body := func(path string) string { return `name := "` + path + `"; _, _ = os.ReadFile(name)` }
	if lines := textMove(t, body("a.cep"), body("../p/a.cep")); len(lines) > 0 {
		t.Errorf("a rebased path: lines %q, want none", lines)
	}
	for _, path := range []string{"a.cep", "./a.cep", "./missing", "testdata/x"} {
		if lines := textMove(t, body(path), body(path)); len(lines) == 0 {
			t.Errorf("%s left unchanged: no line, want one", path)
		}
	}
}

// Text of a path's shape that production code is given is a path, or unsure when that code is not known to open a file:
// unchanged, it differs either way.
func TestMoveHandingProductionAPathIsReadAsAPath(t *testing.T) {
	t.Parallel()
	const prod = "package p\n\nimport \"os\"\n\ntype Loader interface{ Load(string) string }\n\ntype disk struct{}\n\n" +
		"func (disk) Load(name string) string { b, _ := os.ReadFile(name); return string(b) }\n\n" +
		"func New() Loader { return disk{} }\n\nfunc Show(l Loader, name string) string { return l.Load(name) }\n\n" +
		"func Upper(s string) string { return s }\n\n" +
		"var Read = os.ReadFile\n\ntype Config struct{ Path string }\n\n" +
		"func (c Config) Run() { go func() { _, _ = Read(c.Path) }() }\n"
	for _, tc := range []struct{ name, call, want string }{
		{"a file", "_ = p.Show(p.New(), \"./a.cep\")", "q/q_test.TestP differs from p/p_test.TestP moved"},
		{"testdata", "_ = p.Show(p.New(), \"testdata/a.cep\")", "moves[0]: decls[0]: p/p_test.TestP reads p/testdata/a.cep"},
		{"a variable's function", "_, _ = p.Read(\"./a.cep\")", "q/q_test.TestP differs from p/p_test.TestP moved"},
		{"a field", "p.Config{Path: \"./a.cep\"}.Run()", "q/q_test.TestP differs from p/p_test.TestP moved"},
		{"text it opens nothing with", "_ = p.Upper(\"./a.cep\")", "q/q_test.TestP differs from p/p_test.TestP moved"},
		{"text of no path", "_ = p.Upper(\"a/b\")", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			moved := func(pkg string) string { return importerFile(pkg, "", "func TestP(t *testing.T) { "+tc.call+" }\n") }
			both := []string{"p/p.go", prod, "q/q.go", "package q\n"}
			o := runMoveOutcome(t, append([]string{"p/a_test.go", moved("p_test")}, both...),
				append([]string{"q/a_test.go", moved("q_test")}, both...),
				testMove{from: "p", to: "q", decls: []string{"p/p_test.TestP"}})
			lines := slices.Concat(o.differ, o.refused)
			if tc.want == "" && len(lines) > 0 || tc.want != "" && (len(lines) == 0 || !strings.HasPrefix(lines[0], tc.want)) {
				t.Fatalf("lines %q, want one starting %q, or none for none", lines, tc.want)
			}
		})
	}
}

// go generate reads a //go:generate line for its file, and no test does.
func TestMoveLeavingAGenerateLineBehindIsEqual(t *testing.T) {
	t.Parallel()
	const decl = "const five = 5\n\nfunc TestP(t *testing.T) { _ = five }\n"
	file := func(pkg, line string) string { return "package " + pkg + "\n\nimport \"testing\"\n\n" + line + decl }
	both := []string{"p/p.go", "package p\n", "q/q.go", "package q\n"}
	o := runMoveOutcome(t, append([]string{"p/a_test.go", file("p_test", "//go:generate echo x\n")}, both...),
		append([]string{"q/a_test.go", file("q_test", "")}, both...),
		testMove{from: "p", to: "q", decls: []string{"p/p_test.TestP", "p/p_test.five"}})
	noOutcome(t, o)
}
