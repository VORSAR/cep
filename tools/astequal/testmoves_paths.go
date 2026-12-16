package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"
)

// pathForm reads the string literals of moved code at one side: dir is the code's directory there, tracked the
// side's tracked files, and byName reports that the code opens a path that is no constant where it does (opensByName).
type pathForm struct {
	dir     string
	tracked map[string]bool
	byName  bool
}

// literal is a string literal's repo path when its value is path-shaped.
func (f *pathForm) literal(lit *ast.BasicLit, read bool) (string, bool) {
	if lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return f.path(value, read)
}

// path is the repo path of a string when it is path-shaped: it is the name the code opens (read; go test runs in the
// package directory, so a bare name is a path there), it starts ./ or ../, is . or .., is testdata or starts testdata/,
// holds a / and, joined to dir, names a tracked file or directory, or names one, or matches one, in code that opens
// paths by name. Any other bare word is not path-shaped, though it may equal a directory's name, and nor is an absolute
// path, which is the same from every directory.
func (f *pathForm) path(value string, read bool) (string, bool) {
	joined := path.Join(f.dir, value)
	switch {
	case path.IsAbs(value):
		return "", false
	case read:
	case strings.HasPrefix(value, "./"), strings.HasPrefix(value, "../"), value == ".", value == "..",
		value == "testdata", strings.HasPrefix(value, "testdata/"):
	case strings.Contains(value, "/") && f.names(joined):
	case f.byName && value != "" && (f.names(joined) || f.matches(joined)):
	default:
		return "", false
	}
	return joined, true
}

// matches reports a pattern that matches a tracked file.
func (f *pathForm) matches(pattern string) bool {
	if !strings.ContainsAny(pattern, "*?[") {
		return false
	}
	for t := range f.tracked {
		if ok, _ := path.Match(pattern, t); ok {
			return true
		}
	}
	return false
}

// names reports a tracked file p, or a directory holding one.
func (f *pathForm) names(p string) bool {
	if f.tracked[p] {
		return true
	}
	for t := range f.tracked {
		if strings.HasPrefix(t, p+"/") {
			return true
		}
	}
	return false
}

// directoryRefusals refuse a moved or copied declaration that reads its from directory's testdata, asks for the
// directory it runs in (directoryUses), or reads a name of its test binary or package (nameRefusals).
func directoryRefusals(c *typeCheckedSide, p movedPair, tracked map[string]bool) []string {
	node := declNodeOf(c, p.before)
	if node == nil {
		return nil
	}
	from := mustTestObject(p.path).dir
	form := &pathForm{dir: from, tracked: tracked}
	info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
	testdata := path.Join(from, "testdata")
	paths := opened(info, node)
	var refused []string
	ast.Inspect(node, func(n ast.Node) bool {
		read, ok := form.pathOf(info, n, paths)
		if ok && (read == testdata || strings.HasPrefix(read, testdata+"/")) {
			refused = append(refused, fmt.Sprintf("%s %s reads %s (%s); a moved test does not take testdata with it",
				p.at, p.path, read, positionOf(c, n.Pos())))
		}
		return true
	})
	for _, use := range directoryUses(c, info, node) {
		refused = append(refused, fmt.Sprintf("%s %s %s, whose result depends on the package's directory", p.at, p.path,
			use))
	}
	return slices.Compact(append(refused, nameRefusals(c, p, node, info)...))
}

// pathOf is the repo path of the node n when it is a path-shaped string literal, or a constant the code opens (one of
// paths); ok is false for a nil form.
func (f *pathForm) pathOf(info *types.Info, n ast.Node, paths []ast.Expr) (string, bool) {
	e, ok := n.(ast.Expr)
	if f == nil || !ok {
		return "", false
	}
	read := slices.Contains(paths, e)
	if lit, isLit := e.(*ast.BasicLit); isLit {
		return f.literal(lit, read)
	}
	value, isConst := constantText(info, e)
	if !read || !isConst {
		return "", false
	}
	return f.path(value, true)
}
