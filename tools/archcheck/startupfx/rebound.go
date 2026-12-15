package startupfx

import (
	"go/ast"
	"go/token"
	"go/types"
)

// A call through a package-level function variable runs the function literal the variable is declared with only when
// nothing ever rebinds it. The rebound variables are those some loaded package's code assigns or takes the address
// of, at start-up or later, keyed by package path and name since a package's test variant declares its variables
// anew. A file this machine's build leaves out has no types: any name it assigns or takes the address of counts.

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
				p.markRebound(k, f)
			}
		}
	}
	return p.rebound[varKey(v)] || p.untyped[v.Name()]
}

// markRebound records the package-level variables f rebinds or takes the address of.
func (p *program) markRebound(k *pkg, f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		for _, id := range reboundNames(n) {
			if v, ok := k.info.Uses[id].(*types.Var); ok && isPackageLevel(v) {
				p.rebound[varKey(v)] = true
			}
		}
		return true
	})
}

// markUntyped records every name f, a file no loaded package holds, rebinds or takes the address of.
func (p *program) markUntyped(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		for _, id := range reboundNames(n) {
			p.untyped[id.Name] = true
		}
		return true
	})
}

// reboundNames are the names n assigns, as the target itself (x = …, p.X = …, a range with =), or takes the address
// of.
func reboundNames(n ast.Node) []*ast.Ident {
	var targets []ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		targets = n.Lhs
	case *ast.RangeStmt:
		targets = []ast.Expr{n.Key, n.Value}
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			targets = []ast.Expr{n.X}
		}
	}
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
	if r := w.followed(v, code{k: w.p.initPkg[v], typ: lit.Type, body: lit.Body}); r != "" {
		return "calls " + varKey(v) + ": " + r
	}
	return ""
}
