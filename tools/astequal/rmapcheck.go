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

// nothingToRenameRefusal is rule 5.
func nothingToRenameRefusal(m *renameMap) string {
	if len(m.goNames)+len(m.pyNames)+len(m.files)+len(m.packages) == 0 {
		return "nothing to rename"
	}
	return ""
}

// languageRefusal is rule 6; a files entry's language is its from path's.
func languageRefusal(m *renameMap) string {
	isGo := len(m.goNames) > 0 || len(m.packages) > 0
	isPy := len(m.pyNames) > 0
	for _, f := range m.files {
		isGo = isGo || strings.HasSuffix(f.from, ".go")
		isPy = isPy || strings.HasSuffix(f.from, ".py")
	}
	if isGo && isPy {
		return "a map renames in one language; split the commit"
	}
	for i, f := range m.files {
		if !strings.HasSuffix(f.from, ".go") && !strings.HasSuffix(f.from, ".py") {
			return fmt.Sprintf("files[%d]: only .go and .py files are renamed", i)
		}
	}
	return ""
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
	return cmp.Or(filesRefusal(m.files), packagesRefusal(m.packages), filePathsRefusal(m), checkedRefusal(m.checked),
		scanRefusal(m.scan), keptRefusal(m.kept))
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

func checkedRefusal(checked []string) string {
	seen := map[string]bool{}
	for i, p := range checked {
		at := fmt.Sprintf("checked[%d]", i)
		switch {
		case !isCleanPath(p):
			return notCleanRefusal(at, p)
		case seen[p]:
			return fmt.Sprintf("checked: %q listed twice", p)
		case !strings.HasSuffix(p, ".md") && !strings.HasPrefix(p, "docs/sprints/") &&
			!strings.HasPrefix(p, "docs/reviews/"):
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

// editsRefusal is rule 12's edits part.
func editsRefusal(m *renameMap) string {
	for i, e := range m.edits {
		if msg := editRefusal(e); msg != "" {
			return fmt.Sprintf("edits[%d]: %s", i, msg)
		}
	}
	return ""
}

func (e lawEdit) namesNetField() bool { return e.hasNet && e.hasField && !e.hasPointer }

func (e lawEdit) namesPointer() bool { return e.hasPointer && !e.hasNet && !e.hasField }

// editTargetRefusal is the refusal of an edit's file and of the keys that locate the edited string in it.
func editTargetRefusal(e lawEdit) string {
	nets := e.file == netsFile
	switch {
	case !slices.Contains(lawFiles, e.file):
		return e.file + " is not a law or data file"
	case nets && !e.namesNetField():
		return "a nets.json edit names net and field"
	case !nets && !e.namesPointer():
		return e.file + " edits name a pointer"
	case nets && !slices.Contains(editableFields, e.field):
		return fmt.Sprintf("field %s is not editable in a rename", e.field)
	}
	return ""
}

func editRefusal(e lawEdit) string {
	if msg := editTargetRefusal(e); msg != "" {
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
