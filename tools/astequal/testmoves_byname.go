package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// Text names a file only in code that opens it by that name. The moved code may do so itself, with a name that is no
// constant where it opens it, or hand the name to code that may.

// opensByName reports whether a string of the nodes may name a file, wherever it stands in them: they open a path that
// is no constant there (a variable, a table's entry, a part of a longer path), pass a function that opens one on, or
// call code outside the test files that may open one.
func opensByName(c *typeCheckedSide, nodes []ast.Node) bool {
	var used []types.Object
	for _, node := range nodes {
		info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
		if opensUnnamed(info, node) || passesOpener(info, node) {
			return true
		}
		ast.Inspect(node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && isProductionCode(c, info.Uses[id]) {
				used = append(used, info.Uses[id])
			}
			return true
		})
	}
	return slices.ContainsFunc(used, func(obj types.Object) bool {
		fn, isFunc := obj.(*types.Func)
		return isFunc && (isFileLibrary(fn) || isUnreadLibrary(c, fn))
	}) || productionOpens(c, used)
}

// isProductionCode reports a function, or a package-level variable, which may hold one, that no test file declares.
func isProductionCode(c *typeCheckedSide, obj types.Object) bool {
	_, isFunc := obj.(*types.Func)
	return (isFunc || isPackageVar(obj)) && !isTestFileObject(c, obj)
}

// opensUnnamed reports whether the node opens a path that is no constant there.
func opensUnnamed(info *types.Info, node ast.Node) bool {
	for e := range opened(info, node).opened {
		if _, isConst := constantText(info, e); !isConst {
			return true
		}
	}
	return false
}

// fileLibraries are the packages of the standard library, beside those openedArgs lists functions of, whose functions
// open files by the names they are given.
var fileLibraries = []string{"archive/zip", "crypto/tls", "database/sql", "debug/buildinfo", "debug/elf", "debug/macho",
	"debug/pe", "go/build", "go/importer", "net", "net/http", "plugin"}

// isFileLibrary reports a function of fileLibraries.
func isFileLibrary(fn *types.Func) bool {
	return fn.Pkg() != nil && slices.Contains(fileLibraries, fn.Pkg().Path())
}

// isUnreadLibrary reports a function neither the module nor the standard library declares: what it opens is not known.
func isUnreadLibrary(c *typeCheckedSide, fn *types.Func) bool {
	if fn.Pkg() == nil || c.files[c.fset.Position(fn.Pos()).Filename] != nil {
		return false
	}
	first, _, _ := strings.Cut(fn.Pkg().Path(), "/")
	return strings.Contains(first, ".")
}

// productionOpens reports whether one of the module's functions and variables used may open a path: its code does, or
// that of a function it reaches, through an interface too.
func productionOpens(c *typeCheckedSide, used []types.Object) bool {
	r := newRunReader(c)
	seen := map[string]bool{}
	for len(used) > 0 {
		var next []types.Object
		for _, obj := range used {
			for _, m := range r.mayRun(obj) {
				code := r.reachedOnce(r.k.key(m), seen)
				if slices.ContainsFunc(code, (*runCode).opensFile) {
					return true
				}
				for _, rc := range code {
					next = append(next, rc.interfaceCalls()...)
				}
			}
		}
		used = next
	}
	return false
}

// opensFile reports whether the code itself calls a function that opens a path, or passes one on.
func (rc *runCode) opensFile() bool {
	return slices.ContainsFunc(rc.calls, func(x *ast.CallExpr) bool {
		fn := callee(rc.info, x)
		return len(openedBy(rc.info, x)) > 0 || fn != nil && isFileLibrary(fn)
	}) || passesOpener(rc.info, rc.body)
}

// passesOpener reports whether the node names a function that opens a path other than to call it.
func passesOpener(info *types.Info, node ast.Node) bool {
	return slices.ContainsFunc(uncalled(info, node), func(id *ast.Ident) bool {
		fn, _ := info.Uses[id].(*types.Func)
		return opensPath(fn)
	})
}

// interfaceCalls are the interface methods the code calls.
func (rc *runCode) interfaceCalls() []types.Object {
	var methods []types.Object
	for _, x := range rc.calls {
		if fn := callee(rc.info, x); fn != nil && isInterfaceMethod(fn) {
			methods = append(methods, fn)
		}
	}
	return methods
}

// mayRun are what a use of obj may run: obj itself, or, for an interface's method, the module's methods it may be.
func (r *runReader) mayRun(obj types.Object) []types.Object {
	fn, isFunc := obj.(*types.Func)
	switch {
	case !isFunc:
		return []types.Object{obj}
	case !isInterfaceMethod(fn):
		return []types.Object{fn.Origin()}
	}
	var methods []types.Object
	for _, m := range r.named[fn.Name()] {
		if mayImplement(m, fn) {
			methods = append(methods, m)
		}
	}
	return methods
}

// onlyText are the constants the node n itself compares, looks for in other text or prints as a test's message: none of
// them can become a path the code opens.
func onlyText(info *types.Info, n ast.Node) []ast.Expr {
	var exprs []ast.Expr
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			exprs = []ast.Expr{n.X, n.Y}
		}
	case *ast.CaseClause:
		exprs = n.List
	case *ast.CallExpr:
		exprs = textArgs(info, n)
	}
	return slices.DeleteFunc(slices.Clone(exprs), func(e ast.Expr) bool {
		_, isConst := constantText(info, e)
		return !isConst
	})
}

// textArgs are the arguments of a call that its result does not hold: what a function of package strings looks for, and
// the message of a failure or a log line.
func textArgs(info *types.Info, call *ast.CallExpr) []ast.Expr {
	fn := calledFunc(info, call)
	if fn == nil || fn.Pkg() == nil || len(call.Args) == 0 {
		return nil
	}
	switch fn.Pkg().Path() {
	case "strings":
		if fn.Name() != "Join" && fn.Name() != "NewReplacer" && len(call.Args) > 1 {
			return call.Args[1:2]
		}
	case "testing":
		if fn.Name() != "Run" {
			return call.Args
		}
	}
	return nil
}
