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
// side's tracked files.
type pathForm struct {
	dir     string
	tracked map[string]bool
}

// literal is a string literal's repo path when its value is path-shaped: it is the name a file-reading call opens
// (read; go test runs in the package directory, so a bare name is a path there), it starts ./ or ../, is . or .., is
// testdata or starts testdata/, or holds a / and, joined to dir, names a tracked file or directory. Any other bare word
// is not path-shaped, though it may equal a directory's name. ok is false for a nil form.
func (f *pathForm) literal(lit *ast.BasicLit, read bool) (string, bool) {
	if f == nil || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	joined := path.Join(f.dir, value)
	switch {
	case read:
	case strings.HasPrefix(value, "./"), strings.HasPrefix(value, "../"), value == ".", value == "..",
		value == "testdata", strings.HasPrefix(value, "testdata/"):
	case strings.Contains(value, "/") && f.names(joined):
	default:
		return "", false
	}
	return joined, true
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

// directoryFuncs are the functions whose result depends on the directory a test runs in, by package path and name.
var directoryFuncs = map[[2]string]bool{
	{"os", "Getwd"}: true, {"os", "Chdir"}: true, {"os", "DirFS"}: true, {"path/filepath", "Abs"}: true,
	{"runtime", "Caller"}: true, {"runtime", "Callers"}: true,
}

// directoryRefusals refuse a moved or copied declaration that reads its from directory's testdata, calls a function
// whose result depends on the package's directory, or reads a name of its test binary or package (nameRefusals).
func directoryRefusals(c *typeCheckedSide, p movedPair, tracked map[string]bool) []string {
	node := declNodeOf(c, p.before)
	if node == nil {
		return nil
	}
	from := mustTestObject(p.path).dir
	form := &pathForm{dir: from, tracked: tracked}
	info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
	testdata := path.Join(from, "testdata")
	reads := fileReadArgs(info, node)
	var refused []string
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if read, ok := form.literal(x, reads[x]); ok && (read == testdata || strings.HasPrefix(read, testdata+"/")) {
				refused = append(refused, fmt.Sprintf("%s %s reads %s (%s); a moved test does not take testdata with it",
					p.at, p.path, read, positionOf(c, x.Pos())))
			}
		case *ast.CallExpr:
			if name := directoryFunc(info, x); name != "" {
				refused = append(refused, fmt.Sprintf("%s %s calls %s (%s), whose result depends on the package's "+
					"directory", p.at, p.path, name, positionOf(c, x.Pos())))
			}
		}
		return true
	})
	return slices.Compact(append(refused, nameRefusals(c, p, node, info)...))
}

// directoryFunc is the called function as <package>.<Name> when it is one of directoryFuncs; "" for any other call.
func directoryFunc(info *types.Info, call *ast.CallExpr) string {
	var id *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		id = fun.Sel
	case *ast.Ident:
		id = fun
	default:
		return ""
	}
	fn, ok := info.Uses[id].(*types.Func)
	if !ok || fn.Pkg() == nil || !directoryFuncs[[2]string{fn.Pkg().Path(), fn.Name()}] {
		return ""
	}
	return fn.Pkg().Name() + "." + fn.Name()
}

// fileReads are the file-reading functions whose first argument names a path relative to the working directory, by
// package path and name.
var fileReads = map[[2]string]bool{
	{"os", "Open"}: true, {"os", "ReadFile"}: true, {"os", "Stat"}: true, {"os", "Lstat"}: true, {"os", "ReadDir"}: true,
}

// fileReadArgs are the string literals node passes as the first argument of a file-reading call.
func fileReadArgs(info *types.Info, node ast.Node) map[*ast.BasicLit]bool {
	reads := map[*ast.BasicLit]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		if fn := calledFunc(info, call); fn != nil && fn.Pkg() != nil && fileReads[[2]string{fn.Pkg().Path(), fn.Name()}] {
			if lit, isLit := call.Args[0].(*ast.BasicLit); isLit {
				reads[lit] = true
			}
		}
		return true
	})
	return reads
}
