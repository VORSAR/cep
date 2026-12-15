package startupfx

import (
	"go/ast"
	"go/token"
	"go/types"
)

// A call through a package-level function variable runs the function literal the variable is declared with only when
// nothing ever rebinds it. The rebound variables are those some code of the module assigns or takes the address of, at
// start-up or later, keyed by package path and name since a package's test variant declares its variables anew. A file
// this machine's build leaves out has no types, nor has a library's code here: any name either assigns or takes the
// address of counts, a library's for the libraries' own variables alone, since it can name none of the module's.

// varKey identifies a package-level variable across its package's test variants.
func varKey(v *types.Var) string { return v.Pkg().Path() + "." + v.Name() }

// isPackageLevel reports a package-level variable.
func isPackageLevel(v *types.Var) bool { return v.Pkg() != nil && v.Parent() == v.Pkg().Scope() }

// isRebound reports a package-level variable some code rebinds or takes the address of.
func (p *program) isRebound(v *types.Var) bool {
	if p.rebound == nil {
		p.rebound = map[string]bool{}
		for _, k := range p.byPath {
			for _, f := range k.files {
				if k.entry.isMain() {
					p.markRebound(k, f)
				}
			}
		}
	}
	if p.rebound[varKey(v)] || p.untyped[v.Name()] {
		return true
	}
	return !p.isModules(v.Pkg()) && p.libraryNames()[v.Name()]
}

// libraryNames are the names the libraries' code rebinds or takes the address of.
func (p *program) libraryNames() map[string]bool {
	if p.library == nil {
		p.library = map[string]bool{}
		for _, k := range p.byPath {
			for _, f := range k.files {
				if !k.entry.isMain() {
					markNames(f, p.library)
				}
			}
		}
	}
	return p.library
}

// markRebound records the package-level variables f rebinds or takes the address of.
func (p *program) markRebound(k *pkg, f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		targets := reboundTargets(n)
		if sel, ok := n.(*ast.SelectorExpr); ok && takesAddress(k.info.Selections[sel]) {
			targets = []ast.Expr{sel.X}
		}
		for _, id := range targetNames(targets) {
			if v, ok := k.info.Uses[id].(*types.Var); ok && isPackageLevel(v) {
				p.rebound[varKey(v)] = true
			}
		}
		return true
	})
}

// takesAddress reports a selected method whose pointer receiver is its operand's address, taken with no & in sight.
func takesAddress(sel *types.Selection) bool {
	if sel == nil || sel.Kind() != types.MethodVal || isPointerType(sel.Recv()) {
		return false
	}
	recv := sel.Obj().(*types.Func).Signature().Recv()
	return recv != nil && isPointerType(recv.Type())
}

// markNames records in names every name f rebinds or takes the address of, a name anything is selected from included:
// with no types, the selected may be a method that takes its address.
func markNames(f *ast.File, names map[string]bool) {
	ast.Inspect(f, func(n ast.Node) bool {
		targets := reboundTargets(n)
		if sel, ok := n.(*ast.SelectorExpr); ok {
			targets = []ast.Expr{sel.X}
		}
		for _, id := range targetNames(targets) {
			names[id.Name] = true
		}
		return true
	})
}

// reboundTargets are the expressions n assigns or takes the address of with &.
func reboundTargets(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.RangeStmt:
		return []ast.Expr{n.Key, n.Value}
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			return []ast.Expr{n.X}
		}
	}
	return nil
}

// targetNames are the names among targets: x, or the X of p.X.
func targetNames(targets []ast.Expr) []*ast.Ident {
	var out []*ast.Ident
	for _, t := range targets {
		switch t := ast.Unparen(t).(type) {
		case *ast.Ident:
			out = append(out, t)
		case *ast.SelectorExpr:
			out = append(out, t.Sel)
		}
	}
	return out
}

// variable judges a call through the variable v: one declared with a function literal and never rebound runs that
// literal; any other may run a function the judge cannot name.
func (w *walker) variable(v *types.Var, c *ast.CallExpr) string {
	lit, ok := ast.Unparen(w.p.initial[v]).(*ast.FuncLit)
	if !ok || !isPackageLevel(v) || w.p.isRebound(v) {
		return "calls the function value " + varName(v, c.Fun)
	}
	if r := w.exprs(c.Args...); r != "" {
		return r
	}
	if r := w.followed(code{k: w.p.initPkg[v], node: lit, typ: lit.Type, body: lit.Body}); r != "" {
		return "calls " + varKey(v) + ": " + r
	}
	return ""
}
