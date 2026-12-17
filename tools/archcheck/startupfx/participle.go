package startupfx

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// The parser builders of github.com/alecthomas/participle/v2 are allowed (allowed.go) though their bodies call
// options through function values and lexer rules through an interface, which the judge does not follow. Given a
// definition written in place from constants, those calls run the library's own closures and methods, and they touch
// no state outside the parser or lexer being built:
//   - lexer.MustSimple compiles constant patterns into a new lexer; its interface calls are on a rule's action, which
//     a simple rule has none of.
//   - participle.Lexer and participle.UseLookahead each return a closure that stores their argument in the options of
//     the parser being built.
//   - participle.MustBuild runs those closures on its new parser, asks the lexer definition for its symbols and reads
//     the grammar's types by reflection, calling none of their methods.
//
// A definition may be of a type of the module's own, whose methods the library calls: each of them is judged, and so is
// the order it needs. Go's initialisation order follows no method called through an interface, so a variable such a
// method reads may start after the parser (lateVariable).

// constantDefinition is why the arguments of the builder fn are no constant definition, or "". An argument is one when
// it is a constant, a composite literal (or its address) of such parts, a call of a builder, or a package-level
// variable declared with a call of a builder and never rebound; the methods the type of a constant or a composite
// literal declares must have no effect and read no variable that may start after the parser.
func (w *walker) constantDefinition(name string, args []ast.Expr) string {
	for _, a := range args {
		if r := w.definitionFault(name, a); r != "" {
			return r
		}
	}
	return ""
}

func (w *walker) definitionFault(name string, arg ast.Expr) string {
	e := ast.Unparen(arg)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = ast.Unparen(u.X)
	}
	if lit, ok := e.(*ast.CompositeLit); ok {
		return w.literalFault(name, lit)
	}
	if tv := w.k.info.Types[arg]; tv.Value != nil {
		return w.methodFault(name, tv.Type)
	}
	if w.isBuilderCall(e) && e == ast.Unparen(arg) || w.isBuilt(arg) {
		return ""
	}
	return "calls " + name + " with an argument that is not a constant definition (" + types.ExprString(arg) + ")"
}

// literalFault judges a composite literal's parts, then its type's methods.
func (w *walker) literalFault(name string, lit *ast.CompositeLit) string {
	for _, e := range lit.Elts {
		parts := []ast.Expr{e}
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			parts = []ast.Expr{kv.Value}
			if _, isStruct := w.k.info.Types[lit].Type.Underlying().(*types.Struct); !isStruct {
				parts = append(parts, kv.Key)
			}
		}
		if r := w.constantDefinition(name, parts); r != "" {
			return r
		}
	}
	return w.methodFault(name, w.k.info.Types[lit].Type)
}

// methodFault judges every method a value of type t, or a pointer to it, has from a declaration; one promoted from an
// embedded interface is the embedded value's, which is a part of the literal.
func (w *walker) methodFault(name string, t types.Type) string {
	if !isPointerType(t) {
		t = types.NewPointer(t)
	}
	for sel := range types.NewMethodSet(t).Methods() {
		fn := sel.Obj().(*types.Func).Origin()
		if w.p.builtElsewhere(fn, t) {
			return "calls " + name + " with a definition whose method " + fn.FullName() + " another build declares"
		}
		if isInterfaceMethod(fn) {
			continue
		}
		if r := w.body(fn); r != "" {
			return "calls " + name + " with a definition whose method " + fn.FullName() + " has an effect: " + r
		}
		if v := w.p.lateVariable(fn, w.k.entry.path(), map[*types.Func]bool{}); v != "" {
			return "calls " + name + " with a definition whose method " + fn.FullName() + " reads " + v +
				", which a test file declares: it may start after the parser"
		}
	}
	return ""
}

// lateVariable is a variable the function fn, or a function of the module it names, reads that may start after another
// variable of its package pkgPath, or "": one a test file of that package declares. The go command hands the compiler a
// package's own files before its test files, which it orders by name, so a variable of the former starts before every
// one of the latter; and a package starts after all it imports. seen are the functions read already.
func (p *program) lateVariable(fn *types.Func, pkgPath string, seen map[*types.Func]bool) string {
	src := p.funcSource(fn.Origin())
	if src.decl == nil || seen[fn.Origin()] || !p.isModules(fn.Pkg()) {
		return ""
	}
	seen[fn.Origin()] = true
	late := ""
	ast.Inspect(src.decl, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || late != "" {
			return late == ""
		}
		switch obj := src.k.info.Uses[id].(type) {
		case *types.Func:
			late = p.lateVariable(obj, pkgPath, seen)
		case *types.Var:
			if p.isTestVariable(obj, pkgPath) {
				late = varKey(obj)
			}
		}
		return true
	})
	return late
}

// isTestVariable reports a package-level variable a test file of the package pkgPath declares.
func (p *program) isTestVariable(v *types.Var, pkgPath string) bool {
	return isPackageLevel(v) && v.Pkg().Path() == pkgPath &&
		strings.HasSuffix(p.fset.Position(v.Pos()).Filename, "_test.go")
}

// isBuilderCall reports a call of a parser builder, whose own arguments are judged with the call.
func (w *walker) isBuilderCall(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := w.callee(c.Fun).(*types.Func)
	return ok && isBuilder(fn)
}

func isBuilder(fn *types.Func) bool {
	rule, ok := allowed[fn.Origin().FullName()]
	return ok && rule == definitionArgs
}

// isBuilt reports a package-level variable declared with a call of a builder that no code rebinds.
func (w *walker) isBuilt(e ast.Expr) bool {
	v, ok := w.callee(e).(*types.Var)
	if !ok || !isPackageLevel(v) {
		return false
	}
	src := w.p.varSource(v)
	if src.value == nil || w.p.isRebound(v) {
		return false
	}
	return w.p.walker(w.p.withBodies(src.k), nil).isBuilderCall(ast.Unparen(src.value))
}
