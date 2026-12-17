package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// A package-level variable's value is followed from each name of it to every place it comes to: a local, a parameter,
// a function's results. Each use on the way is one of the reads listed here and in testmoves_writes_calls.go, or it
// counts as a write: what this check does not understand is refused, never passed over. A value that holds no reference
// is a copy once it is read, so nothing is followed past it.

// holder is a place of a function's code that may hold what a variable refers to.
type holder struct {
	rc   *runCode
	at   token.Pos // where the local or the parameter is declared
	kind holderKind
	part string // the field of the held struct, or of the one it points to, that holds it; "" for any part
}

type holderKind int

const (
	heldValue   holderKind = iota // the local or the parameter at holds it
	heldResults                   // rc's results hold it
	heldByFunc                    // the functions the local or the parameter at may be are given it
)

// valueUse is where following a value from one expression ends: in the other holders to, and how when a use is a write
// or may be one.
type valueUse struct {
	how     string
	assigns bool // it is an assignment
	whole   bool // the write is of the variable itself, not of what it refers to
	unsure  bool // the use is not understood; else it writes
	runs    bool // the value is a function, or holds one, that the code runs
	to      []holder
}

// writes records a write.
func (u *valueUse) writes(how string) { u.how, u.unsure = how, false }

// refuses records a use this check does not understand, unless the use is known to write.
func (u *valueUse) refuses(how string) {
	if u.how == "" {
		u.how, u.unsure = how, true
	}
}

// valueAt is an expression and the part of its value that is followed.
type valueAt struct {
	expr ast.Expr
	part string
}

// useWalk follows one value outwards, from an expression to what holds it.
type useWalk struct {
	part string // the field of the expression's struct that holds the value (holder)
	r    *runReader
	rc   *runCode
	use  *valueUse
	copy bool // the value is an error no code can change (isFixedVar)
	made bool // the expression's own memory is the code's; the value lies behind it
}

// useOf follows the value that lies in the field in of the expression start of rc.
func (r *runReader) useOf(rc *runCode, start ast.Expr, in string) *valueUse {
	key := valueAt{start, in}
	if use := r.followed[key]; use != nil {
		return use
	}
	use := &valueUse{}
	r.followed[key] = use
	w := &useWalk{r: r, rc: rc, use: use, part: in}
	if id, ok := start.(*ast.Ident); ok && isPackageVar(rc.info.ObjectOf(id)) {
		w.copy = r.isFixedVar(varName(rc.info.ObjectOf(id)))
	}
	for e := start; e != nil; {
		e = w.step(e, rc.parents[e])
	}
	return use
}

// step is the expression that holds the value of e next, e standing in parent; nil when e is read there, or held or
// written, which it records.
func (w *useWalk) step(e ast.Expr, parent ast.Node) ast.Expr {
	if isAssigned(parent, e) {
		w.assigned(e)
		return nil
	}
	if next, isPart := w.partStep(e, parent); isPart {
		return next
	}
	if t := w.rc.info.TypeOf(e); w.copy || t != nil && !holdsMemory(t) {
		return nil
	}
	return w.valueStep(e, parent)
}

// partStep is step for the expressions that name e itself, a part of it, its address or a method of it: each reaches
// the variable's own memory even when e's value is no reference.
func (w *useWalk) partStep(e ast.Expr, parent ast.Node) (next ast.Expr, isPart bool) {
	switch p := parent.(type) {
	case *ast.ParenExpr:
		return p, true
	case *ast.StarExpr:
		return p, true
	case *ast.SelectorExpr:
		return w.selected(e, p), true
	case *ast.UnaryExpr:
		return w.unary(e, p), true
	case *ast.IndexExpr:
		w.made = w.made && e != p.X
		return p, e == p.X
	case *ast.SliceExpr:
		return p, e == p.X
	}
	return nil, false
}

// isAssigned reports that the statement n assigns the place e.
func isAssigned(n ast.Node, e ast.Expr) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return slices.Contains(n.Lhs, e)
	case *ast.IncDecStmt:
		return true
	case *ast.RangeStmt:
		return e == n.Key || e == n.Value
	}
	return false
}

// assigned judges an assignment of the place e: of the variable or of memory behind it, or of a local's own memory,
// which is no write, as none is of a struct the code made, in a field of which the value lies.
func (w *useWalk) assigned(e ast.Expr) {
	if w.part != "" {
		return
	}
	w.use.assigns = true
	behind := reference(w.rc.info, e)
	if id := rootIdent(w.rc.info, e); id != nil && isPackageVar(w.rc.info.ObjectOf(id)) {
		w.use.whole = behind == nil
		w.use.writes("writes " + varName(w.rc.info.ObjectOf(id)))
	} else if behind != nil {
		w.use.writes("writes through " + types.ExprString(behind))
	}
}

// unary follows the operand e of p: its address, and through a channel what it receives.
func (w *useWalk) unary(e ast.Expr, p *ast.UnaryExpr) ast.Expr {
	switch {
	case p.Op == token.ARROW:
		w.use.writes("receives from " + types.ExprString(e))
	case p.Op == token.AND && !w.isSetAlone(e, p):
		w.copy = false
		return p
	}
	return nil
}

// isSetAlone reports that addr, the address of e, a part of a local's own memory, is given to errors.As, which sets e
// and nothing that e refers to.
func (w *useWalk) isSetAlone(e, addr ast.Expr) bool {
	x, isArg := w.rc.parents[addr].(*ast.CallExpr)
	id := rootIdent(w.rc.info, e)
	if !isArg || id == nil || !isLocalVar(w.rc.info.ObjectOf(id)) || reference(w.rc.info, e) != nil {
		return false
	}
	fn := callee(w.rc.info, x)
	return fn != nil && fn.FullName() == "errors.As"
}

// selected follows e, which the selector p selects from, or names after its package.
func (w *useWalk) selected(e ast.Expr, p *ast.SelectorExpr) ast.Expr {
	sel := w.rc.info.Selections[p]
	if sel == nil {
		return p
	}
	if len(sel.Index()) > 1 || sel.Kind() == types.FieldVal {
		if w.part != "" && w.part != firstField(sel) {
			return nil // another field than the one that holds the value
		}
		w.part = ""
	}
	if sel.Kind() == types.FieldVal {
		w.made = false
		return p
	}
	return w.method(e, p)
}

// firstField is the first field the selection sel goes through.
func firstField(sel *types.Selection) string {
	t := sel.Recv()
	if p, isPointer := t.Underlying().(*types.Pointer); isPointer {
		t = p.Elem()
	}
	return t.Underlying().(*types.Struct).Field(sel.Index()[0]).Name()
}

// valueStep is step for a value that holds a reference.
func (w *useWalk) valueStep(e ast.Expr, parent ast.Node) ast.Expr {
	switch p := parent.(type) {
	case *ast.KeyValueExpr:
		return w.composed(p, w.rc.parents[p].(*ast.CompositeLit))
	case *ast.CompositeLit:
		return w.composed(e, p)
	case *ast.TypeAssertExpr:
		return p
	case *ast.CallExpr:
		return w.called(e, p)
	case *ast.IndexExpr: // a map's key
		if isAssigned(w.rc.parents[p], p) {
			w.use.refuses("puts " + types.ExprString(e) + " in " + types.ExprString(p.X))
		}
	default:
		w.statement(e, parent)
	}
	return nil
}

// statement follows e, which the statement or the comparison n takes in, to what it gives it to.
func (w *useWalk) statement(e ast.Expr, n ast.Node) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		w.stored(e, n.Lhs, n.Rhs)
	case *ast.ValueSpec:
		var names []ast.Expr
		for _, name := range n.Names {
			names = append(names, name)
		}
		w.stored(e, names, n.Values)
	case *ast.RangeStmt:
		w.ranged(e, n)
	case *ast.ReturnStmt:
		w.returned(e)
	case *ast.BinaryExpr, *ast.CaseClause, *ast.ExprStmt, *ast.SwitchStmt: // compared or dropped
	default:
		w.use.refuses("uses " + types.ExprString(e) + " in a way this check does not follow")
	}
}

// composed follows the element elt to the literal lit, in the field it is given to.
func (w *useWalk) composed(elt ast.Expr, lit *ast.CompositeLit) ast.Expr {
	w.made, w.part = true, ""
	t := w.rc.info.TypeOf(lit)
	if p, isPointer := t.Underlying().(*types.Pointer); isPointer { // &T elided
		t = p.Elem()
	}
	if fields, isStruct := t.Underlying().(*types.Struct); isStruct {
		if pair, isPair := elt.(*ast.KeyValueExpr); isPair {
			w.part = pair.Key.(*ast.Ident).Name
		} else {
			w.part = fields.Field(slices.Index(lit.Elts, elt)).Name()
		}
	}
	return lit
}

// stored follows the value e of values to the targets that are given it: the one of its index, or every one of several
// results.
func (w *useWalk) stored(e ast.Expr, targets, values []ast.Expr) {
	for i, t := range targets {
		if len(values) != len(targets) || values[i] == e {
			w.store(e, t)
		}
	}
}

// store follows e to the target t: a local, or a part of the memory of one, holds it. What is put anywhere else, code
// not followed may reach.
func (w *useWalk) store(e, t ast.Expr) {
	t = ast.Unparen(t)
	id, isName := t.(*ast.Ident)
	if typ := w.rc.info.TypeOf(t); typ != nil && (!holdsMemory(typ) || w.isOwnCancel(e, typ)) {
		return
	}
	switch root := rootIdent(w.rc.info, t); {
	case isName && w.rc.info.ObjectOf(id) == nil: // a type switch's symbol, declared where it is named, or _
		w.hold(id.Pos(), w.part)
	case root == nil || !isLocalVar(w.rc.info.ObjectOf(root)) || reference(w.rc.info, t) != nil:
		w.use.refuses("puts " + types.ExprString(e) + " in " + types.ExprString(t))
	case isName:
		w.hold(w.rc.info.ObjectOf(id).Pos(), w.part)
	default:
		w.hold(w.rc.info.ObjectOf(root).Pos(), w.partOf(t))
	}
}

// isOwnCancel reports a result of the type t that package context gives with a context it makes of e: the function that
// ends that context alone.
func (w *useWalk) isOwnCancel(e ast.Expr, t types.Type) bool {
	x, isCall := e.(*ast.CallExpr)
	if !isCall || !slices.Contains([]string{"context.CancelFunc", "context.CancelCauseFunc"}, types.TypeString(t, nil)) {
		return false
	}
	fn := callee(w.rc.info, x)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "context"
}

// partOf is the field of the local it starts from that the place t lies in; "" for an element of it.
func (w *useWalk) partOf(t ast.Expr) string {
	in := ""
	for e := ast.Unparen(t); ; e = ast.Unparen(operandOf(e)) {
		switch x := e.(type) {
		case *ast.Ident:
			return in
		case *ast.SelectorExpr:
			in = firstField(w.rc.info.Selections[x])
		default:
			in = ""
		}
	}
}

// hold records that the variable of w's code declared at at holds the value in its field part, and so do the function's
// results when it is one of them.
func (w *useWalk) hold(at token.Pos, part string) {
	w.use.to = append(w.use.to, holder{rc: w.rc, at: at, part: part})
	switch isLit, isResult := w.rc.results[at]; {
	case isLit:
		w.use.refuses("returns it from a function literal")
	case isResult:
		w.use.to = append(w.use.to, holder{rc: w.rc, kind: heldResults, part: part})
	}
}

// ranged follows e to what p ranges over it with. An iterator is a function, which the loop runs.
func (w *useWalk) ranged(e ast.Expr, p *ast.RangeStmt) {
	w.part = ""
	switch w.rc.info.TypeOf(e).Underlying().(type) {
	case *types.Chan:
		w.use.writes("receives from " + types.ExprString(e))
		return
	case *types.Signature:
		w.use.runs = true
	}
	for _, t := range []ast.Expr{p.Key, p.Value} {
		if t != nil {
			w.store(e, t)
		}
	}
}

// returned follows e, which a return statement gives: to every call of the function, but a function literal's calls are
// not known.
func (w *useWalk) returned(e ast.Expr) {
	for n := w.rc.parents[e]; n != nil; n = w.rc.parents[n] {
		if _, isLit := n.(*ast.FuncLit); isLit {
			w.use.refuses("returns " + types.ExprString(e) + " from a function literal")
			return
		}
	}
	w.use.to = append(w.use.to, holder{rc: w.rc, kind: heldResults, part: w.part})
}
