package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// besideText is what decides what a package-level declaration of c means beside its own tree, one line each: the //go:
// lines the compiler reads for it. "" for a nil node.
func besideText(c *typeCheckedSide, node ast.Node) string {
	if node == nil {
		return ""
	}
	return goLines(c.files[c.fset.Position(node.Pos()).Filename], node)
}

// goLines are the //go: lines of file that belong to the declaration or spec node, in order: the compiler reads one for
// the declaration that follows it, whatever stands between, so they are those after the declaration before it, with
// those above the group of a spec, up to its own end. A build line is the file's.
func goLines(file *ast.File, node ast.Node) string {
	from := file.Name.End()
	for _, decl := range file.Decls {
		gd, isGen := decl.(*ast.GenDecl)
		switch {
		case decl == node:
			return goLinesWithin(file, from, decl.End())
		case isGen:
			if i := slices.IndexFunc(gd.Specs, func(s ast.Spec) bool { return s == node }); i >= 0 {
				start := gd.TokPos
				if i > 0 {
					start = gd.Specs[i-1].End()
				}
				return goLinesWithin(file, from, gd.TokPos) + goLinesWithin(file, start, gd.Specs[i].End())
			}
		}
		from = decl.End()
	}
	return ""
}

// goLinesWithin are the //go: lines of file between two places, a build line left out.
func goLinesWithin(file *ast.File, from, to token.Pos) string {
	_, directives := fileDirectives(file)
	var b strings.Builder
	for _, d := range directives {
		if from <= d.Pos() && d.Pos() < to {
			b.WriteString(strings.TrimRight(d.Text, " \t") + "\n")
		}
	}
	return b.String()
}
