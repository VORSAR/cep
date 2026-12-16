package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// A corpus that goes along with its target leaves its old directory and fills a new one, so code that lists either
// reads something else. The proof refuses the commit when a Go file names such a directory: by a path from its own
// directory, as a test of the package does, or from the repository's root. What lists a directory above testdata, or
// finds the path without naming testdata, is not seen.

// corpusReadRefusals refuse each place in the after side's Go files that names the directory of a corpus among places
// that gains or loses a file.
func corpusReadRefusals(before, after side, places []corpusPlace) []string {
	places = slices.DeleteFunc(slices.Clone(places), func(p corpusPlace) bool {
		return slices.Equal(pathsBelow(before.tracked, p.path()), pathsBelow(after.tracked, p.path()))
	})
	if len(places) == 0 {
		return nil
	}
	var refused []string
	for _, name := range slices.Sorted(maps.Keys(after.files)) {
		for _, named := range namedPathsOf(name, after.files[name]) {
			for _, p := range places {
				if p.isNamedBy(named.path, path.Dir(name)) {
					refused = append(refused, fmt.Sprintf("%s:%d names %s, and the commit changes what lies at %s", name,
						named.line, named.path, p.path()))
				}
			}
		}
	}
	return slices.Compact(refused)
}

// isNamedBy reports that a path or a pattern written in a file of dir names the place, what lies in it, or the
// package's testdata above it.
func (p corpusPlace) isNamedBy(named, dir string) bool {
	testdata := path.Join(p.dir, "testdata")
	above := []string{testdata, path.Join(testdata, "fuzz"), p.path()}
	if dir == p.dir && strings.Contains(named, "testdata/fuzz") { // a part of a longer path, or a format
		return true
	}
	return slices.ContainsFunc([]string{path.Join(dir, named), path.Clean(named)}, func(full string) bool {
		return strings.HasPrefix(full, p.path()+"/") || slices.ContainsFunc(above, func(x string) bool {
			matched, _ := path.Match(full, x)
			return matched || full == x
		})
	})
}

// namedPath is a path or a pattern a Go file writes, and where.
type namedPath struct {
	path string
	pos  token.Pos
	line int // pos's
}

// namedPathsOf are the namedPaths of the file name whose bytes are body: none for a file that is no Go code of a
// package, or that holds neither testdata nor a go:embed line.
func namedPathsOf(name string, body []byte) []namedPath {
	if !strings.HasSuffix(name, ".go") || isGoldenOrTestdata(name) ||
		!bytes.Contains(body, []byte("testdata")) && !bytes.Contains(body, []byte("//go:embed")) {
		return nil
	}
	f, fset, err := parse(name, body)
	if err != nil {
		return nil
	}
	paths := namedPaths(f)
	for i := range paths {
		paths[i].line = fset.Position(paths[i].pos).Line
	}
	return paths
}

// namedPaths are the strings of a Go file that may name a directory: each literal that holds testdata, the literals
// in a row of one call of Join as the path they make, and the patterns of each go:embed line.
func namedPaths(f *ast.File) []namedPath {
	var paths []namedPath
	joined := map[ast.Expr]bool{}
	add := func(value string, pos token.Pos) {
		if strings.Contains(value, "testdata") {
			paths = append(paths, namedPath{path: value, pos: pos})
		}
	}
	ast.Inspect(f, func(n ast.Node) bool { // a call is visited before its arguments
		switch n := n.(type) {
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Join" {
				for _, run := range literalRuns(n.Args) {
					value := ""
					for _, arg := range run {
						text, _ := stringLiteral(arg)
						value, joined[arg] = path.Join(value, text), true
					}
					add(value, run[0].Pos())
				}
			}
		case *ast.BasicLit:
			if text, ok := stringLiteral(n); ok && !joined[n] {
				add(text, n.Pos())
			}
		}
		return true
	})
	return append(paths, embedPatterns(f)...)
}

// literalRuns are the string literals of args that stand in a row, each row whole.
func literalRuns(args []ast.Expr) [][]ast.Expr {
	var runs [][]ast.Expr
	open := false
	for _, arg := range args {
		_, isText := stringLiteral(arg)
		switch {
		case isText && open:
			runs[len(runs)-1] = append(runs[len(runs)-1], arg)
		case isText:
			runs = append(runs, []ast.Expr{arg})
		}
		open = isText
	}
	return runs
}

// stringLiteral is the value of a string literal; ok is false for any other expression.
func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(lit.Value)
	return text, err == nil
}

// embedPatterns are the patterns of the file's go:embed lines, unquoted and without the prefix all:.
func embedPatterns(f *ast.File) []namedPath {
	var patterns []namedPath
	for _, group := range f.Comments {
		for _, c := range group.List {
			args, ok := strings.CutPrefix(c.Text, "//go:embed ")
			if !ok {
				continue
			}
			for _, arg := range strings.Fields(args) {
				if text, err := strconv.Unquote(arg); err == nil {
					arg = text
				}
				patterns = append(patterns, namedPath{path: strings.TrimPrefix(arg, "all:"), pos: c.Pos()})
			}
		}
	}
	return patterns
}
