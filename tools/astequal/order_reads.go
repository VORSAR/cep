package main

import (
	"go/ast"
	"go/types"

	"github.com/vorsar/cep/tools/archcheck/startupfx"
)

// initialiserReads is what decides whether an initialiser's place in its package's initialisation order matters, given
// a start-up with no effects (startupRefusals): whether it reads a variable of its package, itself or in a function it
// runs, and whether it makes a call whose body is not followed, which may read one no initialisation dependency names.
// A variable of an imported package is no such read: the imported package has started before any of these initialisers
// runs, and between two of them only others of the package run, none of which writes a variable (nor does a library
// change later one a start-up reads: startupfx refuses the read). So it gives the same value at any place.
type initialiserReads struct {
	variable, unfollowed bool
}

// orderFree reports an initialiser that gives the same value at any place in the order.
func (r initialiserReads) orderFree() bool { return !r.variable && !r.unfollowed }

// readsWalk gathers an initialiser's reads at the side c, each function body it runs read once. It follows a function
// literal called in place and a test-file function; a library function that computes from its arguments alone
// (startupfx.ComputesFromArguments) reads nothing; any other call is unfollowed. What no start-up with no effects does
// (a range over a function, a call through a rebound variable) is not looked for.
type readsWalk struct {
	c    *typeCheckedSide
	pkg  string // the import path of the initialiser's package
	read map[ast.Node]bool
	initialiserReads
}

// readsOf are the reads of the initialiser value of a variable of package pkg, whose syntax info describes.
func readsOf(c *typeCheckedSide, info *types.Info, pkg *types.Package, value ast.Expr) initialiserReads {
	w := &readsWalk{c: c, pkg: pkg.Path(), read: map[ast.Node]bool{}}
	w.walk(info, value)
	return w.initialiserReads
}

// walk reads n, a function literal's body only where the literal is called.
func (w *readsWalk) walk(info *types.Info, n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.Ident:
			obj := info.Uses[x]
			w.variable = w.variable || isPackageVar(obj) && obj.Pkg().Path() == w.pkg
		case *ast.CallExpr:
			w.call(info, x)
		}
		return true
	})
}

// call follows one call; its arguments are walked as any expression is.
func (w *readsWalk) call(info *types.Info, call *ast.CallExpr) {
	fun := ast.Unparen(call.Fun)
	if tv, ok := info.Types[fun]; ok && (tv.IsType() || tv.IsBuiltin()) {
		return
	}
	if lit, ok := fun.(*ast.FuncLit); ok {
		w.body(info, lit, lit.Body)
		return
	}
	fn := calledFunc(info, &ast.CallExpr{Fun: calledExpr(fun)})
	if fn == nil || isInterfaceMethod(fn) || !w.function(fn) {
		w.unfollowed = true
	}
}

// function follows a call of fn, and reports whether it could.
func (w *readsWalk) function(fn *types.Func) bool {
	if !isTestFileObject(w.c, fn) {
		return startupfx.ComputesFromArguments(fn)
	}
	decl, ok := declNodeOf(w.c, fn.Origin()).(*ast.FuncDecl)
	if !ok || decl.Body == nil {
		return false
	}
	w.body(w.c.typeInfoOfFile(w.c.fset.Position(fn.Pos()).Filename), decl, decl.Body)
	return true
}

// body walks the body of the declaration or literal n once.
func (w *readsWalk) body(info *types.Info, n ast.Node, body *ast.BlockStmt) {
	if !w.read[n] {
		w.read[n] = true
		w.walk(info, body)
	}
}

// calledExpr is the function a call's expression names, without the type arguments of an instantiation.
func calledExpr(fun ast.Expr) ast.Expr {
	switch f := fun.(type) {
	case *ast.IndexExpr:
		return ast.Unparen(f.X)
	case *ast.IndexListExpr:
		return ast.Unparen(f.X)
	}
	return fun
}

// isInterfaceMethod reports a method some interface declares: which body a call of it runs is not known.
func isInterfaceMethod(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	return recv != nil && types.IsInterface(recv.Type())
}

// isPackageVar reports a package-level variable of any package.
func isPackageVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && !v.IsField() && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}
