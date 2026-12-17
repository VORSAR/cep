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
	held
	trail
}

// trail is the way back of heldBehind and heldByArgs to what made the memory that the value was put in.
type trail struct {
	from   ast.Expr // the reference
	levels int      // the references from it to that memory, itself among them
	by     *runCode // the code that put the value there
	how    string   // how it did
}

type holderKind int

const (
	heldValue   holderKind = iota // the local or the parameter at holds it
	heldResults                   // rc's results hold it
	heldByFunc                    // the functions the local or the parameter at may be are given it
	heldBehind                    // the memory that the reference from leads to holds it
	heldByArgs                    // so does the memory that each argument given to the parameter at leads to
)

// held is how a value lies in what holds it.
type held struct {
	part string // the field of the held struct, or of the one it points to, that holds it; "" for any part
	// depth counts the pointers, slices and maps to go through to memory the code made before the one that leads to the
	// value, or fewer: what is written in that memory is no write of the variable's.
	depth int
	funcs functionKind // the functions the value holds
}

// mostDepth is the greatest depth told apart: deeper counts as that.
const mostDepth = 6

// behind is h seen from a reference to what holds it.
func (h held) behind() held {
	h.depth = min(h.depth+1, mostDepth)
	return h
}

// copied is h seen from new memory that the elements of what holds it are put in.
func (h held) copied() held { return held{depth: max(h.depth, 1), funcs: h.funcs} }

// anywhere is h with no more known of where the value lies.
func (h held) anywhere() held { return held{funcs: h.funcs} }

// in reports a type whose values may hold the value.
func (h held) in(t types.Type) bool { return !isHandle(t) && holdsReferences(t, h.funcs != keepNone) }

// valueUse is where following a value from one expression ends: in the other holders to, and how when a use is a write
// or may be one.
type valueUse struct {
	how     string
	assigns bool // it is an assignment
	whole   bool // the write is of the variable itself, not of what it refers to
	runs    bool // the value is a function, or holds one, that the code runs
	to      []holder
}

// writes records a write.
func (u *valueUse) writes(how string) { u.how = how }

// refuses records a use this check does not understand, unless the use is known to write.
func (u *valueUse) refuses(how string) {
	if u.how == "" {
		u.how = how
	}
}

// valueAt is an expression and how the value that is followed lies in its own.
type valueAt struct {
	expr ast.Expr
	held
}

// useWalk follows one value outwards, from an expression to what holds it.
type useWalk struct {
	held // how the value lies in the expression's
	r    *runReader
	rc   *runCode
	use  *valueUse
	copy bool // the value is an error no code can change (isFixedVar)
	own  bool // the expression, when it names a place, names one in memory the code made
}

// useOf follows the value that lies as in says in the expression start of rc.
func (r *runReader) useOf(rc *runCode, start ast.Expr, in held) *valueUse {
	key := valueAt{start, in}
	if use := r.followed[key]; use != nil {
		return use
	}
	use := &valueUse{}
	r.followed[key] = use
	w := &useWalk{r: r, rc: rc, use: use, held: in, own: true}
	if id, ok := start.(*ast.Ident); ok && isPackageVar(rc.info.ObjectOf(id)) {
		w.own, w.copy = false, r.isFixedVar(varName(rc.info.ObjectOf(id)))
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
	if t := w.rc.info.TypeOf(e); w.copy || t != nil && !w.in(t) {
		return nil
	}
	next := w.valueStep(e, parent)
	w.own = true // a value is no place
	return next
}

// deref takes w behind the reference that its expression is.
func (w *useWalk) deref() { w.own, w.depth = w.depth > 0, max(w.depth-1, 0) }

// address takes w from a place to its address.
func (w *useWalk) address() {
	if w.own {
		w.held = w.behind()
	}
}

// partStep is step for the expressions that name e itself, a part of it, its address or a method of it: each reaches
// the variable's own memory even when e's value is no reference.
func (w *useWalk) partStep(e ast.Expr, parent ast.Node) (next ast.Expr, isPart bool) {
	switch p := parent.(type) {
	case *ast.ParenExpr:
		return p, true
	case *ast.StarExpr:
		w.deref()
		return p, true
	case *ast.SelectorExpr:
		return w.selected(e, p), true
	case *ast.UnaryExpr:
		return w.unary(e, p), true
	case *ast.IndexExpr:
		return p, w.indexes(e, p.X)
	case *ast.SliceExpr:
		return p, w.cuts(e, p.X)
	}
	return nil, false
}

// indexes takes w to an element of e, when that is the value x that is indexed: behind a slice, a map or a pointer.
func (w *useWalk) indexes(e, x ast.Expr) bool {
	if e == x && !isArray(w.rc.info.TypeOf(e)) {
		w.deref()
	}
	return e == x
}

// cuts takes w to a slice of e, when that is the value x that is cut: of an array, its address.
func (w *useWalk) cuts(e, x ast.Expr) bool {
	if e == x && isArray(w.rc.info.TypeOf(e)) {
		w.address()
	}
	return e == x
}

// isArray reports an array type.
func isArray(t types.Type) bool {
	_, ok := t.Underlying().(*types.Array)
	return ok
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

// assigned judges an assignment of the place e: of the variable or of memory behind it, or of memory the code made,
// which is no write of it.
func (w *useWalk) assigned(e ast.Expr) {
	w.use.assigns = true
	if w.own {
		return
	}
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
		w.address()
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
	path := sel.Index()
	if sel.Kind() != types.FieldVal {
		path = path[:len(path)-1]
	}
	t := sel.Recv()
	if len(path) > 0 {
		if w.part != "" && w.part != firstField(sel) {
			return nil // another field than the one that holds the value
		}
		t = w.fields(t, path)
	}
	if sel.Kind() == types.FieldVal {
		return p
	}
	return w.method(e, p, t)
}

// fields takes w along the path of fields from a value of type t, behind each pointer on the way, to the last one's
// value, whose type it gives.
func (w *useWalk) fields(t types.Type, path []int) types.Type {
	w.part = ""
	for _, i := range path {
		if p, isPointer := t.Underlying().(*types.Pointer); isPointer {
			w.deref()
			t = p.Elem()
		}
		t = t.Underlying().(*types.Struct).Field(i).Type()
	}
	return t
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
			w.put(held{depth: w.behind().depth, funcs: w.funcs}, e, p.X, p.X)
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
	w.part = ""
	t := w.rc.info.TypeOf(lit)
	if p, isPointer := t.Underlying().(*types.Pointer); isPointer { // &T elided
		w.held, t = w.behind(), p.Elem()
	}
	switch t := t.Underlying().(type) {
	case *types.Slice, *types.Map:
		w.held = w.behind()
	case *types.Struct:
		w.part = t.Field(w.fieldOf(elt, lit, t)).Name()
	}
	return lit
}

// fieldOf is the index of the field of the struct t that the element elt of lit is given to, or of the embedded field
// whose own field it is.
func (w *useWalk) fieldOf(elt ast.Expr, lit *ast.CompositeLit, t *types.Struct) int {
	pair, isPair := elt.(*ast.KeyValueExpr)
	if !isPair {
		return slices.Index(lit.Elts, elt)
	}
	field := w.rc.info.Uses[pair.Key.(*ast.Ident)]
	_, path, _ := types.LookupFieldOrMethod(t, true, field.Pkg(), field.Name())
	return path[0]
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

// store follows e to the target t: a local, a part of the memory of one, or memory that one leads to (put) holds it.
// What is put anywhere else, code not followed may reach.
func (w *useWalk) store(e, t ast.Expr) {
	t = ast.Unparen(t)
	if typ := w.rc.info.TypeOf(t); typ != nil && (!w.in(typ) || w.isOwnCancel(e, typ)) {
		return
	}
	id, isName := t.(*ast.Ident)
	root, behind := rootIdent(w.rc.info, t), reference(w.rc.info, t)
	switch {
	case isName && w.rc.info.ObjectOf(id) == nil: // a type switch's symbol, declared where it is named, or _
		w.hold(id.Pos(), w.held)
	case behind != nil:
		w.put(held{part: partOf(w.rc.info, t, behind), depth: w.behind().depth, funcs: w.funcs}, e, t, behind)
	case root == nil || !isLocalVar(w.rc.info.ObjectOf(root)):
		w.use.refuses("puts " + types.ExprString(e) + " in " + types.ExprString(t))
	case isName:
		w.hold(w.rc.info.ObjectOf(id).Pos(), w.held)
	default:
		w.hold(w.rc.info.ObjectOf(root).Pos(), held{part: partOf(w.rc.info, t, nil), depth: w.depth, funcs: w.funcs})
	}
}

// put follows e, which the code puts in the place t, to the memory there, which the reference behind leads to and holds
// it as in says.
func (w *useWalk) put(in held, e, t, behind ast.Expr) {
	how := "puts " + types.ExprString(e) + " in " + types.ExprString(t)
	if t != behind && passesEmbedded(w.rc.info, t, behind) {
		w.use.refuses(how)
		return
	}
	w.use.to = append(w.use.to, holder{rc: w.rc, kind: heldBehind, held: in, trail: trail{behind, 1, w.rc, how}})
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

// partOf is the field that the place t lies in: of the local it starts from, or of the struct that the reference from
// leads to, when it is not nil; "" for an element of either.
func partOf(info *types.Info, t, from ast.Expr) string {
	in := ""
	for e := ast.Unparen(t); e != from; e = ast.Unparen(operandOf(e)) {
		switch x := e.(type) {
		case *ast.Ident:
			return in
		case *ast.SelectorExpr:
			in = firstField(info.Selections[x])
		default:
			in = ""
		}
		if operandOf(e) == from {
			break
		}
	}
	return in
}

// hold records that the variable of w's code declared at at holds the value as in says.
func (w *useWalk) hold(at token.Pos, in held) {
	w.use.to = append(w.use.to, holder{rc: w.rc, at: at, held: in})
}

// ranged follows e to what p ranges over it with: its elements. An iterator is a function, which the loop runs.
func (w *useWalk) ranged(e ast.Expr, p *ast.RangeStmt) {
	w.part = ""
	switch w.rc.info.TypeOf(e).Underlying().(type) {
	case *types.Chan:
		w.use.writes("receives from " + types.ExprString(e))
		return
	case *types.Signature:
		w.use.runs, w.held = true, w.anywhere()
	case *types.Array:
	default:
		w.deref()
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
	w.use.to = append(w.use.to, holder{rc: w.rc, kind: heldResults, held: w.held})
}
