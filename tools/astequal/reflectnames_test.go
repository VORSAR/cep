package main

import (
	"slices"
	"testing"
)

// reflectNameQ is package q's struct T with one field named field and Make, which hands a T out as an any.
func reflectNameQ(field string) string {
	return "package q\n\ntype T struct{ " + field + " string }\n\nfunc Make() any { return T{} }\n"
}

// reflectNameMap renames q's T.Name to Title.
func reflectNameMap() *renameMap {
	m := goMap("example.com/m/q", "T.Name")
	m.goNames[0].to = "Title"
	return m
}

// reflectNameTest is a test file of package pkg that reads a field's name of q's T as expr and holds condition.
func reflectNameTest(pkg, imports, body string) string {
	return "package " + pkg + "\n\nimport (\n\t\"reflect\"\n\t\"testing\"\n" + imports + ")\n\n" +
		"func TestNames(t *testing.T) {\n" + body + "}\n"
}

// wantReflectNames compares q with T.Name renamed to Title under m, the file name holding beforeText, then afterText.
func wantReflectNames(t *testing.T, m *renameMap, name, beforeText, afterText string, exit int, lines ...string) {
	t.Helper()
	wantMapVerdict(t, m, []string{"q/q.go", reflectNameQ("Name"), name, beforeText},
		[]string{"q/q.go", reflectNameQ("Title"), name, afterText}, exit, lines...)
}

const (
	importsQ           = "\n\t\"example.com/m/q\"\n"
	comparesOldName    = "\tif reflect.TypeOf(q.Make()).Field(0).Name == \"Name\" {\n\t\tt.Skip()\n\t}\n"
	reflectNameRefused = "go[0]: example.com/m/q.T.Name is read by name by reflect (r/r_test.go:11)"
)

// TestRenamedReflectNameComparedRefused: in another package that never spells T, in the declaring package, with the
// literal kept, and by each other way to read a name: a switch case, a map key, a lookup, a constant.
func TestRenamedReflectNameComparedRefused(t *testing.T) {
	t.Parallel()
	other := reflectNameTest("r", importsQ, comparesOldName)
	wantReflectNames(t, reflectNameMap(), "r/r_test.go", other, other, 2, reflectNameRefused)

	declaring := reflectNameTest("q", "", "\tif reflect.TypeFor[T]().Field(0).Name == \"Name\" {\n\t\tt.Skip()\n\t}\n")
	wantReflectNames(t, reflectNameMap(), "q/q_test.go", declaring, declaring, 2,
		"go[0]: example.com/m/q.T.Name is read by name by reflect (q/q_test.go:9)")

	kept := reflectNameMap()
	kept.kept = []keptString{{file: "r/r_test.go", line: 11, text: "\"Name\""}}
	wantReflectNames(t, kept, "r/r_test.go", other, other, 2, reflectNameRefused)

	for _, body := range []string{
		"\tswitch reflect.TypeOf(q.Make()).Field(0).Name {\n\tcase \"Name\":\n\t\tt.Skip()\n\t}\n",
		"\t_ = reflect.TypeOf(q.Make()).Field(0).Name\n\t_ = map[string]bool{\"Name\": true}\n",
		"\tnamed := reflect.ValueOf(q.Make())\n\tif named.FieldByName(\"Name\").IsValid() {\n\t\tt.Skip()\n\t}\n",
		"\t_ = reflect.TypeOf(q.Make()).Field(0).Name\n\tconst old = \"Na\" + \"me\"\n\tt.Log(old)\n",
	} {
		source := reflectNameTest("r", importsQ, body)
		wantReflectNames(t, reflectNameMap(), "r/r_test.go", source, source, 2,
			"go[0]: example.com/m/q.T.Name is read by name by reflect (r/r_test.go:12)")
	}
}

// TestRenamedReflectNameComparedInOtherTestFileRefused: the read is in one test file of the package, the literal in
// another, and so is a constant the test takes from another package.
func TestRenamedReflectNameComparedInOtherTestFileRefused(t *testing.T) {
	t.Parallel()
	sides := func(field, literalFile, literalSource string) []string {
		return []string{"q/q.go", reflectNameQ(field), "r/r.go", "package r\n\nconst Want = \"Name\"\n",
			"r/export_test.go", "package r\n\nimport \"reflect\"\n\n" +
				"func NameOf(v any) string { return reflect.TypeOf(v).Field(0).Name }\n", literalFile, literalSource}
	}
	literal := "package r_test\n\nimport (\n\t\"example.com/m/q\"\n\t\"example.com/m/r\"\n)\n\n" +
		"var Same = r.NameOf(q.Make()) == \"Name\"\n"
	wantMapVerdict(t, reflectNameMap(), sides("Name", "r/x_test.go", literal), sides("Title", "r/x_test.go", literal), 2,
		"go[0]: example.com/m/q.T.Name is read by name by reflect (r/x_test.go:8)")
	constant := "package r_test\n\nimport (\n\t\"example.com/m/q\"\n\t\"example.com/m/r\"\n)\n\n" +
		"var Same = r.NameOf(q.Make()) == r.Want\n"
	wantMapVerdict(t, reflectNameMap(), sides("Name", "r/x_test.go", constant), sides("Title", "r/x_test.go", constant),
		2, "go[0]: example.com/m/q.T.Name is read by name by reflect (r/x_test.go:8)")
}

// TestRenamedReflectTypeAndMethodNameComparedRefused: a type's name, plain and qualified, and a method's.
func TestRenamedReflectTypeAndMethodNameComparedRefused(t *testing.T) {
	t.Parallel()
	for _, shape := range []struct{ object, old, to, condition string }{
		{"T", "T", "Title", "reflect.TypeOf(q.Make()).Name() == \"T\""},
		{"T", "T", "Title", "reflect.TypeOf(q.Make()).String() == \"q.T\""},
		{"T.Run", "Run", "Start", "reflect.TypeOf(q.Make()).Method(0).Name == \"Run\""},
	} {
		source := func(typeName, method string) string {
			return "package q\n\ntype " + typeName + " struct{}\n\nfunc (" + typeName + ") " + method + "() {}\n\n" +
				"func Make() any { return " + typeName + "{} }\n"
		}
		m := goMap("example.com/m/q", shape.object)
		m.goNames[0].to = shape.to
		after := source("T", "Start")
		if shape.object == "T" {
			after = source("Title", "Run")
		}
		test := reflectNameTest("r", importsQ, "\tif "+shape.condition+" {\n\t\tt.Skip()\n\t}\n")
		wantMapVerdict(t, m, []string{"q/q.go", source("T", "Run"), "r/r_test.go", test},
			[]string{"q/q.go", after, "r/r_test.go", test}, 2,
			"go[0]: example.com/m/q."+shape.object+" is read by name by reflect (r/r_test.go:11)")
	}
}

// TestRenamedReflectNameNotComparedEqual: the literal edited by a literals entry, another literal, a name that
// reaches only failure text, a test that reads no name, and a literal in a package whose tests read none.
func TestRenamedReflectNameNotComparedEqual(t *testing.T) {
	t.Parallel()
	edited := reflectNameMap()
	edited.literals = []literalEdit{{file: "r/r_test.go", line: 11, from: "\"Name\"", to: "\"Title\""}}
	wantReflectNames(t, edited, "r/r_test.go", reflectNameTest("r", importsQ, comparesOldName),
		reflectNameTest("r", importsQ, swapped(comparesOldName, "\"Name\"", "\"Title\"")), 0)
	for _, body := range []string{
		"\tif reflect.TypeOf(q.Make()).Field(0).Name == \"Other\" {\n\t\tt.Skip()\n\t}\n",
		"\tt.Errorf(\"field %s\", reflect.TypeOf(q.Make()).Field(0).Name)\n",
		"\tif reflect.DeepEqual(q.Make(), \"Name\") {\n\t\tt.Skip()\n\t}\n",
	} {
		source := reflectNameTest("r", importsQ, body)
		wantReflectNames(t, reflectNameMap(), "r/r_test.go", source, source, 0)
	}
	reads := reflectNameTest("r", importsQ, "\t_ = reflect.TypeOf(q.Make()).Field(0).Name\n")
	sides := func(field string) []string {
		return []string{"q/q.go", reflectNameQ(field), "r/r_test.go", reads, "s/s_test.go", "package s\n\nvar S = \"Name\"\n"}
	}
	wantMapVerdict(t, reflectNameMap(), sides("Name"), sides("Title"), 0)
}

// TestRenamedReflectNameComparedThroughCLIRefused is the audit's q/z/r shape: Name is scoped (z declares another), so
// the leftover scan does not read r's string.
func TestRenamedReflectNameComparedThroughCLIRefused(t *testing.T) {
	t.Parallel()
	const z = "package z\n\ntype Z struct{ Name int }\n"
	dir := gitRepo(t, src("go.mod", tinyModule, "q/q.go", reflectNameQ("Name"), "z/z.go", z,
		"r/r_test.go", reflectNameTest("r", importsQ, comparesOldName)))
	before := gitIn(t, dir, "rev-parse", "HEAD")
	after := commitFiles(t, dir, src("q/q.go", reflectNameQ("Title"), renamesMapPath, `{"schema": 1, "commit": `+
		`"refactor(q): Name -> Title", "go": [{"pkg": "example.com/m/q", "object": "T.Name", "to": "Title"}]}`+"\n"))
	wantRenamesExit(t, dir, 2, "astequal: "+reflectNameRefused+"\nastequal: refused\n", "", renamesMapPath, before, after)
}

// grammarSides is internal/parser's grammar type typeName, the words keyed by key in a file of their own, and a site
// that asks for expected.
func grammarSides(typeName, key, expected string) []string {
	return []string{"internal/parser/grammar.go", "package parser\n\ntype " + typeName + " struct {\n\tX string `parser:\"@Ident\"`\n}\n",
		"internal/parser/words.go", "package parser\n\nvar productionWords = map[string]string{\n\t\"" + key + "\": \"a thing\",\n}\n",
		"internal/parser/site.go", "package parser\n\ntype site struct{ msg string }\n\n" +
			"func (s site) expects(what string) bool { return s.msg == what }\n\n" +
			"func at(s site) bool { return s.expects(\"" + expected + "\") }\n"}
}

// grammarMap renames internal/parser's PosElem to PositiveElem.
func grammarMap(literals ...literalEdit) *renameMap {
	m := goMap("example.com/m/internal/parser", "PosElem")
	m.goNames[0].to, m.literals = "PositiveElem", literals
	return m
}

// grammarLiterals are the literals entries of the words' key and the site's expected name.
func grammarLiterals() (key, expected literalEdit) {
	return literalEdit{file: "internal/parser/words.go", line: 4, from: "\"PosElem\"", to: "\"PositiveElem\""},
		literalEdit{file: "internal/parser/site.go", line: 7, from: "\"PosElem\"", to: "\"PositiveElem\""}
}

// TestGrammarTypeNamesLeft: the lines of the literals no literals entry edits, whatever kept says.
func TestGrammarTypeNamesLeft(t *testing.T) {
	t.Parallel()
	key, expected := grammarLiterals()
	const keyLine = `participle type PosElem renamed; productionWords key "PosElem" unchanged`
	const expectsLine = `participle type PosElem renamed; expects("PosElem") unchanged`
	keptKey := grammarMap(expected)
	keptKey.kept = []keptString{{file: key.file, line: key.line, text: key.from}}
	otherType := grammarMap()
	otherType.goNames[0].object, otherType.goNames[0].path = "site", parseObjectPath("site")
	for _, shape := range []struct {
		m    *renameMap
		want []string
	}{
		{grammarMap(key, expected), nil}, {grammarMap(expected), []string{keyLine}}, {keptKey, []string{keyLine}},
		{grammarMap(key), []string{expectsLine}}, {grammarMap(), []string{keyLine, expectsLine}}, {otherType, nil},
	} {
		c := checkedModule(t, grammarSides("PosElem", "PosElem", "PosElem")...)
		targets, refused := c.resolveTargets(shape.m)
		if got := grammarTypeNamesLeft(c, modulePath, shape.m, targets); len(refused) != 0 || !slices.Equal(got, shape.want) {
			t.Errorf("grammarTypeNamesLeft: refused %q, got %q, want %q", refused, got, shape.want)
		}
	}
}

// TestRenamedReflectNameImportPathEqual: an import path that spells a renamed field's name is no compared string.
func TestRenamedReflectNameImportPathEqual(t *testing.T) {
	t.Parallel()
	m := goMap("example.com/m/q", "T.errors")
	m.goNames[0].to = "failures"
	sides := func(field string) []string {
		return []string{"q/q.go", "package q\n\ntype T struct{ " + field + " int }\n\nfunc Make() any { return T{} }\n",
			"r/r_test.go", reflectNameTest("r", "\t\"errors\"\n"+importsQ,
				"\t_ = reflect.TypeOf(q.Make()).Field(0).Name\n\t_ = errors.New(\"x\")\n")}
	}
	wantMapVerdict(t, m, sides("errors"), sides("failures"), 0)
}

// TestRenamedReflectNameUnreachableEqual: a test reading a reflect name in a package that does not import the
// renamed field's package, directly or through others, cannot reach it (TG-3's internal/model shape).
func TestRenamedReflectNameUnreachableEqual(t *testing.T) {
	t.Parallel()
	sides := func(field string) []string {
		return []string{"q/q.go", reflectNameQ(field), "s/s.go", "package s\n\ntype S struct{ Name int }\n",
			"s/s_test.go", reflectNameTest("s", "", "\tif reflect.TypeFor[S]().Field(0).Name == \"Name\" {\n\t\tt.Skip()\n\t}\n")}
	}
	wantMapVerdict(t, reflectNameMap(), sides("Name"), sides("Title"), 0)
}

// TestRenamedGrammarTypeKeyMissedUnequal is §2.11's participle row: a grammar type renamed while its productionWords key
// is left is a difference (exit 1) with the note's line, also when a kept entry names the key; so is an expects
// argument left, called as a method or as a plain function.
func TestRenamedGrammarTypeKeyMissedUnequal(t *testing.T) {
	t.Parallel()
	key, expected := grammarLiterals()
	const keyLine = `participle type PosElem renamed; productionWords key "PosElem" unchanged`
	wantMapVerdict(t, grammarMap(expected), grammarSides("PosElem", "PosElem", "PosElem"),
		grammarSides("PositiveElem", "PosElem", "PositiveElem"), 1, keyLine)
	keptKey := grammarMap(expected)
	keptKey.kept = []keptString{{file: key.file, line: key.line, text: key.from}}
	wantMapVerdict(t, keptKey, grammarSides("PosElem", "PosElem", "PosElem"),
		grammarSides("PositiveElem", "PosElem", "PositiveElem"), 1, keyLine)
	wantMapVerdict(t, grammarMap(key), grammarSides("PosElem", "PosElem", "PosElem"),
		grammarSides("PositiveElem", "PositiveElem", "PosElem"), 1,
		`participle type PosElem renamed; expects("PosElem") unchanged`)
	plain := func(typeName, called string) []string {
		return []string{"internal/parser/grammar.go", "package parser\n\ntype " + typeName +
			" struct {\n\tX string `parser:\"@Ident\"`\n}\n",
			"internal/parser/site.go", "package parser\n\nfunc expects(what string) bool { return what == \"\" }\n\n" +
				"var Seen = expects(\"" + called + "\")\n"}
	}
	wantMapVerdict(t, grammarMap(), plain("PosElem", "PosElem"), plain("PositiveElem", "PosElem"), 1,
		`participle type PosElem renamed; expects("PosElem") unchanged`)
}

// TestRenamedGrammarTypeKeyMissedThroughCLIUnequal: the key left through the CLI, the expects literal listed.
func TestRenamedGrammarTypeKeyMissedThroughCLIUnequal(t *testing.T) {
	t.Parallel()
	files := func(sources []string) map[string][]byte { return src(sources...) }
	before := files(grammarSides("PosElem", "PosElem", "PosElem"))
	before["go.mod"] = []byte(tinyModule)
	dir := gitRepo(t, before)
	base := gitIn(t, dir, "rev-parse", "HEAD")
	after := files(grammarSides("PositiveElem", "PosElem", "PositiveElem"))
	after[renamesMapPath] = []byte(`{"schema": 1, "commit": "refactor(parser): PosElem -> PositiveElem", "go": [{"pkg": ` +
		`"example.com/m/internal/parser", "object": "PosElem", "to": "PositiveElem"}], "literals": [{"file": ` +
		`"internal/parser/site.go", "line": 7, "from": "\"PosElem\"", "to": "\"PositiveElem\""}]}` + "\n")
	renamed := commitFiles(t, dir, after)
	wantRenamesExit(t, dir, 1, "astequal: participle type PosElem renamed; productionWords key \"PosElem\" unchanged\n",
		"", renamesMapPath, base, renamed)
}
