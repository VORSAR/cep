package startupfx

import (
	"go/ast"
	"go/types"
)

// write is the effect of storing to an assignment's target: none for a local variable or memory inside it, none
// through a fresh local (freshLocals), and an effect for a package-level variable or anything reached through
// another pointer, slice or map.
func (w *walker) write(target ast.Expr) string {
	e := ast.Unparen(target)
	for {
		switch t := e.(type) {
		case nil:
			return ""
		case *ast.Ident:
			return w.writeVar(t)
		case *ast.SelectorExpr:
			if w.isPointer(t.X) {
				return w.through(t.X)
			}
			e = ast.Unparen(t.X)
		case *ast.IndexExpr:
			if _, ok := w.k.info.Types[t.X].Type.Underlying().(*types.Array); !ok {
				return w.through(t.X)
			}
			e = ast.Unparen(t.X)
		case *ast.StarExpr:
			return w.through(t.X)
		default:
			return "writes through " + types.ExprString(t)
		}
	}
}

// isPointer reports an expression of pointer type (a field selected through it writes the memory it points to).
func (w *walker) isPointer(e ast.Expr) bool {
	_, ok := w.k.info.Types[e].Type.Underlying().(*types.Pointer)
	return ok
}

// writeVar is a store into a variable's own memory: an effect for a package-level variable only.
func (w *walker) writeVar(id *ast.Ident) string {
	if id.Name == "_" {
		return ""
	}
	v, ok := w.k.info.Uses[id].(*types.Var)
	if !ok {
		v, ok = w.k.info.Defs[id].(*types.Var)
	}
	if ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
		return "writes " + v.Pkg().Path() + "." + v.Name()
	}
	if !ok {
		return "writes " + id.Name
	}
	return ""
}

// through is a store through the pointer, slice or map base: none when base is a fresh local.
func (w *walker) through(base ast.Expr) string {
	if id, ok := ast.Unparen(base).(*ast.Ident); ok {
		if v, ok := w.k.info.Uses[id].(*types.Var); ok {
			if w.fresh[v] {
				return ""
			}
			return "writes through " + varName(v, id)
		}
	}
	return "writes through " + types.ExprString(base)
}

// builtin judges a built-in call: append, copy, clear and delete by what they write; close and print are effects,
// and so is any of package unsafe's.
func (w *walker) builtin(b *types.Builtin, c *ast.CallExpr) string {
	if types.Unsafe.Scope().Lookup(b.Name()) == b {
		return "uses unsafe"
	}
	if r := w.exprs(c.Args...); r != "" {
		return r
	}
	name := b.Name()
	switch name {
	case "append":
		return w.freshOr(c.Args[0], "calls append on ")
	case "copy":
		return w.freshOr(c.Args[0], "calls copy into ")
	case "clear":
		return w.freshOr(c.Args[0], "calls clear on ")
	case "delete":
		return w.freshOr(c.Args[0], "calls delete on ")
	}
	if pureBuiltins[name] {
		return ""
	}
	return "calls " + name
}

// freshOr is "" when e is memory the body made (a fresh local, a composite literal, make, new, nil, or append of
// such), else what plus e.
func (w *walker) freshOr(e ast.Expr, what string) string {
	if w.ownMemory(e) {
		return ""
	}
	return what + types.ExprString(e)
}

func (w *walker) ownMemory(e ast.Expr) bool {
	e = ast.Unparen(e)
	if isFresh(w.k, e) {
		return true
	}
	if id, ok := e.(*ast.Ident); ok {
		v, ok := w.k.info.Uses[id].(*types.Var)
		return ok && w.fresh[v]
	}
	if c, ok := e.(*ast.CallExpr); ok {
		if b, ok := w.callee(c.Fun).(*types.Builtin); ok && b.Name() == "append" {
			return w.ownMemory(c.Args[0])
		}
	}
	return false
}
