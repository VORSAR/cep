package main

import (
	"maps"
	"slices"
	"testing"
)

// structTagSide is p/a.go with the struct field field tagged tag on line 4 and the variable name holding the string
// literal lit on line 7.
func structTagSide(field, tag, name, lit string) []string {
	return []string{"p/a.go", "package p\n\ntype report struct {\n\t" + field + " int `" + tag + "`\n}\n\nvar " +
		name + " = " + lit + "\n"}
}

// structTagMap renames the field report.Shapes and the variable shapes, so shapes → forms is a pair of the map and a
// tag edit passes the token rule (break-it G-E1's shape).
func structTagMap() *renameMap {
	return goRenamesOfP("report.Shapes", "Forms", "shapes", "forms")
}

// TestRenamedLiteralOnStructTagRefused: a literals entry on a struct field's tag is refused, even when its runs are a
// pair of the map; a tag names a JSON, XML or grammar key, never an object (FIX-ROUND F-OTHERS).
func TestRenamedLiteralOnStructTagRefused(t *testing.T) {
	t.Parallel()
	m := structTagMap()
	m.literals = []literalEdit{
		{file: "p/a.go", line: 4, from: `json:"shapes"`, to: `json:"forms"`},
		{file: "p/a.go", line: 7, from: `"shapes"`, to: `"forms"`},
	}
	wantMapVerdict(t, m, structTagSide("Shapes", `json:"shapes"`, "shapes", `"shapes"`),
		structTagSide("Forms", `json:"forms"`, "forms", `"forms"`), 2,
		"literals[0]: p/a.go:4 is a struct tag; a rename never edits one")
}

// TestRenamedLiteralBesideStructTagEqual: the same file's ordinary string literal on another line, naming the renamed
// variable, still proves equal while the tag stays as it was.
func TestRenamedLiteralBesideStructTagEqual(t *testing.T) {
	t.Parallel()
	m := structTagMap()
	m.literals = []literalEdit{{file: "p/a.go", line: 7, from: `"shapes"`, to: `"forms"`}}
	wantMapVerdict(t, m, structTagSide("Shapes", `json:"shapes"`, "shapes", `"shapes"`),
		structTagSide("Forms", `json:"shapes"`, "forms", `"forms"`), 0)
}

// TestChangedMarkdownReadByCodeIsRuleT: a changed .md whose repo path the before side's code holds in a Go string
// token or a JSON string value is rule T; one named only in a Go comment, a JSON key, a rename map or the sidecar, or
// not named at all, is still read by the reviewers (FIX-ROUND F-OTHERS, break-it P-E3).
func TestChangedMarkdownReadByCodeIsRuleT(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"p/a.go": []byte("package p\n\nconst tablePath = \"docs/x/table.md\"\n"),
		"p/b.go": []byte("package p\n\n// docs/y/comment.md is the format\n" +
			"var raw = `see docs/z/raw.md`\n"),
		"gate/conf.json":                     []byte(`{"table": "read docs/z/data.md here", "docs/z/key.md": 1}`),
		renameMapDir + "TG-1.json":           []byte(`{"checked": ["docs/w/listed.md"]}`),
		"docs/sprints/s1-1c-12-renames.json": []byte(`{"rows": [{"checked": ["docs/w/sidecar.md"]}]}`),
	}
	want := map[string]changedFileKind{
		"docs/x/table.md":   changedFileRuleT,
		"docs/z/raw.md":     changedFileRuleT,
		"docs/z/data.md":    changedFileRuleT,
		"docs/y/comment.md": changedFileReadByReviewers,
		"docs/z/key.md":     changedFileReadByReviewers,
		"docs/w/listed.md":  changedFileReadByReviewers,
		"docs/w/sidecar.md": changedFileReadByReviewers,
		"docs/y/notes.md":   changedFileReadByReviewers,
		"p/a.go":            changedFileGoCompare,
	}
	var changed []string
	tracked := map[string]bool{}
	for p := range files {
		tracked[p] = true
	}
	for p := range want {
		changed = append(changed, p)
		tracked[p] = true
	}
	before := side{files: files, changed: changed, tracked: tracked}
	after := side{files: map[string][]byte{}, changed: changed, tracked: tracked}
	got := changedFileRules(changed, &renameMap{}, "", before, after)
	for _, p := range slices.Sorted(maps.Keys(want)) {
		if got[p] != want[p] {
			t.Errorf("changedFileRules: %s is kind %d, want %d", p, got[p], want[p])
		}
	}
}

// TestChangedMarkdownReadByCodeThroughAnEscape: a string that spells docs/x/table.md with an escape holds the path; a
// raw string, a docstring and a comment spelling the same characters do not (FIX-ROUND F-OTHERS: the code reads the
// decoded value). A \N{NAME} escape of Python stands for any one character (FIX-ROUND D-MD).
func TestChangedMarkdownReadByCodeThroughAnEscape(t *testing.T) {
	t.Parallel()
	const table = "docs/x/table.md"
	for _, c := range []struct {
		name, source string
		want         changedFileKind
	}{
		{"p/a.go", `package p; const tablePath = "docs\x2fx/table.md"`, changedFileRuleT},
		{"p/a.go", `package p; const tablePath = "docs\057x/table\u002emd"`, changedFileRuleT},
		{"p/a.go", "package p; const tablePath = `docs\\x2fx/table.md`", changedFileReadByReviewers},
		{"p/a.go", `package p // "docs\x2fx/table.md"`, changedFileReadByReviewers},
		{"gate/r.py", `TABLE = "docs\x2fx/table.md"`, changedFileRuleT},
		{"gate/r.py", `TABLE = 'docs\u002fx/table\U0000002emd'`, changedFileRuleT},
		{"gate/r.py", `TABLE = u"docs\57x\057table.md"`, changedFileRuleT},
		{"gate/r.py", "TABLE = \"docs/x/\\\ntable.md\"", changedFileRuleT},
		{"gate/r.py", `TABLE = b"docs\x2fx/table.md"`, changedFileRuleT},
		{"gate/r.py", `TABLE = B"docs\u002fx/table.md"`, changedFileReadByReviewers},
		{"gate/r.py", `TABLE = f"{ROOT}/docs\x2fx/table.md"`, changedFileRuleT},
		{"gate/r.py", `TABLE = r"docs\x2fx/table.md"`, changedFileReadByReviewers},
		{"gate/r.py", `TABLE = Rb'docs\x2fx/table.md'`, changedFileReadByReviewers},
		{"gate/r.py", `TABLE = fR"{ROOT}/docs\x2fx/table.md"`, changedFileReadByReviewers},
		{"gate/r.py", `TABLE = "docs\\x2fx/table.md"`, changedFileReadByReviewers},
		{"gate/r.py", `TABLE = "docs\x2" "docs\q\t\x2fx/table.md"`, changedFileReadByReviewers},
		{"gate/r.py", `"""Reads docs\x2fx/table.md."""`, changedFileReadByReviewers},
		{"gate/r.py", `LIMIT = 1  # "docs\x2fx/table.md"`, changedFileReadByReviewers},
	} {
		tracked := map[string]bool{c.name: true, table: true}
		before := side{files: map[string][]byte{c.name: []byte(c.source)}, changed: []string{table}, tracked: tracked}
		after := side{files: map[string][]byte{}, changed: []string{table}, tracked: tracked}
		if got := changedFileRules([]string{table}, &renameMap{}, "", before, after)[table]; got != c.want {
			t.Errorf("changedFileRules beside %s holding %s: kind %d, want %d", c.name, c.source, got, c.want)
		}
	}
}

// TestDecodedPythonStrings: the decoded value of each string a Python source holds outside its docstrings, a raw
// string's being its text; an escape Python does not know stays as it is and a \N{NAME} reads as anyCharacter.
func TestDecodedPythonStrings(t *testing.T) {
	t.Parallel()
	source := "'''Module \\x2f.'''\n" +
		`A = "\a\b\f\n\r\t\v\\\'\"|\q|\N{SOLIDUS}|\x2|\u00e9|\xe9|\101"` + "\n" +
		`B = b'\xc3\xa9|\u002f|\101', r'\x2f', f"{A}\x2f{'x'}"  # '\x2f'` + "\n"
	want := []string{"\a\b\f\n\r\t\v\\'\"|\\q|\uffff|\\x2|\u00e9|\u00e9|A", "\u00e9|\\u002f|A", "\\x2f",
		"{A}/{'x'}"}
	if got := decodedPythonStrings([]byte(source)); !slices.Equal(got, want) {
		t.Errorf("decodedPythonStrings = %q, want %q", got, want)
	}
}

// TestJSONTexts: a JSON text's texts outside its keys, each string token as it stands and decoded, the text between
// the tokens too, whether the text is one value or not (FIX-ROUND D-MD).
func TestJSONTexts(t *testing.T) {
	t.Parallel()
	source := `{"k\"1" : "\ud83d\ude00\u002f\/|\b\f\n\r\t\"\\|\q"} x "open`
	want := []string{"{", " : ", `"\ud83d\ude00\u002f\/|\b\f\n\r\t\"\\|\q"`, "\"\U0001f600//|\b\f\n\r\t\"\\|\\q\"", "} x ",
		`"open`, `"open`, ""}
	if got := jsonTexts([]byte(source)); !slices.Equal(got, want) {
		t.Errorf("jsonTexts = %q, want %q", got, want)
	}
}

// TestChangedMarkdownReadByCodeFromTheAfterSide: an unchanged source file is read from the after side when the before
// side did not load its bytes (the two sides' unchanged files are equal).
func TestChangedMarkdownReadByCodeFromTheAfterSide(t *testing.T) {
	t.Parallel()
	changed := []string{"docs/x/table.md"}
	tracked := map[string]bool{"p/a.go": true, "docs/x/table.md": true}
	before := side{files: map[string][]byte{}, changed: changed, tracked: tracked}
	after := side{files: map[string][]byte{"p/a.go": []byte("package p\n\nconst tablePath = \"docs/x/table.md\"\n")},
		changed: changed, tracked: tracked}
	if got := changedFileRules(changed, &renameMap{}, "", before, after)["docs/x/table.md"]; got != changedFileRuleT {
		t.Errorf("changedFileRules: docs/x/table.md is kind %d, want %d (rule T)", got, changedFileRuleT)
	}
}

// TestRenamedMarkdownReadByCodeComparedEndToEnd: compareRenamed judges a changed .md that a Go string token names by
// rule T (FIX-ROUND F-MD wiring): its literal applied, line 2 still differs, so the proof exits 1.
func TestRenamedMarkdownReadByCodeComparedEndToEnd(t *testing.T) {
	t.Parallel()
	reader := "package p\n\nconst tablePath = \"docs/x/table.md\"\n"
	before, after := renamedGoPair("docs/x/table.md", "| Old | a |\n| S2-2 |\n", "| New | a |\n| S2-9 |\n",
		"p/b.go", reader, reader)
	m := goRenamesOfP("Old", "New")
	m.literals = []literalEdit{{file: "docs/x/table.md", line: 1, from: "Old", to: "New"}}
	wantMapVerdict(t, m, before, after, 1, "docs/x/table.md:2: differs from the before side with its literals applied")
}

// keyRename renames the package variable key to finding_key and puts conf/a.yaml in the scan's fixed set, so the bare
// spelling key is one the edit scope covers there (FIX-ROUND F-BOUND's shape: key is also the end of monkey).
func keyRename(literals ...literalEdit) *renameMap {
	m := goRenamesOfP("key", "finding_key")
	m.scan = []string{"conf/a.yaml"}
	m.literals = literals
	return m
}

// keySide is p/a.go declaring the variable name and the variable label holding the string label, and conf/a.yaml.
func keySide(name, label, yaml string) []string {
	return []string{"p/a.go", "package p\n\nvar " + name + " = 1\n\nvar label = \"" + label + "\"\n", "conf/a.yaml", yaml}
}

// TestRenamedLiteralInsideLongerWordRefused: a literals entry never edits a part of a longer word of a rule-T file
// (FIX-ROUND F-BOUND: monkey became monfinding_key and the proof exited 0).
func TestRenamedLiteralInsideLongerWordRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, keyRename(literalEdit{file: "conf/a.yaml", line: 1, from: "key", to: "finding_key"}),
		keySide("key", "a", "monkey: x\n"), keySide("finding_key", "a", "monfinding_key: x\n"), 2,
		`literals[0]: "key" at conf/a.yaml:1 is part of a longer word`)
}

// TestRenamedGoLiteralInsideLongerWordRefused: the same in a Go string literal, where the whole decoded string's token
// rule already refuses the edit; the locator now refuses it first, with the one wording both proofs give.
func TestRenamedGoLiteralInsideLongerWordRefused(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, keyRename(literalEdit{file: "p/a.go", from: "key", to: "finding_key", line: 5}),
		keySide("key", "monkey", "x: 1\n"), keySide("finding_key", "monfinding_key", "x: 1\n"), 2,
		`literals[0]: "key" at p/a.go:5 is part of a longer word`)
}

// TestRenamedLiteralWholeWordEqual: the same renames on a whole word still prove equal, beside a longer word on the
// same line that keeps its spelling.
func TestRenamedLiteralWholeWordEqual(t *testing.T) {
	t.Parallel()
	wantMapVerdict(t, keyRename(literalEdit{file: "conf/a.yaml", line: 1, from: "key", to: "finding_key"}),
		keySide("key", "a", "monkey: key\n"), keySide("finding_key", "a", "monkey: finding_key\n"), 0)
	wantMapVerdict(t, keyRename(literalEdit{file: "p/a.go", line: 5, from: "key", to: "finding_key"}),
		keySide("key", "monkey key", "x: 1\n"), keySide("finding_key", "monkey finding_key", "x: 1\n"), 0)
}

// TestLocateLiteralWholeWords: an occurrence counts only when neither of its ends splits a run of identifier bytes
// (ASCII letters, digits, _ and any byte >= 0x80).
func TestLocateLiteralWholeWords(t *testing.T) {
	t.Parallel()
	const longer = `literals[3]: "key" at c.yaml is part of a longer word`
	const longerAt1 = `literals[3]: "key" at c.yaml:1 is part of a longer word`
	for _, c := range []struct {
		body, from string
		line       int
		offset     int
		refusal    string
	}{
		{"monkey: x\n", "key", 0, 0, longer},
		{"monkey: x\n", "key", 1, 0, longerAt1},
		{"keys: x\n", "key", 0, 0, longer},
		{"key2: x\n", "key", 0, 0, longer},
		{"_key: x\n", "key", 0, 0, longer},
		{"\u00e9key: x\n", "key", 0, 0, longer},
		{"key\u00e9: x\n", "key", 0, 0, longer},
		{"monkey keys\n", "key", 0, 0, longer},
		{"monkey: x\nkey: y\n", "key", 1, 0, longerAt1},
		{"monkey: x\n", "key:", 0, 0, `literals[3]: "key:" at c.yaml is part of a longer word`},
		{"other: x\n", "key", 0, 0, `literals[3]: "key" not found in c.yaml`},
		{"key: key\n", "key", 1, 0, `literals[3]: "key" occurs 2 times at c.yaml:1`},
		{"key: x\n", "key", 0, 0, ""},
		{"x: key", "key", 0, 3, ""},
		{"a: \"key\"\n", `"key"`, 0, 3, ""},
		{"a: \"key\"\n", "key", 0, 4, ""},
		{"a.key.b\n", "key", 0, 2, ""},
		{"a/key/b\n", "key", 0, 2, ""},
		{"a-key-b\n", "key", 0, 2, ""},
		{"mon-key\n", "-key", 0, 3, ""},
		{"monkey: key\n", "key", 0, 8, ""},
		{"key: monkey\n", "key", 1, 0, ""},
	} {
		offset, refusal := locateLiteral(3, literalEdit{file: "c.yaml", line: c.line, from: c.from}, []byte(c.body))
		if offset != c.offset || refusal != c.refusal {
			t.Errorf("locateLiteral(%q, line %d) in %q = %d, %q; want %d, %q", c.from, c.line, c.body, offset, refusal,
				c.offset, c.refusal)
		}
	}
}
