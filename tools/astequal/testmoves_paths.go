package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strings"
)

// pathForm reads the text of moved code at one side: dir is the code's directory there, tracked the side's tracked
// files, and uses follows each text to what the code does with it.
type pathForm struct {
	dir     string
	tracked map[string]bool
	uses    *textReader
}

// pathOf is the repo path of the expression n when it is a constant that has the shape of a path and is no mere text
// to the code (textUse), or text the code opens whose value is known (one of paths); ok is false for a nil form and
// for any other node. A path whose use is unsure is told with its spelling, so it equals none of another directory, and
// so is text that holds a path (heldPath).
func (f *pathForm) pathOf(info *types.Info, n ast.Node, paths map[ast.Expr]openedPath) (string, bool) {
	e, ok := n.(ast.Expr)
	if f == nil || !ok {
		return "", false
	}
	if open := paths[e]; open.known {
		return f.join(open.value), !path.IsAbs(open.value)
	}
	value, _ := constantText(info, e) // "" has no shape
	shaped := f.isShaped(value)
	if !shaped && !heldPath.MatchString(value) {
		return "", false
	}
	switch use := f.uses.useOf(e); {
	case use.isText():
		return "", false
	case shaped && (use.isPath(strings.HasPrefix(value, ".")) || isTestdata(value)):
		return f.join(value), true
	}
	return f.join(value) + " spelled " + value, true
}

// join is the repo path of a name the code opens: go test runs in the package directory.
func (f *pathForm) join(name string) string { return path.Join(f.dir, name) }

// isShaped reports text that may name a file of the repo: it is relative and is a dot or two, starts with one of them
// or testdata, or, joined to dir, names or matches a tracked file or directory.
func (f *pathForm) isShaped(value string) bool {
	if value == "" || path.IsAbs(value) {
		return false
	}
	first, _, _ := strings.Cut(value, "/")
	return first == "." || first == ".." || first == "testdata" || f.names(f.join(value)) || f.matches(f.join(value))
}

// heldPath is text that gives a path a name, as a flag or a variable does: name=./path. A path anywhere else in a
// longer text is not seen.
var heldPath = regexp.MustCompile(`^[-\w.]+=(\.\.?/|testdata(/|$))`)

// isTestdata reports a path in the testdata of the code's own directory.
func isTestdata(value string) bool {
	first, _, _ := strings.Cut(value, "/")
	return first == "testdata"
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
// directory it runs in (directoryUses), or reads a name of its test binary or package (nameRefusals). uses follows the
// texts of all the moved code.
func directoryRefusals(c *typeCheckedSide, p movedPair, tracked map[string]bool, uses *textReader) []string {
	node := declNodeOf(c, p.before)
	if node == nil {
		return nil
	}
	from := mustTestObject(p.path).dir
	form := &pathForm{dir: from, tracked: tracked, uses: uses}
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
