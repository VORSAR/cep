package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// mapOfMoves is a rename map of packages and files moves: kind, from, to triples.
func mapOfMoves(triples ...string) *renameMap {
	m := &renameMap{}
	for i := 0; i < len(triples); i += 3 {
		move := pathMove{from: triples[i+1], to: triples[i+2]}
		if triples[i] == "packages" {
			m.packages = append(m.packages, move)
		} else {
			m.files = append(m.files, move)
		}
	}
	return m
}

// movedPackageSides are a module whose package of directory from (named box) moves to directory to with its
// sub-package, both its test packages and every importer (one with an explicit alias, one without) updated.
func movedPackageSides(from, to string) (before, after []string) {
	files := []string{
		"DIR/a.go", "package box\n\nimport \"io\"\n\nvar Size = 1\n\ntype Reader interface{ Read() io.Reader }\n",
		"DIR/a_test.go", "package box\n\nimport \"testing\"\n\nfunc TestSize(t *testing.T) { println(Size) }\n",
		"DIR/b_test.go", "package box_test\n\nimport (\n\t\"testing\"\n\n\tbox \"example.com/m/DIR\"\n)\n\n" +
			"func TestOutside(t *testing.T) { println(box.Size) }\n",
		"DIR/sub/s.go", "package sub\n\nimport \"example.com/m/DIR\"\n\nvar Double = box.Size * 2\n",
		"q/q.go", "package q\n\nimport (\n\t\"io\"\n\n\tbox \"example.com/m/DIR\"\n\t\"example.com/m/DIR/sub\"\n)\n\n" +
			"func Q(r io.Reader, b box.Reader) int { return box.Size + sub.Double }\n",
		"r/r.go", "package r\n\nimport \"example.com/m/DIR\"\n\nvar R = box.Size\n",
	}
	for _, text := range files {
		before = append(before, strings.ReplaceAll(text, "DIR", from))
		after = append(after, strings.ReplaceAll(text, "DIR", to))
	}
	return before, after
}

func TestRenamedPackageMovedCoreEqual(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	wantMapVerdict(t, mapOfMoves("packages", "io", "box"), before, after, 0)
}

// replacedIn returns the pairs with old replaced by text in the source of file.
func replacedIn(pairs []string, file, old, text string) []string {
	edited := slices.Clone(pairs)
	i := slices.Index(edited, file)
	edited[i+1] = strings.Replace(edited[i+1], old, text, 1)
	return edited
}

func TestRenamedPackageMovedAndEditedUnequal(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	wantMapVerdict(t, mapOfMoves("packages", "io", "box"), before, replacedIn(after, "box/a.go", "Size = 1", "Size = 2"),
		1, "box: var example.com/m/box.Size differs")
}

func TestRenamedPackageMovedWithAnObjectRenamedEqual(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	for i := 1; i < len(after); i += 2 {
		after[i] = strings.ReplaceAll(strings.ReplaceAll(after[i], "Size = 1", "Width = 1"), "println(Size)", "println(Width)")
		after[i] = strings.ReplaceAll(after[i], "box.Size", "box.Width")
	}
	m := goRenamesOfP("Size", "Width")
	m.goNames[0].pkg = "example.com/m/io"
	m.packages = []pathMove{{from: "io", to: "box"}}
	wantMapVerdict(t, m, before, after, 0)
	m.goNames[0].pkg = "example.com/m/box" // the after side's path names no before-side package
	wantMapVerdict(t, m, before, after, 2, "go[0]: example.com/m/box has no object Size")
}

func TestRenamedPackageMovedPartlyRefused(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	before, after = append(before, "io/left.go", "package box\n"), append(after, "io/left.go", "package box\n")
	wantMapVerdict(t, mapOfMoves("packages", "io", "box"), before, after, 2,
		"packages[0]: io/left.go is still at the after side")
}

func TestRenamedPackageMovedOrdersCompared(t *testing.T) {
	t.Parallel()
	before := []string{"io/a.go", strings.Replace(effectSource("var first = effect(\"a\")\n\nvar second = effect(\"b\")\n"),
		"package p", "package box", 1)}
	after := []string{"box/a.go", strings.Replace(effectSource("var second = effect(\"b\")\n\nvar first = effect(\"a\")\n"),
		"package p", "package box", 1)}
	wantMapVerdict(t, mapOfMoves("packages", "io", "box"), before, after, 2,
		"package example.com/m/box: variable initialisation order differs")
	const test, second = "func TestA(t *testing.T) {}\n\n", "func TestB(t *testing.T) {}\n\n"
	const head = "package box_test\n\nimport \"testing\"\n\n"
	wantMapVerdict(t, mapOfMoves("packages", "io", "box"), []string{"io/a_test.go", head + test + second},
		[]string{"box/a_test.go", head + second + test}, 2, "package example.com/m/box_test: Test function order differs")
}

func TestRenamedPackageTargetHeldBeforeRefused(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	before = append(before, "box/doc.go", "package box\n")
	after = append(after, "box/doc.go", "package box\n")
	wantMapVerdict(t, mapOfMoves("packages", "io", "box"), before, after, 2,
		"packages[0]: box already exists at the before side")
}

func TestRenamedPackagesPairInLiteralEqual(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "cepio")
	before = append(before, "w/w.go", "package w\n\nvar Dir = \"io\"\n")
	after = append(after, "w/w.go", "package w\n\nvar Dir = \"cepio\"\n")
	m := mapOfMoves("packages", "io", "cepio")
	m.literals = []literalEdit{{file: "w/w.go", line: 3, from: `"io"`, to: `"cepio"`}}
	wantMapVerdict(t, m, before, after, 0)
}

func TestRenamedStdlibIoImportChangedUnequal(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "cepio")
	after = replacedIn(after, "q/q.go", "\t\"io\"\n\n\tbox", "\tio \"example.com/m/cepio\"\n\n\tbox")
	wantMapVerdict(t, mapOfMoves("packages", "io", "cepio"), before, after, 1,
		`q: func example.com/m/q.Q differs`,
		`q/q.go:10:10: io resolves to import "example.com/m/cepio" io, before import "io" io`,
		`q/q.go:10:13: Reader resolves to example.com/m/cepio.Reader, before io.Reader`,
		`q: import "example.com/m/cepio" as import "example.com/m/cepio" io differs`, `q: import "io" differs`)
}

// movedFile is package p's a.go and the file of the given name.
func movedFile(name, body string) []string {
	return []string{"p/a.go", "package p\n\nvar Old = 1\n", name, "package p\n\n" + body}
}

func TestRenamedFileNoInitEqual(t *testing.T) {
	t.Parallel()
	const body = "func F() int { return Old }\n"
	wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), movedFile("p/z.go", body), movedFile("p/b.go", body), 0)
	renamed := movedFile("p/b.go", strings.ReplaceAll(body, "Old", "New"))
	renamed[1] = "package p\n\nvar New = 1\n"
	m := goRenamesOfP("Old", "New")
	m.files = []pathMove{{from: "p/z.go", to: "p/b.go"}}
	wantMapVerdict(t, m, movedFile("p/z.go", body), renamed, 0)
}

// TestRenamedFileWithBlankVariableNoOrderChangeEqual: the moved file keeps its place among the package's files.
func TestRenamedFileWithBlankVariableNoOrderChangeEqual(t *testing.T) {
	t.Parallel()
	const body = "var _ = Old\n"
	wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), movedFile("p/z.go", body), movedFile("p/b.go", body), 0)
}

func TestRenamedFileRenamedAndEditedUnequal(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), movedFile("p/z.go", "func F() int { return Old }\n"),
		movedFile("p/b.go", "func F() int { return Old + 1 }\n"), 1, "p: func example.com/m/p.F differs")
}

func TestRenamedFileInPackageWithInitRefused(t *testing.T) {
	t.Parallel()
	const body, initFunction = "func F() int { return Old }\n", "package p\n\nfunc init() { println(Old) }\n"
	for _, holder := range []string{"p/c.go", "p/c_test.go"} {
		before := append(movedFile("p/z.go", body), holder, initFunction)
		after := append(movedFile("p/b.go", body), holder, initFunction)
		wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), before, after, 2, "files[0]: p has init functions")
	}
}

func TestRenamedFileReordersInitRefused(t *testing.T) {
	t.Parallel()
	side := func(name string) []string {
		return []string{"p/m.go", effectSource("var first = effect(\"a\")\n"),
			name, "package p\n\nvar second = effect(\"b\")\n"}
	}
	wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), side("p/z.go"), side("p/b.go"), 2, initOrderRefusalP)
	blank := func(name string) []string {
		return []string{"p/m.go", effectSource("var _ = effect(\"a\")\n"), name, "package p\n\nvar _ = effect(\"b\")\n"}
	}
	wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), blank("p/z.go"), blank("p/b.go"), 2, initOrderRefusalP)
}

func TestRenamedFileMoveEndsRefused(t *testing.T) {
	t.Parallel()
	const body = "func F() int { return Old }\n"
	m := mapOfMoves("files", "p/z.go", "p/b.go")
	wantMapVerdict(t, m, append(movedFile("p/z.go", body), "p/b.go", "package p\n"), movedFile("p/b.go", body), 2,
		"files[0]: p/b.go already exists at the before side")
	wantMapVerdict(t, m, movedFile("p/z.go", body), append(movedFile("p/b.go", body), "p/z.go", "package p\n"), 2,
		"files[0]: p/z.go is still at the after side")
	wantMapVerdict(t, m, movedFile("p/a_test.go", "func F() int { return Old }\n"), movedFile("p/b.go", body), 2,
		"files[0]: p/z.go is not at the before side", "p/a_test.go is added or deleted and no files or packages entry pairs it")
}

func TestRenamedFileNamedByDirectiveRefused(t *testing.T) {
	t.Parallel()
	for _, directive := range []string{"//go:generate cat z.go", "//go:embed *.go"} {
		const head = "package p\n\nimport _ \"embed\"\n\n"
		holder := head + directive + "\nvar Text string\n"
		before := []string{"p/a.go", holder, "p/z.go", "package p\n\nfunc F() {}\n"}
		after := []string{"p/a.go", holder, "p/b.go", "package p\n\nfunc F() {}\n"}
		wantMapVerdict(t, mapOfMoves("files", "p/z.go", "p/b.go"), before, after, 2,
			"files[0]: a //go:embed or //go:generate line names z.go")
	}
}

// TestRenamedMovedFileNoUnitCompilesRefused: a file no unit compiles is never compared, so its move is refused.
func TestRenamedMovedFileNoUnitCompilesRefused(t *testing.T) {
	t.Parallel()
	for _, m := range []*renameMap{
		mapOfMoves("files", "p/z_plan9.go", "p/b_plan9.go"), mapOfMoves("packages", "p", "r"),
	} {
		fset := token.NewFileSet()
		var sides [2]side
		for i, name := range []string{"p/z_plan9.go", movedPath("p/z_plan9.go", m)} {
			sides[i] = module(t, fset, pathOnSide(i, m, "p/a.go"), "package p\n\nvar A = 1\n")
			sides[i].files[name], sides[i].tracked[name] = []byte("package p\n"), true
			sides[i].changed = append(sides[i].changed, name)
		}
		v, err := compareRenamed(sides[0], sides[1], m, fset)
		var want []string
		for _, name := range []string{"p/z_plan9.go", movedPath("p/z_plan9.go", m)} {
			want = append(want, name+": no package built on this platform holds it; the proof cannot compare it")
		}
		slices.Sort(want)
		if err != nil || !slices.Equal(v.refused, want) {
			t.Errorf("compareRenamed: %v, refused %q, differ %q; want refused %q", err, v.refused, v.differ, want)
		}
	}
}

// pathOnSide is name on the before side (i 0), moved on the after side.
func pathOnSide(i int, m *renameMap, name string) string {
	if i == 0 {
		return name
	}
	return movedPath(name, m)
}
