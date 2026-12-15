package startupfx

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
)

// An effect-free body only declares and assigns its own locals, writes through a local only when every assignment
// of that local in the body is fresh memory (make, new, a composite literal, its zero value), returns, loops over
// anything but a channel or a function, branches, and evaluates pure expressions (judge.go). A write through a
// parameter or a receiver is an effect even when the caller hands it fresh memory: stricter than needed, never a
// false pass. go, defer, select and a send are effects.

// pureBuiltins are the built-in functions that only compute their result; append, copy, clear and delete are judged
// by what they write (builtin).
var pureBuiltins = map[string]bool{"cap": true, "complex": true, "imag": true, "len": true, "make": true,
	"max": true, "min": true, "new": true, "panic": true, "real": true, "recover": true}

// freshLocals are the variables a body declares, its named results among them, whose every assignment is fresh
// memory. Its parameters and receiver never are, nor is a variable a function literal captures: the body sees only
// some of their assignments.
func freshLocals(k *pkg, ft *ast.FuncType, body *ast.BlockStmt) map[*types.Var]bool {
	m := &freshMarks{k: k, good: map[*types.Var]bool{}, bad: map[*types.Var]bool{}}
	if ft.Results != nil {
		for _, f := range ft.Results.List {
			for _, n := range f.Names {
				m.mark(n, true)
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		m.node(n)
		return true
	})
	fresh := map[*types.Var]bool{}
	for v := range m.good {
		declared := inside(v.Pos(), body) || ft.Results != nil && inside(v.Pos(), ft.Results)
		fresh[v] = declared && !m.bad[v]
	}
	return fresh
}

// inside reports a position within n.
func inside(pos token.Pos, n ast.Node) bool { return n.Pos() <= pos && pos < n.End() }

// freshMarks gathers, per local, whether some assignment makes it fresh (good) and whether some does not (bad).
type freshMarks struct {
	k         *pkg
	good, bad map[*types.Var]bool
}

// mark records one assignment of the local id names.
func (m *freshMarks) mark(id *ast.Ident, fresh bool) {
	v, ok := m.k.info.Defs[id].(*types.Var)
	if !ok {
		v, ok = m.k.info.Uses[id].(*types.Var)
	}
	switch {
	case ok && fresh:
		m.good[v] = true
	case ok:
		m.bad[v] = true
	}
}

// node marks each local n assigns as fresh or not.
func (m *freshMarks) node(n ast.Node) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		m.assign(n)
	case *ast.ValueSpec:
		for i, id := range n.Names {
			m.mark(id, len(n.Values) == 0 || len(n.Values) == len(n.Names) && isFresh(m.k, n.Values[i]))
		}
	case *ast.RangeStmt:
		for _, e := range []ast.Expr{n.Key, n.Value} {
			if id, ok := ast.Unparen(e).(*ast.Ident); ok {
				m.mark(id, false)
			}
		}
	}
}

// assign marks the locals a plain assignment or definition stores to; an operator assignment computes a value.
func (m *freshMarks) assign(n *ast.AssignStmt) {
	if n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
		return
	}
	for i, l := range n.Lhs {
		if id, ok := ast.Unparen(l).(*ast.Ident); ok {
			m.mark(id, len(n.Lhs) == len(n.Rhs) && isFresh(m.k, n.Rhs[i]))
		}
	}
}

// isFresh reports an expression that makes new memory: a composite literal or its address, the builtins make and
// new, or nil.
func isFresh(k *pkg, e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		_, ok := ast.Unparen(e.X).(*ast.CompositeLit)
		return e.Op == token.AND && ok
	case *ast.CallExpr:
		id, ok := ast.Unparen(e.Fun).(*ast.Ident)
		b, builtin := k.info.Uses[id].(*types.Builtin)
		return ok && builtin && (b.Name() == "make" || b.Name() == "new")
	case *ast.Ident:
		_, isNil := k.info.Uses[e].(*types.Nil)
		return isNil
	}
	return false
}

// block is the first effect of a statement list.
func (w *walker) block(b *ast.BlockStmt) string {
	if b == nil {
		return ""
	}
	return w.stmts(b.List)
}

func (w *walker) stmts(list []ast.Stmt) string {
	for _, s := range list {
		if r := w.stmt(s); r != "" {
			return r
		}
	}
	return ""
}

// stmt is one statement's first effect.
func (w *walker) stmt(s ast.Stmt) string {
	switch s := s.(type) {
	case nil, *ast.EmptyStmt, *ast.BranchStmt:
		return ""
	case *ast.ExprStmt:
		return w.expr(s.X)
	case *ast.AssignStmt:
		return w.assign(s)
	case *ast.IncDecStmt:
		return w.store(s.X)
	case *ast.DeclStmt:
		return w.decl(s)
	case *ast.ReturnStmt:
		return w.exprs(s.Results...)
	case *ast.BlockStmt:
		return w.block(s)
	case *ast.LabeledStmt:
		return w.stmt(s.Stmt)
	}
	return w.control(s)
}

// control judges the statements that branch, loop or run concurrently.
func (w *walker) control(s ast.Stmt) string {
	switch s := s.(type) {
	case *ast.IfStmt:
		return cmp.Or(w.stmt(s.Init), w.expr(s.Cond), w.block(s.Body), w.stmt(s.Else))
	case *ast.ForStmt:
		return cmp.Or(w.stmt(s.Init), w.expr(s.Cond), w.stmt(s.Post), w.block(s.Body))
	case *ast.RangeStmt:
		return w.rangeStmt(s)
	case *ast.SwitchStmt:
		return cmp.Or(w.stmt(s.Init), w.expr(s.Tag), w.clauses(s.Body))
	case *ast.TypeSwitchStmt:
		return cmp.Or(w.stmt(s.Init), w.expr(switchSubject(s.Assign)), w.clauses(s.Body))
	case *ast.GoStmt:
		return "starts a goroutine"
	case *ast.DeferStmt:
		return "defers a call"
	case *ast.SelectStmt:
		return "selects on channels"
	case *ast.SendStmt:
		return "sends on a channel"
	}
	return "uses a statement the judge does not read"
}

// switchSubject is the operand of a type switch's guard (x in x.(type) or v := x.(type)): the guard's v is no
// variable of the body but one per clause, so it is no write.
func switchSubject(guard ast.Stmt) ast.Expr {
	var e ast.Expr
	switch g := guard.(type) {
	case *ast.ExprStmt:
		e = g.X
	case *ast.AssignStmt:
		e = g.Rhs[0]
	}
	return ast.Unparen(e).(*ast.TypeAssertExpr).X
}

// clauses judges a switch's case expressions and bodies.
func (w *walker) clauses(body *ast.BlockStmt) string {
	for _, c := range body.List {
		cc := c.(*ast.CaseClause)
		if r := cmp.Or(w.exprs(cc.List...), w.stmts(cc.Body)); r != "" {
			return r
		}
	}
	return ""
}

// rangeStmt is a loop over anything but a channel (a receive) or a function (it calls the function).
func (w *walker) rangeStmt(s *ast.RangeStmt) string {
	if r := cmp.Or(w.expr(s.X), rangeEffect(w.k.info.Types[s.X].Type)); r != "" {
		return r
	}
	if s.Tok == token.ASSIGN {
		if r := cmp.Or(w.store(s.Key), w.store(s.Value)); r != "" {
			return r
		}
	}
	return w.block(s.Body)
}

// rangeEffect is the effect of ranging over a value of type t. A type parameter's argument is one of its
// constraint's terms, so each of them is judged, and a constraint that names none may be anything.
func rangeEffect(t types.Type) string {
	switch t.Underlying().(type) {
	case *types.Chan:
		return "ranges over a channel"
	case *types.Signature:
		return "ranges over a function"
	}
	if tp, ok := types.Unalias(t).(*types.TypeParam); ok && !rangesOverData(tp.Constraint()) {
		return "ranges over a type parameter that may be a channel or a function"
	}
	return ""
}

// rangesOverData reports a constraint whose every type is neither a channel nor a function: it names its types, and
// each of them is data.
func rangesOverData(constraint types.Type) bool {
	i, ok := constraint.Underlying().(*types.Interface)
	if !ok {
		return rangeEffect(constraint) == ""
	}
	for e := range i.EmbeddedTypes() {
		if u, ok := e.(*types.Union); ok && unionOfData(u) || !ok && rangesOverData(e) {
			return true // the constraint's types are among e's
		}
	}
	return false
}

func unionOfData(u *types.Union) bool {
	for t := range u.Terms() {
		if !rangesOverData(t.Type()) {
			return false
		}
	}
	return true
}

// decl judges a local declaration's initialisers.
func (w *walker) decl(s *ast.DeclStmt) string {
	gd := s.Decl.(*ast.GenDecl)
	if gd.Tok != token.VAR {
		return ""
	}
	for _, spec := range gd.Specs {
		if r := w.exprs(spec.(*ast.ValueSpec).Values...); r != "" {
			return r
		}
	}
	return ""
}

// assign judges the right-hand sides, the reads on the left, then each write.
func (w *walker) assign(s *ast.AssignStmt) string {
	if r := w.exprs(s.Rhs...); r != "" {
		return r
	}
	for _, l := range s.Lhs {
		if r := w.store(l); r != "" {
			return r
		}
	}
	return ""
}

// store judges one assignment target (nil for none): what it reads to find where it writes (indexes and the operands
// under them), then the write.
func (w *walker) store(target ast.Expr) string {
	if _, ok := ast.Unparen(target).(*ast.Ident); ok || target == nil {
		return w.write(target)
	}
	return cmp.Or(w.expr(target), w.write(target))
}
