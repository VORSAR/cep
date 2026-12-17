package startupfx

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"math"
	"strings"
)

// A pure expression computes a value and does nothing else. The judge reads an expression as pure when it is a
// literal, a name (a read), a composite literal, conversion, selector, index, slice, type assertion, unary (but a
// receive) or binary expression of pure parts, a function literal that is not called (a value: its body runs only if
// something calls it), or a call of an allowed function (allowed.go) or of a function whose body is effect-free
// (body.go), followed from source in any package, the standard library's included, with pure arguments. Anything
// else is an effect named by its reason; a form the judge does not know is an effect too.

// refusal is one variable whose initialiser has an effect.
type refusal struct {
	pos    token.Pos
	name   string
	reason string
}

// noLow is a walk that assumed nothing about a function still being judged.
const noLow = math.MaxInt

// walker judges the expressions and statements of one function body (or one initialiser) of package k.
type walker struct {
	p     *program
	k     *pkg
	fresh map[*types.Var]bool // the body's locals whose every assignment is fresh memory (body.go)
	low   int                 // the shallowest function still being judged whose purity this walk assumed
}

func (p *program) walker(k *pkg, fresh map[*types.Var]bool) *walker {
	return &walker{p: p, k: k, fresh: fresh, low: noLow}
}

// judgeSpec judges one package-level var spec of the file in its package k, nil for none.
func (s source) judgeSpec(k *pkg, spec *ast.ValueSpec) []refusal {
	if len(spec.Values) == len(spec.Names) {
		var out []refusal
		for i, v := range spec.Values {
			if r := s.judgeInit(k, v); r != "" {
				out = append(out, refusal{spec.Names[i].Pos(), spec.Names[i].Name, r})
			}
		}
		return out
	}
	if len(spec.Values) == 0 {
		return nil
	}
	names := make([]string, len(spec.Names))
	for i, n := range spec.Names {
		names[i] = n.Name
	}
	if r := s.judgeInit(k, spec.Values[0]); r != "" {
		return []refusal{{spec.Names[0].Pos(), strings.Join(names, ", "), r}}
	}
	return nil
}

// judgeInit judges one initialiser: a flag registration as the whole initialiser is judged by its arguments.
func (s source) judgeInit(k *pkg, v ast.Expr) string {
	if k == nil {
		return syntaxOnly(v, s.untyped)
	}
	w := s.prog.walker(k, nil)
	if call, ok := ast.Unparen(v).(*ast.CallExpr); ok && w.flagRegistration(call) {
		return w.exprs(call.Args...)
	}
	return w.expr(v)
}

// syntaxOnly judges an initialiser no type-checked package holds: any call or receive outside a function literal is
// refused, since nothing says what it calls; why says why the file has no types.
func syntaxOnly(v ast.Expr, why string) string {
	reason := ""
	ast.Inspect(v, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			reason = cmp.Or(reason, "calls "+types.ExprString(n.Fun)+", "+why)
		case *ast.UnaryExpr:
			if n.Op == token.ARROW {
				reason = cmp.Or(reason, "receives from a channel")
			}
		}
		return reason == ""
	})
	return reason
}

// exprs is the first effect among es, in order; nil entries are skipped.
func (w *walker) exprs(es ...ast.Expr) string {
	for _, e := range es {
		if r := w.expr(e); r != "" {
			return r
		}
	}
	return ""
}

// isType reports a type expression: it computes nothing.
func (w *walker) isType(e ast.Expr) bool {
	tv, ok := w.k.info.Types[e]
	return ok && tv.IsType()
}

// expr is e's first effect, or "" when e is pure.
func (w *walker) expr(e ast.Expr) string {
	if e == nil || w.isType(e) {
		return ""
	}
	switch e := e.(type) {
	case *ast.BasicLit, *ast.FuncLit:
		return ""
	case *ast.Ident:
		return w.ident(e)
	case *ast.CallExpr:
		return w.call(e)
	case *ast.SelectorExpr:
		return w.selector(e)
	case *ast.UnaryExpr:
		if e.Op == token.ARROW {
			return "receives from a channel"
		}
		return w.expr(e.X)
	case *ast.CompositeLit:
		return w.exprs(e.Elts...)
	}
	return w.compound(e)
}

// compound judges the expressions made of parts read in order.
func (w *walker) compound(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return w.expr(e.X)
	case *ast.StarExpr:
		return w.expr(e.X)
	case *ast.IndexExpr:
		return w.exprs(e.X, e.Index)
	case *ast.IndexListExpr:
		return w.exprs(append([]ast.Expr{e.X}, e.Indices...)...)
	case *ast.SliceExpr:
		return w.exprs(e.X, e.Low, e.High, e.Max)
	case *ast.BinaryExpr:
		return w.exprs(e.X, e.Y)
	case *ast.KeyValueExpr:
		return w.exprs(e.Key, e.Value)
	case *ast.TypeAssertExpr:
		return w.expr(e.X)
	}
	return "uses an expression the judge does not read (" + types.ExprString(e) + ")"
}

// unsafeObject reports an object of package unsafe.
func unsafeObject(obj types.Object) bool {
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "unsafe"
}

// named is the effect of naming obj: none, but for an object of package unsafe, for flag.CommandLine and for a
// library's variable that a library may change after it is set (rebound.go). A flag's registration is the one effect a
// start-up may have (allowed.go), so no start-up may read what is registered.
func (w *walker) named(obj types.Object) string {
	if unsafeObject(obj) {
		return "uses unsafe"
	}
	v, ok := obj.(*types.Var)
	switch {
	case !ok || !isPackageLevel(v):
	case varKey(v) == "flag.CommandLine":
		return "reads flag.CommandLine"
	case w.p.mayChange(v):
		return "reads " + varKey(v) + ", which a library may change after it is set"
	}
	return ""
}

// ident is a name's read.
func (w *walker) ident(id *ast.Ident) string { return w.named(w.k.info.Uses[id]) }

// selector is a qualified name, a field read or a method value.
func (w *walker) selector(sel *ast.SelectorExpr) string {
	if r := w.named(w.k.info.Uses[sel.Sel]); r != "" {
		return r
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		if _, ok := w.k.info.Uses[id].(*types.PkgName); ok {
			return ""
		}
	}
	return w.expr(sel.X)
}

// callee is the object a call's function expression names: a function, a method, a builtin, a variable or field of
// function type; nil for any other expression (a call's result, an index into a table of functions).
func (w *walker) callee(fun ast.Expr) types.Object {
	switch f := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return w.k.info.Uses[f]
	case *ast.SelectorExpr:
		if sel := w.k.info.Selections[f]; sel != nil {
			return sel.Obj()
		}
		return w.k.info.Uses[f.Sel]
	case *ast.IndexExpr:
		return w.callee(f.X)
	case *ast.IndexListExpr:
		return w.callee(f.X)
	}
	return nil
}

// receiver is the receiver expression of a method call through a selector, or nil.
func (w *walker) receiver(fun ast.Expr) ast.Expr {
	switch f := ast.Unparen(fun).(type) {
	case *ast.IndexExpr: // a generic method's instantiation
		return w.receiver(f.X)
	case *ast.IndexListExpr:
		return w.receiver(f.X)
	}
	if sel, ok := ast.Unparen(fun).(*ast.SelectorExpr); ok && w.k.info.Selections[sel] != nil {
		return sel.X
	}
	return nil
}

// call judges a call: a conversion, a function literal called in place, a builtin, a function or method, or a call
// through a function value.
func (w *walker) call(c *ast.CallExpr) string {
	if w.isType(c.Fun) {
		return w.conversion(c)
	}
	if lit, ok := ast.Unparen(c.Fun).(*ast.FuncLit); ok {
		return cmp.Or(w.exprs(c.Args...), w.literal(lit))
	}
	switch obj := w.callee(c.Fun).(type) {
	case *types.Builtin:
		return w.builtin(obj, c)
	case *types.Func:
		return w.function(obj, c)
	case *types.Var:
		return w.variable(obj, c)
	}
	return "calls the function value " + types.ExprString(c.Fun)
}

// varName names a variable: a package-level one by its package path, any other by its expression.
func varName(v *types.Var, e ast.Expr) string {
	if isPackageLevel(v) {
		return varKey(v)
	}
	return types.ExprString(e)
}

// conversion is T(x): pure for a pure x, but for a conversion to unsafe.Pointer or uintptr, which hides a pointer.
func (w *walker) conversion(c *ast.CallExpr) string {
	if r := w.exprs(c.Args...); r != "" {
		return r
	}
	if b, ok := w.k.info.Types[c.Fun].Type.Underlying().(*types.Basic); ok {
		switch b.Kind() {
		case types.UnsafePointer:
			return "uses unsafe"
		case types.Uintptr:
			return "converts to uintptr"
		}
	}
	return ""
}

// literal judges a function literal called in place: its body runs.
func (w *walker) literal(lit *ast.FuncLit) string {
	inner := w.p.walker(w.k, freshLocals(w.k, lit.Type, lit.Body))
	r := inner.block(lit.Body)
	w.low = min(w.low, inner.low)
	return r
}

// function judges a call of a declared function or method: the time zone it may load, its receiver and arguments, then
// the allowed list or its body.
func (w *walker) function(fn *types.Func, c *ast.CallExpr) string {
	recv := w.receiver(c.Fun)
	if w.isDescriptorElem(fn, c) {
		return w.expr(recv)
	}
	if isInterfaceMethod(fn) {
		return "calls the interface method " + fn.FullName()
	}
	name := fn.Origin().FullName()
	if r := cmp.Or(w.zoneFault(allowed[name], c), w.exprs(append([]ast.Expr{recv}, c.Args...)...)); r != "" {
		return r
	}
	if w.p.builtElsewhere(fn, w.k.info.Types[recv].Type) {
		return "calls " + name + ", which another build declares"
	}
	if rule, ok := allowed[name]; ok {
		return w.allowedCall(rule, fn, c)
	}
	return cmp.Or(flagFault(fn), w.declared(fn.Origin()))
}

// isInterfaceMethod reports a method some interface declares: which body a call of it runs is not known.
func isInterfaceMethod(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	return recv != nil && types.IsInterface(recv.Type())
}

// flagFault refuses a function of package flag off the allowed list: it may read or change the registered flags.
func flagFault(fn *types.Func) string {
	if fn.Pkg() == nil || fn.Pkg().Path() != "flag" || fn.Name() == "NewFlagSet" {
		return ""
	}
	return "calls " + fn.FullName() + ": only a flag's registration and flag.NewFlagSet are allowed from package flag"
}

// declared judges a call by the body of fn's declaration.
func (w *walker) declared(fn *types.Func) string {
	if r := w.body(fn); r != "" {
		return "calls " + fn.FullName() + ": " + r
	}
	return ""
}

// body is the first effect of the function fn's body, followed from source.
func (w *walker) body(fn *types.Func) string {
	src := w.p.funcSource(fn)
	if src.decl == nil {
		return "its source is not read"
	}
	return w.followed(code{k: src.k, node: src.decl, typ: src.decl.Type, body: src.decl.Body})
}

// code is the body a call runs, the declaration or literal it is of, and the package whose syntax info describes it.
type code struct {
	k    *pkg
	node ast.Node
	typ  *ast.FuncType
	body *ast.BlockStmt
}

// followed is the first effect of the body a call runs.
func (w *walker) followed(src code) string {
	r, low := w.p.effectOf(src)
	w.low = min(w.low, low)
	return r
}

// effectOf is the first effect of a body. A function still being judged (recursion) is assumed effect-free; the
// verdict is kept only once it no longer rests on such an assumption, so a cycle is effect-free only if every member
// is. An effect is kept at once: assumptions only ever hide effects.
func (p *program) effectOf(src code) (string, int) {
	if r, ok := p.memo[src.node]; ok {
		return r, noLow
	}
	if depth, ok := p.onStack[src.node]; ok {
		return "", depth
	}
	if src.body == nil {
		return "it has no Go body", noLow
	}
	if k := p.withBodies(src.k); k.fault != "" {
		return "its source does not type-check: " + k.fault, noLow
	}
	depth := len(p.onStack)
	p.onStack[src.node] = depth
	w := p.walker(src.k, freshLocals(src.k, src.typ, src.body))
	r := w.block(src.body)
	delete(p.onStack, src.node)
	if r != "" {
		p.memo[src.node] = r
		return r, noLow
	}
	if w.low >= depth {
		p.memo[src.node] = ""
	}
	return "", w.low
}
