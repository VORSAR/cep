package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// directivePrefixes are the comment starts the suppression grammar, the linters, the compiler or cgo read, matched
// right after "//" (and the first group also after "// "); a comment starting with one is a directive comment.
var directivePrefixes = []string{
	"nolint", "revive:", "nosec", "#nosec", "gosec:", "gocyclo:", "line ", "export ", "go:build",
}

// spacedDirectivePrefixes are the directive starts also read after "// ": the linters' and the old build line's.
var spacedDirectivePrefixes = []string{"nolint", "revive:", "nosec", "#nosec", "gosec:", "gocyclo:", "+build"}

// directiveComments lists a Go file's directive comments in source order: those starting with a directivePrefixes
// entry, "// +build" lines, the block form of the compiler's line directive (/*line …*/) and the generated-file
// marker, which change what a linter, the compiler or cgo does though go/ast reads them as comments. Each is its text
// with trailing spaces trimmed, except the marker, which go reads only with its exact suffix, so a trailing space
// that turns it off changes the list.
func directiveComments(file *ast.File) []string {
	var list []string
	for _, d := range fileDirectiveComments(file) {
		list = append(list, d.text)
	}
	return list
}

// directiveAt is one directive comment of a file: its text as directiveComments lists it, where its comment starts,
// and whether it belongs to the file rather than to a declaration (a build line or the generated-file marker).
type directiveAt struct {
	text      string
	pos       token.Pos
	fileLevel bool
}

// fileDirectiveComments are a Go file's directive comments (directiveComments) with where each is.
func fileDirectiveComments(file *ast.File) []directiveAt {
	var list []directiveAt
	for _, group := range file.Comments {
		for _, c := range group.List {
			switch text := strings.TrimRight(c.Text, " \t"); {
			case isGeneratedMarker(c.Text):
				list = append(list, directiveAt{text: c.Text, pos: c.Pos(), fileLevel: true})
			case strings.HasPrefix(c.Text, "/*"):
				for _, d := range blockDirectives(c, file.Package) {
					list = append(list, directiveAt{text: d, pos: c.Pos(), fileLevel: isGeneratedMarker(d)})
				}
			case isDirectiveComment(text):
				list = append(list, directiveAt{text: text, pos: c.Pos(), fileLevel: isBuildLine(text)})
			}
		}
	}
	return list
}

// isBuildLine reports a build constraint line, which belongs to its file.
func isBuildLine(text string) bool {
	return strings.HasPrefix(text, "//go:build") || strings.HasPrefix(text, "// +build")
}

// blockDirectives are the directives of a block comment: the whole comment when it is a line directive (/*line …*/),
// else, before the package clause at pkg, each of its lines that is the generated-file marker (go/ast.IsGenerated
// reads a block comment's lines too).
func blockDirectives(c *ast.Comment, pkg token.Pos) []string {
	if strings.HasPrefix(c.Text, "/*line ") {
		return []string{c.Text}
	}
	var markers []string
	if c.Pos() < pkg {
		for line := range strings.SplitSeq(c.Text, "\n") {
			if isGeneratedMarker(line) {
				markers = append(markers, line)
			}
		}
	}
	return markers
}

// isGeneratedMarker reports whether text is Go's generated-file marker line: "// Code generated " then " DO NOT
// EDIT." ending it exactly (gate/runner/suppressions.py's GENERATED).
func isGeneratedMarker(text string) bool {
	return strings.HasPrefix(text, "// Code generated ") && strings.HasSuffix(text, " DO NOT EDIT.")
}

// isDirectiveComment reports whether a line comment's text, trailing spaces trimmed, starts with a directive prefix
// (directiveComments).
func isDirectiveComment(text string) bool {
	rest, isLine := strings.CutPrefix(text, "//")
	if !isLine {
		return false
	}
	hasPrefix := func(prefixes []string, s string) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(s, p) })
	}
	spaced, isSpaced := strings.CutPrefix(rest, " ")
	return hasPrefix(directivePrefixes, rest) || isSpaced && hasPrefix(spacedDirectivePrefixes, spaced)
}

// directiveListDiffers returns one line per file whose directive comments differ between the sides, in file order; a
// file on one side only is compared with an empty list.
func directiveListDiffers(before, after map[string]*ast.File) []string {
	names := slices.AppendSeq(slices.Collect(maps.Keys(before)), maps.Keys(after))
	var differ []string
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		b, a := directiveListOf(before[name]), directiveListOf(after[name])
		if !slices.Equal(b, a) {
			differ = append(differ, fmt.Sprintf("%s: directive comments differ: before %s; after %s", name,
				quotedList(b), quotedList(a)))
		}
	}
	return differ
}

// reshapedDirectiveListDiffers is the directive-list compare of a rename map's changed Go files at the sides bc and ac:
// each reshapes entry's files as one (reshapedDirectiveDiffers), each line prefixed with its entry, and every other
// changed file file by file (directiveListDiffers). Without reshapes it is directiveListDiffers.
func reshapedDirectiveListDiffers(bc, ac *typeCheckedSide, changed []string, m *renameMap) []string {
	before, after := changedGoFiles(bc, changed), changedGoFiles(ac, changed)
	if len(m.reshapes) == 0 {
		return directiveListDiffers(before, after)
	}
	targets, _ := bc.resolveTargets(m) // the rename path refuses an entry that resolves to no object
	bk, ak := newSymbolicKeyer(bc, newSpellings(targets, m)), newSymbolicKeyer(ac, map[string]string{})
	var entries []string
	for i, e := range m.reshapes {
		paths := reshapeEntryPaths(e)
		for _, p := range paths {
			delete(before, p)
			delete(after, p)
		}
		entries = append(entries, labelled(fmt.Sprintf("reshapes[%d]: ", i), reshapedDirectiveDiffers(bk, ak, paths))...)
	}
	return append(directiveListDiffers(before, after), entries...)
}

// reshapeEntryPaths are the repo paths of a reshapes entry's files, sorted.
func reshapeEntryPaths(e testReshape) []string {
	var paths []string
	for _, name := range slices.Concat(e.from, e.to) {
		paths = append(paths, path.Join(e.dir, name))
	}
	return slices.Compact(slices.Sorted(slices.Values(paths)))
}

// reshapedDirectiveDiffers compares the directive comments of one entry's files (paths) by owner: a declaration
// (named as the reshape proof names it) wherever it is among the files, or a file for its build lines, its marker and
// a directive on no named declaration; one line per owner whose directives differ, in owner order. A directive that
// moves with its declaration is equal; one added, dropped, changed or moved to another declaration differs.
func reshapedDirectiveDiffers(bk, ak *symbolicKeyer, paths []string) []string {
	b, a := ownedDirectives(bk, paths), ownedDirectives(ak, paths)
	owners := slices.Concat(slices.Collect(maps.Keys(b)), slices.Collect(maps.Keys(a)))
	var differ []string
	for _, owner := range slices.Compact(slices.Sorted(slices.Values(owners))) {
		if !slices.Equal(b[owner], a[owner]) {
			differ = append(differ, fmt.Sprintf("%s: directive comments differ: before %s; after %s", owner,
				quotedList(b[owner]), quotedList(a[owner])))
		}
	}
	return differ
}

// ownedDirectives are the directive comments of the keyer's side's files among paths by owner
// (reshapedDirectiveDiffers), in file and source order.
func ownedDirectives(k *symbolicKeyer, paths []string) map[string][]string {
	owned := map[string][]string{}
	for _, p := range paths {
		f := k.side.files[p]
		if f == nil {
			continue
		}
		info := k.side.typeInfoOfFile(p)
		for _, d := range fileDirectiveComments(f) {
			owner := p
			if !d.fileLevel && info != nil {
				owner = cmp.Or(declOwner(k, f, info, d.pos), p)
			}
			owned[owner] = append(owned[owner], d.text)
		}
	}
	return owned
}

// declOwner is the reshape proof's name of the top-level declaration of f a directive at pos sits on: in its doc
// comment, inside it, or on the line it ends; "" when it sits on none or on one that names nothing (an import, an
// init function, a var _).
func declOwner(k *symbolicKeyer, f *ast.File, info *types.Info, pos token.Pos) string {
	line := k.side.fset.Position(pos).Line
	for _, decl := range f.Decls {
		start := decl.Pos()
		if doc := declDoc(decl); doc != nil {
			start = doc.Pos()
		}
		if start <= pos && pos < decl.End() || line == k.side.fset.Position(decl.End()).Line {
			var names []string
			for _, d := range namedDecls(k, decl, info) {
				names = append(names, d.name)
			}
			return strings.Join(names, ", ")
		}
	}
	return ""
}

// declDoc is a top-level declaration's doc comment; nil for none.
func declDoc(decl ast.Decl) *ast.CommentGroup {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Doc
	case *ast.GenDecl:
		return d.Doc
	}
	return nil
}

// directiveListOf is a file's directive comments; none for no file.
func directiveListOf(f *ast.File) []string {
	if f == nil {
		return nil
	}
	return directiveComments(f)
}

// quotedList prints a list of comments as [<quoted>, <quoted>…].
func quotedList(list []string) string {
	quoted := make([]string, len(list))
	for i, s := range list {
		quoted[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// parsedGoFiles parses each .go file of a side's bytes with its comments; a file that does not parse is left out, the
// compare then refusing it.
func parsedGoFiles(files map[string][]byte) map[string]*ast.File {
	parsed := map[string]*ast.File{}
	for name, body := range files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		if f, _, err := parse(name, body); err == nil {
			parsed[name] = f
		}
	}
	return parsed
}
