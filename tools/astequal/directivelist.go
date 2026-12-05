package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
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
	for _, group := range file.Comments {
		for _, c := range group.List {
			switch text := strings.TrimRight(c.Text, " \t"); {
			case isGeneratedMarker(c.Text):
				list = append(list, c.Text)
			case strings.HasPrefix(c.Text, "/*"):
				list = append(list, blockDirectives(c, file.Package)...)
			case isDirectiveComment(text):
				list = append(list, text)
			}
		}
	}
	return list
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
