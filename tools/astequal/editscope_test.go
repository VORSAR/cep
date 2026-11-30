package main

import (
	"go/token"
	"slices"
	"testing"
)

// editScopeWorld is one rename for the edit-scope check: the before side's Go files (path, source pairs,
// type-checked), its other files and the map's JSON.
type editScopeWorld struct {
	goBefore    []string
	otherBefore map[string]string
	mapJSON     string
}

// expectEditScope builds the needles and the fixed set as scanAfterSide does and compares editScopeRefusals' lines
// with the hand-written want.
func expectEditScope(t *testing.T, w editScopeWorld, want []string) {
	t.Helper()
	fset := token.NewFileSet()
	s := module(t, fset, w.goBefore...)
	bc, err := checkSide(s, fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	m, err := loadMap("editscope.json", []byte(w.mapJSON))
	if err != nil {
		t.Fatalf("loadMap: %v", err)
	}
	targets, resolveRefused := bc.resolveTargets(m)
	if len(resolveRefused) > 0 {
		t.Fatalf("resolve: %q", resolveRefused)
	}
	for name, body := range w.otherBefore {
		s.files[name] = []byte(body)
	}
	needles, _ := leftoverNeedles(bc, s, m, targets, nil)
	fixedSet := scanFixedSet(bc, s, m, targets)
	if got := editScopeRefusals(m, targets, s, needles, fixedSet); !slices.Equal(got, want) {
		t.Errorf("editScopeRefusals: got %q, want %q", got, want)
	}
}

const (
	// tableDecl declares p.table, the renamed object; otherTable declares another table, so the spelling is scoped.
	tableDecl  = "package p\n\nfunc table() int { return 1 }\n"
	otherTable = "package q\n\nvar table = 2\n"
	// grammarFile spells the bare table in a string on line 5, outside p's fixed set (it never references p.table).
	grammarFile = otherTable + "\nconst keyword = \"kw 'table'\"\n"
	// tableLiteral is a literals entry editing the grammar keyword, appended to the map.
	tableLiteral = `"literals": [{"file": "q/q.go", "line": 5, "from": "'table'", "to": "'isComposite'"}]`
	// importLawEdit edits an import law's value naming the old spelling.
	importRules   = "tools/importcheck/rules.json"
	importLaw     = "{\n  \"imports\": {\n    \"internal/runtime\": [\"internal/table\"]\n  }\n}\n"
	importLawEdit = `"edits": [{"file": "` + importRules + `", "pointer": "/imports/internal~1runtime/0", ` +
		`"from": "internal/table", "to": "internal/isComposite"}]`
)

func TestEditScopeLiteralOutsideFixedSetRefused(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore: []string{"p/p.go", tableDecl, "q/q.go", grammarFile},
		mapJSON:  renameMapJSON("p", "table", "isComposite", tableLiteral),
	}
	expectEditScope(t, w, []string{`literals[0]: q/q.go:5: "table" → "isComposite" is outside the leftover scan ` +
		`of table (not qualified, not distinctive, q/q.go not in its fixed set)`})
}

func TestEditScopeLawEditOutsideFixedSetRefused(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore:    []string{"p/p.go", tableDecl, "q/q.go", otherTable},
		otherBefore: map[string]string{importRules: importLaw},
		mapJSON:     renameMapJSON("p", "table", "isComposite", importLawEdit),
	}
	expectEditScope(t, w, []string{`edits[0]: tools/importcheck/rules.json /imports/internal~1runtime/0: "table" → ` +
		`"isComposite" is outside the leftover scan of table (not qualified, not distinctive, ` +
		`tools/importcheck/rules.json not in its fixed set)`})
}

func TestEditScopeLiteralInReferencingFileEqual(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore: []string{"p/p.go", tableDecl + "\nconst keyword = \"kw 'table'\"\n", "q/q.go", otherTable},
		mapJSON: renameMapJSON("p", "table", "isComposite",
			`"literals": [{"file": "p/p.go", "line": 5, "from": "'table'", "to": "'isComposite'"}]`),
	}
	expectEditScope(t, w, nil)
}

func TestEditScopeLiteralOfDistinctiveSpellingEqual(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore: []string{"p/p.go", tableDecl, "q/q.go", "package q\n\n\n\nconst keyword = \"kw 'table'\"\n"},
		mapJSON:  renameMapJSON("p", "table", "isComposite", tableLiteral),
	}
	expectEditScope(t, w, nil)
}

func TestEditScopeQualifiedLiteralEqual(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore: []string{"p/p.go", tableDecl, "q/q.go", otherTable + "\nconst keyword = \"see p.table\"\n"},
		mapJSON: renameMapJSON("p", "table", "isComposite",
			`"literals": [{"file": "q/q.go", "line": 5, "from": "p.table", "to": "p.isComposite"}]`),
	}
	expectEditScope(t, w, nil)
}

func TestEditScopeLawEditInScanListEqual(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore:    []string{"p/p.go", tableDecl, "q/q.go", otherTable},
		otherBefore: map[string]string{importRules: importLaw},
		mapJSON:     renameMapJSON("p", "table", "isComposite", importLawEdit, `"scan": ["`+importRules+`"]`),
	}
	expectEditScope(t, w, nil)
}

func TestEditScopeNetEditOutsideFixedSetRefused(t *testing.T) {
	t.Parallel()
	const netEdit = `"edits": [{"file": "gate/nets.json", "net": "N1", "field": "find", "from": "table", ` +
		`"to": "isComposite"}]`
	w := editScopeWorld{
		goBefore: []string{"p/p.go", tableDecl, "q/q.go", otherTable},
		otherBefore: map[string]string{
			netsFile: `{"nets": [{"id": "N1", "file": "q/q.go", "find": "table", "replace": "x"}]}` + "\n",
		},
		mapJSON: renameMapJSON("p", "table", "isComposite", netEdit),
	}
	expectEditScope(t, w, []string{`edits[0]: gate/nets.json N1 find: "table" → "isComposite" is outside the ` +
		`leftover scan of table (not qualified, not distinctive, gate/nets.json not in its fixed set)`})
	w.otherBefore[netsFile] = `{"nets": [{"id": "N1", "file": "p/p.go", "find": "table", "replace": "x"}]}` + "\n"
	expectEditScope(t, w, nil)
}

// movedPathRefusal is the refusal of a renamed run a files or packages move pairs but no old path form of it covers.
func movedPathRefusal(old, renamed, move string) []string {
	return []string{`literals[0]: q/q.go:5: "` + old + `" → "` + renamed + `" is outside the leftover scan of the ` +
		move + ` (not inside an old path form that the edit turns into the move's new form)`}
}

// TestEditScopeMovedPathRuns holds a literal in q/q.go (outside every fixed set) whose renamed run a files or packages
// move pairs: covered inside an old path form the edit turns into the new one (F-SCOPE-PATHS), refused elsewhere.
func TestEditScopeMovedPathRuns(t *testing.T) {
	t.Parallel()
	const (
		packagesMove = `"packages": [{"from": "io", "to": "cepio"}]`
		filesMove    = `"files": [{"from": "a/old.go", "to": "a/new.go"}]`
	)
	cases := []struct {
		name, moves, literal, from, to string
		want                           []string
	}{
		{"module path form", packagesMove, `example.com/m/io/inmemory`,
			`example.com/m/io/inmemory`, `example.com/m/cepio/inmemory`, nil},
		{"package path form", packagesMove, `io/inmemory`, `io/inmemory`, `cepio/inmemory`, nil},
		{"moved file path", filesMove, `a/old.go`, `a/old.go`, `a/new.go`, nil},
		{"bare package element", packagesMove, `io`, `\"io\"`, `\"cepio\"`,
			movedPathRefusal("io", "cepio", "packages move io → cepio")},
		{"package element in words", packagesMove, `x io y`, `x io y`, `x cepio y`,
			movedPathRefusal("io", "cepio", "packages move io → cepio")},
		{"moved file path renamed elsewhere", filesMove, `a/old.go`, `a/old.go`, `a/new.py`,
			movedPathRefusal("old", "new", "files move a/old.go → a/new.go")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			literal := `"literals": [{"file": "q/q.go", "line": 5, "from": "` + c.from + `", "to": "` + c.to + `"}]`
			w := editScopeWorld{
				goBefore: []string{"p/p.go", tableDecl, "q/q.go", otherTable + "\nconst path = \"" + c.literal + "\"\n"},
				mapJSON:  renameMapJSON("p", "table", "isComposite", c.moves, literal),
			}
			expectEditScope(t, w, c.want)
		})
	}
}

// TestEditScopeMovedFileLawEditEqual edits a JSON law file's value naming a moved file's old path to its new path.
func TestEditScopeMovedFileLawEditEqual(t *testing.T) {
	t.Parallel()
	w := editScopeWorld{
		goBefore:    []string{"p/p.go", tableDecl, "q/q.go", otherTable},
		otherBefore: map[string]string{importRules: "{\n  \"imports\": {\n    \"internal/runtime\": [\"a/old.go\"]\n  }\n}\n"},
		mapJSON: renameMapJSON("p", "table", "isComposite", `"files": [{"from": "a/old.go", "to": "a/new.go"}]`,
			`"edits": [{"file": "`+importRules+`", "pointer": "/imports/internal~1runtime/0", "from": "a/old.go", `+
				`"to": "a/new.go"}]`),
	}
	expectEditScope(t, w, nil)
}
