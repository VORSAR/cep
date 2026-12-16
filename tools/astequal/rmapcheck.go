package main

import (
	"cmp"
	"fmt"
	"go/token"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// nothingToRenameRefusal is rule 5: something to prove. Schema 2 also proves reshapes, moves, merges, removals and
// body changes, a string-only commit (literals alone) and a re-anchor (gate/nets.json edits alone).
func nothingToRenameRefusal(m *renameMap) string {
	n := len(m.goNames) + len(m.pyNames) + len(m.files) + len(m.packages)
	if m.schema == 2 {
		n += len(m.reshapes) + len(m.moves) + len(m.merges) + len(m.removed) + len(m.changed) + len(m.literals)
		if m.isReanchor() {
			n++
		}
	}
	if n == 0 {
		return "nothing to rename"
	}
	return ""
}

// languageRefusal is rule 6: one language per map, then each moves entry's sides in one language, then each files
// entry a .go or .py file.
func languageRefusal(m *renameMap) string {
	if isGo, isPy := m.languages(); isGo && isPy {
		return "a map renames in one language; split the commit"
	}
	for i, mv := range m.moves {
		if !mv.isGoMove() && !mv.isPyMove() {
			return fmt.Sprintf("moves[%d]: from and to must both be Go directories or both Python modules", i)
		}
	}
	for i, f := range m.files {
		if !strings.HasSuffix(f.from, ".go") && !strings.HasSuffix(f.from, ".py") {
			return fmt.Sprintf("files[%d]: only .go and .py files are renamed", i)
		}
	}
	return ""
}

// languages reports whether the map renames Go and whether it renames Python: a files entry's language is its from
// path's, a moves entry's its sides', a test id's its prefix.
func (m *renameMap) languages() (isGo, isPy bool) {
	isGo = len(m.goNames)+len(m.packages)+len(m.reshapes)+len(m.merges) > 0 ||
		slices.ContainsFunc(m.files, func(f pathMove) bool { return strings.HasSuffix(f.from, ".go") }) ||
		slices.ContainsFunc(m.moves, testMove.isGoMove)
	isPy = len(m.pyNames) > 0 ||
		slices.ContainsFunc(m.files, func(f pathMove) bool { return strings.HasSuffix(f.from, ".py") }) ||
		slices.ContainsFunc(m.moves, testMove.isPyMove)
	for _, id := range m.testIDs() {
		isGo = isGo || strings.HasPrefix(id, "go:")
		isPy = isPy || strings.HasPrefix(id, "py:")
	}
	return isGo, isPy
}

// identifiersRefusal is rule 7.
func identifiersRefusal(m *renameMap) string {
	for i, e := range m.goNames {
		if msg := namesRefusal(e.path, e.to, isGoIdentifier); msg != "" {
			return fmt.Sprintf("go[%d]: %s", i, msg)
		}
	}
	for i, e := range m.pyNames {
		if msg := namesRefusal(e.path, e.to, isPyIdentifier); msg != "" {
			return fmt.Sprintf("py[%d]: %s", i, msg)
		}
	}
	return ""
}

func namesRefusal(p objectPath, to string, isIdent func(string) bool) string {
	if s, bad := firstNonIdentifier(p.scope, isIdent); bad {
		return fmt.Sprintf("%q is not an identifier", s)
	}
	if p.hasLocal {
		if !isIdent(p.local) {
			return fmt.Sprintf("%q is not an identifier", p.local)
		}
		if p.ordinal < 0 {
			return fmt.Sprintf("@%s is not a declaration ordinal", p.ordinalText)
		}
		if s, bad := firstNonIdentifier(p.member, isIdent); bad {
			return fmt.Sprintf("%q is not an identifier", s)
		}
	}
	if strings.Contains(to, ".") {
		return fmt.Sprintf("to renames one element; %q is dotted", to)
	}
	if !isIdent(to) {
		return fmt.Sprintf("%q is not an identifier", to)
	}
	return ""
}

func firstNonIdentifier(elems []string, isIdent func(string) bool) (string, bool) {
	for _, s := range elems {
		if !isIdent(s) {
			return s, true
		}
	}
	return "", false
}

func isGoIdentifier(s string) bool { return s != "_" && token.IsIdentifier(s) }

// isPyIdentifier approximates Python's str.isidentifier() and not keyword.iskeyword(): Go's identifier syntax
// (Go's keywords are Python identifiers) minus Python 3.15's keyword.kwlist. The two differ only on non-ASCII
// identifiers.
func isPyIdentifier(s string) bool {
	return s != "_" && (token.IsIdentifier(s) || token.IsKeyword(s)) && !isPyKeyword(s)
}

func isPyKeyword(s string) bool {
	switch s {
	case "False", "None", "True", "and", "as", "assert", "async", "await", "break", "class", "continue", "def",
		"del", "elif", "else", "except", "finally", "for", "from", "global", "if", "import", "in", "is", "lambda",
		"nonlocal", "not", "or", "pass", "raise", "return", "try", "while", "with", "yield":
		return true
	}
	return false
}

// noOpRefusal is rule 8.
func noOpRefusal(m *renameMap) string {
	for i, e := range m.goNames {
		if e.to == e.path.lastName() {
			return fmt.Sprintf("go[%d]: %q renames nothing", i, e.to)
		}
	}
	for i, e := range m.pyNames {
		if e.to == e.path.lastName() {
			return fmt.Sprintf("py[%d]: %q renames nothing", i, e.to)
		}
	}
	return ""
}

// renameKey is one entry's (owner, object, to) for rule 9.
type renameKey struct{ owner, object, to string }

// oneToOneRefusal is rule 9.
func oneToOneRefusal(m *renameMap) string {
	goKeys := make([]renameKey, 0, len(m.goNames))
	for _, e := range m.goNames {
		goKeys = append(goKeys, renameKey{e.pkg, e.object, e.to})
	}
	pyKeys := make([]renameKey, 0, len(m.pyNames))
	for _, e := range m.pyNames {
		pyKeys = append(pyKeys, renameKey{e.module, e.object, e.to})
	}
	return cmp.Or(listOneToOneRefusal("go", goKeys), listOneToOneRefusal("py", pyKeys))
}

func listOneToOneRefusal(list string, keys []renameKey) string {
	objects := map[[2]string]bool{}
	targets := map[renameKey]bool{}
	for i, k := range keys {
		if objects[[2]string{k.owner, k.object}] {
			return fmt.Sprintf("%s[%d]: %s is mapped twice", list, i, k.object)
		}
		parent := parentOf(k.object)
		if targets[renameKey{k.owner, parent, k.to}] {
			onto := k.to
			if parent != "" {
				onto = parent + "." + k.to
			}
			return fmt.Sprintf("%s[%d]: two objects map onto %s", list, i, onto)
		}
		objects[[2]string{k.owner, k.object}] = true
		targets[renameKey{k.owner, parent, k.to}] = true
	}
	return ""
}

// parentOf is the object without its last element: row.put#what → row.put, drain#n@2 → drain, a → "".
func parentOf(object string) string {
	i := strings.LastIndexAny(object, ".#")
	if i < 0 {
		return ""
	}
	return object[:i]
}

// exportednessRefusal is rule 10 (Go only; a #local is skipped).
func exportednessRefusal(m *renameMap) string {
	for i, e := range m.goNames {
		if msg := exportednessRefusalFor(e); msg != "" {
			return fmt.Sprintf("go[%d]: %s", i, msg)
		}
	}
	return ""
}

func exportednessRefusalFor(e goRename) string {
	if e.path.hasLocal {
		return ""
	}
	oldExported, toExported := isExported(e.path.lastName()), isExported(e.to)
	switch {
	case !e.unexport && oldExported && !toExported:
		return fmt.Sprintf("%s → %s unexports; flag it \"unexport\": true", e.object, e.to)
	case e.unexport && (!oldExported || toExported):
		return fmt.Sprintf("unexport set, but %s → %s does not unexport", e.object, e.to)
	case !oldExported && toExported:
		return fmt.Sprintf("%s → %s exports a name; a rename never adds to the API", e.object, e.to)
	}
	return ""
}

func isExported(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

// isCleanPath reports whether p is repo-relative and /-separated with no empty, . or .. element.
func isCleanPath(p string) bool {
	for elem := range strings.SplitSeq(p, "/") {
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
	}
	return true
}

func notCleanRefusal(at, p string) string {
	return fmt.Sprintf("%s: %q is not a clean repo-relative path", at, p)
}

// pathsRefusal is rule 11.
func pathsRefusal(m *renameMap) string {
	return cmp.Or(filesRefusal(m.files), splitNamesRefusal(m.reshapes), packagesRefusal(m.packages), filePathsRefusal(m),
		checkedRefusal(m.checked, m.schema), scanRefusal(m.scan), keptRefusal(m.kept))
}

func filesRefusal(files []pathMove) string {
	for i, f := range files {
		at := fmt.Sprintf("files[%d]", i)
		switch {
		case !isCleanPath(f.from):
			return notCleanRefusal(at, f.from)
		case !isCleanPath(f.to):
			return notCleanRefusal(at, f.to)
		case f.from == f.to:
			return at + ": from and to are the same"
		case path.Ext(f.from) != path.Ext(f.to):
			return at + ": from and to differ in extension"
		case path.Ext(f.from) == ".go" && path.Dir(f.from) != path.Dir(f.to):
			return at + ": a Go file moves only within its directory"
		case path.Ext(f.from) == ".go" && fileBuildOf(f.from) != fileBuildOf(f.to):
			return at + ": " + fileBuildRefusal(f.from, f.to)
		}
	}
	return ""
}

func packagesRefusal(packages []pathMove) string {
	for i, p := range packages {
		at := fmt.Sprintf("packages[%d]", i)
		switch {
		case !isCleanPath(p.from):
			return notCleanRefusal(at, p.from)
		case !isCleanPath(p.to):
			return notCleanRefusal(at, p.to)
		case p.from == p.to:
			return at + ": from and to are the same"
		case strings.HasPrefix(p.to, p.from+"/") || strings.HasPrefix(p.from, p.to+"/"):
			return at + ": from and to are nested"
		}
	}
	return ""
}

// filePathsRefusal refuses an unclean literals[].file, or text[].file before '#'.
func filePathsRefusal(m *renameMap) string {
	for i, l := range m.literals {
		if !isCleanPath(l.file) {
			return notCleanRefusal(fmt.Sprintf("literals[%d]", i), l.file)
		}
	}
	for i, t := range m.text {
		if file, _, _ := strings.Cut(t.file, "#"); !isCleanPath(file) {
			return notCleanRefusal(fmt.Sprintf("text[%d]", i), file)
		}
	}
	return ""
}

// checkedRefusal is rule 11's checked part: a schema-2 map's checked path is in the history set; a schema-1 map's is
// a .md file or under docs/sprints/ or docs/reviews/.
func checkedRefusal(checked []string, schema int) string {
	seen := map[string]bool{}
	for i, p := range checked {
		at := fmt.Sprintf("checked[%d]", i)
		history := isHistoryPath(p)
		if schema == 1 {
			history = strings.HasSuffix(p, ".md") || strings.HasPrefix(p, "docs/sprints/") ||
				strings.HasPrefix(p, "docs/reviews/")
		}
		switch {
		case !isCleanPath(p):
			return notCleanRefusal(at, p)
		case seen[p]:
			return fmt.Sprintf("checked: %q listed twice", p)
		case !history:
			return fmt.Sprintf("%s: %s is live; fix the leftover or keep it", at, p)
		}
		seen[p] = true
	}
	return ""
}

func scanRefusal(scan []string) string {
	seen := map[string]bool{}
	for i, p := range scan {
		if !isCleanPath(p) {
			return notCleanRefusal(fmt.Sprintf("scan[%d]", i), p)
		}
		if seen[p] {
			return fmt.Sprintf("scan: %q listed twice", p)
		}
		seen[p] = true
	}
	return ""
}

// keptFields are the gate/nets.json fields a kept entry may name.
var keptFields = []string{"find", "replace", "patch", "guards", "test", "subtest", "py", "file", "pkg"}

func keptRefusal(kept []keptString) string {
	seen := map[keptString]bool{}
	for i, k := range kept {
		at := fmt.Sprintf("kept[%d]", i)
		nets := k.file == netsFile
		switch {
		case !nets && k.line < 1:
			return at + ": line must be a positive integer"
		case k.index < 0:
			return at + ": index must be a non-negative integer"
		case !nets && k.text == "":
			return at + ": text must be non-empty"
		case nets && !slices.Contains(keptFields, k.field):
			return fmt.Sprintf("%s: field %s is not a nets.json field", at, k.field)
		case seen[k]:
			return at + ": listed twice"
		}
		seen[k] = true
	}
	return ""
}

// literalsRefusal is rule 12's literals part.
func literalsRefusal(m *renameMap) string {
	type literalKey struct {
		file string
		line int
		from string
	}
	seen := map[literalKey]bool{}
	for i, l := range m.literals {
		at := fmt.Sprintf("literals[%d]", i)
		key := literalKey{l.file, l.line, l.from}
		switch {
		case l.from == l.to:
			return at + ": from and to are the same"
		case l.from == "" || l.to == "":
			return at + ": from and to must be non-empty"
		case l.line < 0:
			return at + ": line must be a positive integer"
		case seen[key]:
			return at + ": listed twice"
		}
		seen[key] = true
	}
	return ""
}

// lawFiles are the law and data files an edits entry may name.
var lawFiles = []string{netsFile, "gate/law.json", "gate/registry.json", "tools/importcheck/rules.json"}

// editableFields are the gate/nets.json fields a rename may edit.
var editableFields = []string{"find", "replace", "patch", "file", "pkg", "guards"}

// v2EditableFields are the gate/nets.json fields a schema-2 re-anchor map may edit: editableFields, and a net's test
// id fields.
var v2EditableFields = []string{"find", "replace", "patch", "file", "pkg", "guards", "test", "subtest", "py"}

// floorFiles are the files an integer (min_wants) edit may name.
var floorFiles = []string{"gate/registry.json", "gate/law.json"}

// editsRefusal is rule 12's edits part; schema 2 adds integer min_wants edits and confines gate/nets.json edits to a
// re-anchor map.
func editsRefusal(m *renameMap) string {
	for i, e := range m.edits {
		msg := editRefusal(e, editableFields)
		if m.schema == 2 {
			msg = v2EditRefusal(e, m.isReanchor())
		}
		if msg != "" {
			return fmt.Sprintf("edits[%d]: %s", i, msg)
		}
	}
	return ""
}

// v2EditRefusal is one schema-2 edit's refusal. An integer edit: the min_wants form (a registry or law pointer
// ending min_wants), the edit's target, no line, then from = to. A string edit: the target (a nets.json edit may also
// re-anchor test, subtest and py), a nets.json edit in a re-anchor map only, an empty from or to only on subtest
// (adding or dropping the field), then from = to and the line.
func v2EditRefusal(e lawEdit, reanchor bool) string {
	if e.isInt {
		return integerEditRefusal(e)
	}
	if msg := editTargetRefusal(e, v2EditableFields); msg != "" {
		return msg
	}
	if e.file == netsFile && !reanchor {
		return netsFile + " is edited only in the coordinator's re-anchor map"
	}
	if e.file == netsFile && (e.from == "" || e.to == "") && e.field != "subtest" {
		return "only subtest is added or dropped by an empty from or to"
	}
	return editRefusal(e, v2EditableFields)
}

// integerEditRefusal is v2EditRefusal for an integer edit.
func integerEditRefusal(e lawEdit) string {
	_, last, _ := strings.CutLast(e.pointer, "/")
	switch {
	case !slices.Contains(floorFiles, e.file) || !e.hasPointer || last != "min_wants":
		return "an integer edit changes a min_wants"
	case editTargetRefusal(e, v2EditableFields) != "":
		return editTargetRefusal(e, v2EditableFields)
	case e.line != 0:
		return "an integer edit has no line"
	case e.fromInt == e.toInt:
		return "from and to are the same"
	}
	return ""
}

func (e lawEdit) namesNetField() bool { return e.hasNet && e.hasField && !e.hasPointer }

func (e lawEdit) namesPointer() bool { return e.hasPointer && !e.hasNet && !e.hasField }

// editTargetRefusal is the refusal of an edit's file and of the keys that locate the edited string in it; fields are
// the gate/nets.json fields the map may edit.
func editTargetRefusal(e lawEdit, fields []string) string {
	nets := e.file == netsFile
	switch {
	case !slices.Contains(lawFiles, e.file):
		return e.file + " is not a law or data file"
	case nets && !e.namesNetField():
		return "a nets.json edit names net and field"
	case !nets && !e.namesPointer():
		return e.file + " edits name a pointer"
	case nets && !slices.Contains(fields, e.field):
		return fmt.Sprintf("field %s is not editable in a rename", e.field)
	}
	return ""
}

func editRefusal(e lawEdit, fields []string) string {
	if msg := editTargetRefusal(e, fields); msg != "" {
		return msg
	}
	switch {
	case e.from == e.to:
		return "from and to are the same"
	case e.line < 0:
		return "line must be a positive integer"
	}
	return ""
}

// textRefusal is rule 13.
func textRefusal(m *renameMap) string {
	for i, t := range m.text {
		at := fmt.Sprintf("text[%d]", i)
		switch {
		case t.test == "":
			return at + ": test must be non-empty"
		case t.why == "":
			return at + ": why must be non-empty"
		case strings.Contains(t.file, "#"):
			return at + ": a net is never exempt; list its edits"
		case strings.HasSuffix(t.file, ".py") || strings.HasPrefix(t.file, "gate/"):
			return fmt.Sprintf("%s: %s is Python-owned; no Python test regenerates a file", at, t.file)
		}
	}
	return ""
}
