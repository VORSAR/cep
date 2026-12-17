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

// pathForm reads the text of moved code at one side: dir is the code's directory there, tracked the side's tracked
// files, and byName reports that a path the code opens may be no constant there (opensByName). Text is a path only
// where the code opens it, or may; anywhere else it is compared as it is written.
type pathForm struct {
	dir     string
	tracked map[string]bool
	byName  bool
}

// literal is a string literal's repo path when its value is a path.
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

// path is the repo path of a string when it is a path: it is the name the code opens (read; go test runs in the package
// directory, so a bare name is a path there), or the code opens paths by name and the string is testdata, starts
// testdata/, or, joined to dir, names or matches a tracked file or directory. One that starts ./ or ../ and names none
// is told with its spelling, as it may be a message or a part of a path: it stays equal only when both do. An absolute
// path is the same from every directory.
func (f *pathForm) path(value string, read bool) (string, bool) {
	joined := path.Join(f.dir, value)
	switch {
	case path.IsAbs(value), !read && (!f.byName || value == ""):
		return "", false
	case read, value == "testdata", strings.HasPrefix(value, "testdata/"), f.names(joined), f.matches(joined):
		return joined, true
	case strings.HasPrefix(value, "./"), strings.HasPrefix(value, "../"):
		return joined + " spelled " + value, true
	}
	return "", false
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
// directory it runs in (directoryUses), or reads a name of its test binary or package (nameRefusals). byName is the
// moved code's (pathForm).
func directoryRefusals(c *typeCheckedSide, p movedPair, tracked map[string]bool, byName bool) []string {
	node := declNodeOf(c, p.before)
	if node == nil {
		return nil
	}
	from := mustTestObject(p.path).dir
	form := &pathForm{dir: from, tracked: tracked, byName: byName}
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

// pathOf is the repo path of the node n when it is a string literal that is a path, or text the code opens whose value
// is known (one of paths); ok is false for a nil form, and for text the code only compares or prints.
func (f *pathForm) pathOf(info *types.Info, n ast.Node, paths openedPaths) (string, bool) {
	e, ok := n.(ast.Expr)
	if f == nil || !ok {
		return "", false
	}
	open, read := paths.opened[e]
	lit, isLit := e.(*ast.BasicLit)
	switch {
	case !read && paths.text[e]:
		return "", false
	case isLit:
		return f.literal(lit, read)
	case open.known:
		return f.path(open.value, true)
	}
	return "", false
}
