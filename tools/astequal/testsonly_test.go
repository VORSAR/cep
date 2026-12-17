package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// testsOnlyRefusal is the refusal of a production file that a map naming test files alone changes.
func testsOnlyRefusal(file string) string {
	return "rename: " + file + " is not a test file; a map that names test files only changes no other code"
}

// productionText is p/p.go declaring an error whose text is message, under comment.
func productionText(comment, message string) string {
	return "package p\n\nimport \"errors\"\n\n// " + comment + "\nvar ErrNegative = errors.New(\"" + message + "\")\n"
}

// helperTestFile is p/a_test.go, whose test reads the helper name.
func helperTestFile(name string) string {
	return "package p\n\nimport \"testing\"\n\nfunc " + name + "() int { return 1 }\n\nfunc TestA(t *testing.T) { _ = " +
		name + "() }\n"
}

// testsOnlyVerdict compares the two sides under m, whose Go names are of package example.com/m/p.
func testsOnlyVerdict(t *testing.T, m *renameMap, before, after []string) verdict {
	t.Helper()
	m.schema = 2
	for i := range m.goNames {
		m.goNames[i].pkg, m.goNames[i].path = pkgP, parseObjectPath(m.goNames[i].object)
	}
	fset := token.NewFileSet()
	v, err := compareRenamed(module(t, fset, before...), module(t, fset, after...), m, fset)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMapThatNamesTestFilesOnlyLeavesProductionCodeAsItWas(t *testing.T) {
	t.Parallel()
	renamed := []goRename{{object: "one", to: "single"}}
	text := []literalEdit{{file: "p/p.go", line: 6, from: "negative input", to: "input below zero"}}
	script := []literalEdit{{file: "gate/row.py", line: 1, from: "check G8-41", to: "the drain"}}
	version := []literalEdit{{file: "go.mod", line: 3, from: "v1.0.0", to: "v1.0.1"}}
	plain := productionText("ErrNegative is for a negative input.", "negative input")
	for _, c := range []struct {
		name          string
		m             *renameMap
		before, after []string
		file          string
	}{
		{"a text, the map a literal of it alone", &renameMap{literals: text},
			[]string{"p/p.go", plain, "p/a_test.go", helperTestFile("one")},
			[]string{"p/p.go", productionText("ErrNegative is for a negative input.", "input below zero"),
				"p/a_test.go", helperTestFile("one")}, "p/p.go"},
		{"a comment, beside a renamed test helper", &renameMap{goNames: renamed},
			[]string{"p/p.go", plain, "p/a_test.go", helperTestFile("one")},
			[]string{"p/p.go", productionText("ErrNegative is another error.", "negative input"),
				"p/a_test.go", helperTestFile("single")}, "p/p.go"},
		{"a Python program's text", &renameMap{literals: script},
			[]string{"p/p.go", plain, "gate/row.py", "MESSAGE = \"check G8-41\"\n"},
			[]string{"p/p.go", plain, "gate/row.py", "MESSAGE = \"the drain\"\n"}, "gate/row.py"},
		{"the module's dependencies", &renameMap{literals: version},
			[]string{"p/p.go", plain, "go.mod", "module example.com/m\n\nrequire z.example/z v1.0.0\n"},
			[]string{"p/p.go", plain, "go.mod", "module example.com/m\n\nrequire z.example/z v1.0.1\n"}, "go.mod"},
	} {
		v := testsOnlyVerdict(t, c.m, c.before, c.after)
		if want := []string{testsOnlyRefusal(c.file)}; !slices.Equal(v.refused, want) {
			t.Errorf("%s: refused %q, differ %q; want refused %q", c.name, v.refused, v.differ, want)
		}
	}
}

func TestMapThatNamesProductionCodeOrEditsATestsTextIsEqual(t *testing.T) {
	t.Parallel()
	renamedText := []literalEdit{{file: "p/p.go", line: 6, from: "p: ErrNegative", to: "p: ErrBelowZero"}}
	script := []literalEdit{{file: "gate/tests/test_row.py", line: 1, from: "check G8-41", to: "the drain"}}
	for _, c := range []struct {
		name          string
		m             *renameMap
		before, after []string
	}{
		{"a production error and its name in its text",
			&renameMap{goNames: []goRename{{object: "ErrNegative", to: "ErrBelowZero"}}, literals: renamedText},
			[]string{"p/p.go", productionText("The error.", "p: ErrNegative")},
			[]string{"p/p.go", strings.ReplaceAll(productionText("The error.", "p: ErrNegative"), "ErrNegative",
				"ErrBelowZero")}},
		{"a Python test's text", &renameMap{literals: script},
			[]string{"p/p.go", "package p\n", "gate/tests/test_row.py", "MESSAGE = \"check G8-41\"\n"},
			[]string{"p/p.go", "package p\n", "gate/tests/test_row.py", "MESSAGE = \"the drain\"\n"}},
	} {
		if v := testsOnlyVerdict(t, c.m, c.before, c.after); len(v.refused)+len(v.differ) > 0 {
			t.Errorf("%s: refused %q, differ %q; want neither", c.name, v.refused, v.differ)
		}
	}
}

// A file that production code embeds is part of the program, whatever its name; one beside it that no code embeds is
// data a test reads.
func TestLiteralsOnlyMapEditingAnEmbeddedFileIsRefused(t *testing.T) {
	t.Parallel()
	const embeds = "package p\n\nimport _ \"embed\"\n\n// Message is the text of message.txt.\n//\n" +
		"//go:embed message.txt\nvar Message string\n"
	const plain, test, equal = "package p\n", "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {}\n",
		"astequal: 0 files, 0 declarations, 0 identifiers equal; 0 objects renamed (0 linked)\n"
	mapBody := `{"schema": 2, "commit": "test(p): a message", "literals": [{"file": "p/message.txt", "line": 1, ` +
		`"from": "G8-41", "to": "the drain"}]}` + "\n"
	for _, c := range []struct {
		name, source, test, stdout string
		code                       int
	}{
		{"embedded", embeds, test, "astequal: " + testsOnlyRefusal("p/message.txt") + "\nastequal: refused\n", 2},
		{"beside the code", plain, test, equal, 0},
		{"embedded by a test of the package", plain, embeds, equal, 0},
		{"embedded by a test outside the package", plain, strings.Replace(embeds, "package p", "package p_test", 1),
			equal, 0},
	} {
		files := []string{"p/p.go", c.source, "p/p_test.go", c.test, "p/message.txt"}
		dir, from, to := kindRepo(t, append(slices.Clone(files), "check G8-41\n"),
			append(slices.Clone(files), "check the drain\n"), mapBody)
		if code, stdout, stderr := renamesIn(dir, kindMapPath, from, to); code != c.code || stdout != c.stdout ||
			stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %d, %q", c.name, code, stdout, stderr, c.code, c.stdout)
		}
	}
}

func TestMoveChangingAPythonProgramIsRefused(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	b := module(t, fset, "p/p.go", "package p\n", "gate/row.py", "NAME = \"p\"\n")
	a := module(t, fset, "p/p.go", "package p\n", "gate/row.py", "NAME = \"q\"\n")
	v, err := compareKindSides(b, a, testAMove(nil), fset)
	want := "move: gate/row.py is not a test file; a move changes test files only"
	if err != nil || !slices.Contains(v.refused, want) {
		t.Fatalf("refused %q, err %v; want it to hold %q", v.refused, err, want)
	}
}
