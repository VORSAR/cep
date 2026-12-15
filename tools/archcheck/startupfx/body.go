package startupfx

import (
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

// freshLocals are the locals of a body whose every assignment is fresh memory; parameters and the receiver never
// are, named results start as their zero value.
func freshLocals(k *pkg, recv *ast.FieldList, ft *ast.FuncType, body *ast.BlockStmt) map[*types.Var]bool {
	m := &freshMarks{k: k, good: map[*types.Var]bool{}, bad: map[*types.Var]bool{}}
	m.fields(recv, false)
	m.fields(ft.Params, false)
	m.fields(ft.Results, true)
	ast.Inspect(body, func(n ast.Node) bool {
		m.node(n)
		return true
	})
	fresh := map[*types.Var]bool{}
	for v := range m.good {
		fresh[v] = !m.bad[v]
	}
	return fresh
}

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

// fields marks the names a field list declares.
func (m *freshMarks) fields(l *ast.FieldList, fresh bool) {
	if l == nil {
		return
	}
	for _, f := range l.List {
		for _, n := range f.Names {
			m.mark(n, fresh)
		}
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
			if id, ok := e.(*ast.Ident); ok {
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
		if id, ok := l.(*ast.Ident); ok {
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
		return cmpOr(w.lhsReads(s.X), w.write(s.X))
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
		return cmpOr(cmpOr(w.stmt(s.Init), w.expr(s.Cond)), cmpOr(w.block(s.Body), w.stmt(s.Else)))
	case *ast.ForStmt:
		return cmpOr(cmpOr(w.stmt(s.Init), w.expr(s.Cond)), cmpOr(w.stmt(s.Post), w.block(s.Body)))
	case *ast.RangeStmt:
		return w.rangeStmt(s)
	case *ast.SwitchStmt:
		return cmpOr(cmpOr(w.stmt(s.Init), w.expr(s.Tag)), w.clauses(s.Body))
	case *ast.TypeSwitchStmt:
		return cmpOr(cmpOr(w.stmt(s.Init), w.expr(switchSubject(s.Assign))), w.clauses(s.Body))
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
		if r := cmpOr(w.exprs(cc.List...), w.stmts(cc.Body)); r != "" {
			return r
		}
	}
	return ""
}

// rangeStmt is a loop over anything but a channel (a receive) or a function (it calls the function).
func (w *walker) rangeStmt(s *ast.RangeStmt) string {
	if r := w.expr(s.X); r != "" {
		return r
	}
	switch w.k.info.Types[s.X].Type.Underlying().(type) {
	case *types.Chan:
		return "ranges over a channel"
	case *types.Signature:
		return "ranges over a function"
	}
	if s.Tok == token.ASSIGN {
		if r := cmpOr(w.write(s.Key), w.write(s.Value)); r != "" {
			return r
		}
	}
	return w.block(s.Body)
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
		if r := cmpOr(w.lhsReads(l), w.write(l)); r != "" {
			return r
		}
	}
	return ""
}

// lhsReads judges what an assignment's target reads to find where it writes: indexes and the operands under them.
func (w *walker) lhsReads(l ast.Expr) string {
	if _, ok := ast.Unparen(l).(*ast.Ident); ok {
		return ""
	}
	return w.expr(l)
}
