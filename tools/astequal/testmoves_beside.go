package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// besideText is what decides what a package-level declaration of c means beside its own tree, one line each: the //go:
// lines the compiler reads for it, and what its group gives a constant. "" for a nil node.
func besideText(c *typeCheckedSide, node ast.Node) string {
	if node == nil {
		return ""
	}
	name := c.fset.Position(node.Pos()).Filename
	return goLines(c.files[name], node) + constantValues(c.files[name], c.typeInfoOfFile(name), node)
}

// groupOf is the declaration of file that holds the spec node, and the spec's index in it; nil for any other node.
func groupOf(file *ast.File, node ast.Node) (*ast.GenDecl, int) {
	for _, decl := range file.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok {
			if i := slices.IndexFunc(gd.Specs, func(s ast.Spec) bool { return s == node }); i >= 0 {
				return gd, i
			}
		}
	}
	return nil, 0
}

// constantValues are the values the type checker gives the constants of the spec node, which iota takes from the spec's
// place in its group, and, for a spec with no expression, the type and the expressions of the one it repeats, which
// give its type; "" for a node that declares no constant.
func constantValues(file *ast.File, info *types.Info, node ast.Node) string {
	gd, index := groupOf(file, node)
	if gd == nil || gd.Tok != token.CONST {
		return ""
	}
	spec, p := gd.Specs[index].(*ast.ValueSpec), syntaxPrinter{info: info}
	for _, name := range spec.Names {
		if c, ok := info.Defs[name].(*types.Const); ok {
			p.line("is %s", c.Val().ExactString())
		}
	}
	if len(spec.Values) > 0 {
		return p.b.String()
	}
	from := spec
	for i := index; len(from.Values) == 0 && i > 0; i-- { // the first of a group always has one
		from = gd.Specs[i-1].(*ast.ValueSpec)
	}
	p.node("repeats ", &ast.ValueSpec{Type: from.Type, Values: from.Values})
	return p.b.String()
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
