package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"slices"
	"strings"
)

// A test runs in its package's directory, and what it starts does too. A move changes that directory, so moved code
// that asks for it, or opens a file by a name relative to it, reads something else in its destination, though every
// token of it is equal.

// openedArgs are the functions that open a path relative to the working directory, by package path and name, each with
// the index of the argument that names it. go/parser.ParseFile opens none when it is given the source.
var openedArgs = map[[2]string]int{
	{"os", "Open"}: 0, {"os", "OpenFile"}: 0, {"os", "ReadFile"}: 0, {"os", "Stat"}: 0, {"os", "Lstat"}: 0,
	{"os", "ReadDir"}: 0, {"path/filepath", "Glob"}: 0, {"path/filepath", "Walk"}: 0, {"path/filepath", "WalkDir"}: 0,
	{"go/parser", "ParseFile"}: 1, {"go/parser", "ParseDir"}: 1,
}

// opened are the expressions of node that name a path the code opens relative to its working directory, arguments of
// openedArgs.
func opened(info *types.Info, node ast.Node) []ast.Expr {
	var paths []ast.Expr
	ast.Inspect(node, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			fn := calledFunc(info, call)
			if i, reads := openedArg(fn); reads && i < len(call.Args) && !isParsedText(info, fn, call) {
				paths = append(paths, call.Args[i])
			}
		}
		return true
	})
	return paths
}

// openedArg is the index of fn's argument that names a path it opens; ok is false for a function that opens none.
func openedArg(fn *types.Func) (i int, ok bool) {
	if fn == nil || fn.Pkg() == nil {
		return 0, false
	}
	i, ok = openedArgs[[2]string{fn.Pkg().Path(), fn.Name()}]
	return i, ok
}

// isParsedText reports a call of go/parser.ParseFile that is given the source: its file name names no file.
func isParsedText(info *types.Info, fn *types.Func, call *ast.CallExpr) bool {
	return fn.Name() == "ParseFile" && len(call.Args) > 2 && !info.Types[call.Args[2]].IsNil()
}

// opensByName reports whether a declaration of nodes opens a path that is no constant there (a variable, a table's
// entry, a part of a longer path), or passes a function that opens one on: any string of the code may then name it.
func opensByName(c *typeCheckedSide, nodes []ast.Node) bool {
	return slices.ContainsFunc(nodes, func(node ast.Node) bool {
		info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
		passed := slices.ContainsFunc(uncalled(info, node), func(id *ast.Ident) bool {
			fn, _ := info.Uses[id].(*types.Func)
			_, reads := openedArg(fn)
			return reads
		})
		return passed || slices.ContainsFunc(opened(info, node), func(e ast.Expr) bool {
			_, isConst := constantText(info, e)
			return !isConst
		})
	})
}

// uncalled are the identifiers of node that name a function other than to call it.
func uncalled(info *types.Info, node ast.Node) []*ast.Ident {
	called := map[*ast.Ident]bool{}
	var ids []*ast.Ident
	ast.Inspect(node, func(n ast.Node) bool { // a call is visited before the names it holds
		switch n := n.(type) {
		case *ast.CallExpr:
			switch fun := calledExpr(ast.Unparen(n.Fun)).(type) {
			case *ast.SelectorExpr:
				called[fun.Sel] = true
			case *ast.Ident:
				called[fun] = true
			}
		case *ast.Ident:
			if _, isFunc := info.Uses[n].(*types.Func); isFunc && !called[n] {
				ids = append(ids, n)
			}
		}
		return true
	})
	return ids
}

// constantText is the value of an expression that is a constant string.
func constantText(info *types.Info, e ast.Expr) (string, bool) {
	v := info.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(v), true
}

// directoryFuncs are the functions whose result depends on the directory a test runs in, by package path and name.
var directoryFuncs = map[[2]string]bool{
	{"os", "Getwd"}: true, {"os", "Chdir"}: true, {"os", "DirFS"}: true, {"path/filepath", "Abs"}: true,
	{"runtime", "Caller"}: true, {"runtime", "Callers"}: true, {"os", "StartProcess"}: true,
}

// directoryUses say how the declaration node asks for the directory it runs in, each with its place: it calls one of
// directoryFuncs or uses it as a value, makes a command that may have no directory of its own (commandUses), or names
// the variable PWD.
func directoryUses(c *typeCheckedSide, info *types.Info, node ast.Node) []string {
	passed, given, commands := uncalled(info, node), givenDirectory(info, node), commandUses(info, node)
	var uses []string
	ast.Inspect(node, func(n ast.Node) bool {
		how := ""
		if n != nil {
			how = commands[n]
		}
		if id, ok := n.(*ast.Ident); ok && how == "" {
			how = directoryFunc(info, id, passed, given)
		}
		if e, ok := n.(ast.Expr); ok {
			if text, isConst := constantText(info, e); isConst && namesPWD(text) {
				how = "reads the variable PWD"
			}
		}
		if how != "" {
			uses = append(uses, fmt.Sprintf("%s (%s)", how, positionOf(c, n.Pos())))
		}
		return true
	})
	return slices.Compact(uses)
}

// directoryFunc is how id uses a function of directoryFuncs, or one that makes a command, unless it is called for a
// command of given: "calls <package>.<Name>", or "uses …" for a name of passed; "" for any other name.
func directoryFunc(info *types.Info, id *ast.Ident, passed []*ast.Ident, given map[*ast.Ident]bool) string {
	fn, ok := info.Uses[id].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Signature().Recv() != nil || given[id] {
		return ""
	}
	isCommand := fn.Pkg().Path() == "os/exec" && (fn.Name() == "Command" || fn.Name() == "CommandContext")
	if !isCommand && !directoryFuncs[[2]string{fn.Pkg().Path(), fn.Name()}] {
		return ""
	}
	how := "calls "
	if slices.Contains(passed, id) {
		how = "uses "
	}
	return how + fn.Pkg().Name() + "." + fn.Name()
}

// namesPWD reports the name of the environment variable that holds the working directory, or text a shell or
// os.ExpandEnv reads it from.
func namesPWD(text string) bool {
	return text == "PWD" || strings.Contains(text, "$PWD") || strings.Contains(text, "${PWD}")
}
