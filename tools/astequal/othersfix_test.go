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
