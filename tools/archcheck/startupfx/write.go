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
		if id := w.variableName(e); id != nil {
			return w.writeVar(id)
		}
		switch t := e.(type) {
		case nil:
			return ""
		case *ast.SelectorExpr:
			if f := w.embeddedPointer(t); f != "" {
				return "writes through " + types.ExprString(t.X) + "." + f
			}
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

// variableName is the name of the variable e is: x, or a package's pkg.X; nil for any other expression.
func (w *walker) variableName(e ast.Expr) *ast.Ident {
	switch e := e.(type) {
	case *ast.Ident:
		return e
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok {
			if _, isPkg := w.k.info.Uses[id].(*types.PkgName); isPkg {
				return e.Sel
			}
		}
	}
	return nil
}

// embeddedPointer names the first embedded pointer a field selection passes through on its way to a promoted field,
// or is "": the field lies in the memory that pointer names, not in its operand's.
func (w *walker) embeddedPointer(sel *ast.SelectorExpr) string {
	s := w.k.info.Selections[sel]
	if s == nil {
		return ""
	}
	t := s.Recv()
	for _, i := range s.Index()[:len(s.Index())-1] {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		f := t.Underlying().(*types.Struct).Field(i)
		if t = f.Type(); isPointerType(t) {
			return f.Name()
		}
	}
	return ""
}

func isPointerType(t types.Type) bool {
	_, ok := t.Underlying().(*types.Pointer)
	return ok
}

// isPointer reports an expression of pointer type (a field selected through it writes the memory it points to).
func (w *walker) isPointer(e ast.Expr) bool {
	tv, ok := w.k.info.Types[e]
	return ok && isPointerType(tv.Type)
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
	if ok && isPackageLevel(v) {
		return "writes " + varKey(v)
	}
	if !ok {
		return "writes " + id.Name
	}
	return ""
}

// through is a store through the pointer, slice or map base: none when base is a fresh local.
func (w *walker) through(base ast.Expr) string {
	if id := w.variableName(ast.Unparen(base)); id != nil {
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
