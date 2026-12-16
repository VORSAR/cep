package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// parsePlaced parses the file name of a side into fset, with its comments, and refuses one that holds a line comment
// (//line a.go:1 or /*line a.go:1*/), as the compiler and go/token read one: each place after it is the one the comment
// names. A proof finds an object's file, and so its declaration, by its place, so under such a comment it would read
// another file's code, or none, for the object's own.
func parsePlaced(fset *token.FileSet, name string, body []byte) (*ast.File, error) {
	file, err := parser.ParseFile(fset, name, body, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//line ") || strings.HasPrefix(c.Text, "/*line ") {
				return nil, fmt.Errorf("%s:%d: a line comment gives the code after it a place in another file, and the "+
					"proof finds code by its place", name, fset.PositionFor(c.Pos(), false).Line)
			}
		}
	}
	return file, nil
}
