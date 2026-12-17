package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// A value put in memory that a reference leads to, as an element of a map or a field behind a pointer, is reached by
// all that refers to that memory: not by the name it was put there by alone. Each reference to it was copied from the
// expression that made it. So the reference is traced back to that, through the locals, the parameters, the fields and
// the results that gave it, and the value is followed on from there. What is traced to anything else is refused.

// behind traces the reference h.from, which leads to memory that holds the value, one step back.
func (f *following) behind(h holder) {
	switch x := ast.Unparen(h.from).(type) {
	case *ast.Ident:
		f.behindName(h, x)
	case *ast.SelectorExpr:
		f.behindField(h, x)
	case *ast.CallExpr:
		f.behindCall(h, x)
	case *ast.CompositeLit:
		f.made(h, x)
	case *ast.UnaryExpr:
		f.behindAddress(h, x)
	case *ast.SliceExpr:
		if isArray(h.rc.info.TypeOf(x.X)) {
			f.place(h.inside(), x.X)
			return
		}
		f.trace(h, h.rc, x.X)
	case *ast.TypeAssertExpr:
		f.trace(h, h.rc, x.X)
	case *ast.StarExpr:
		f.trace(h.outside(), h.rc, x.X)
	default:
		f.lost(h)
	}
}

// lost records that the memory h's value was put in is not traced to what made it.
func (f *following) lost(h holder) { f.use(h.by, &valueUse{how: h.how}) }

// outside is h seen from a reference to the memory that h is seen from.
func (h holder) outside() holder {
	h.held, h.levels = h.behind(), h.levels+1
	return h
}

// inside is h seen from the memory that the reference h is seen from leads to.
func (h holder) inside() holder {
	h.depth, h.levels = max(h.depth-1, 0), h.levels-1
	return h
}

// made follows the value from the expression x, which made the memory that holds it.
func (f *following) made(h holder, x ast.Expr) { f.use(h.rc, f.tc.r.useOf(h.rc, x, h.held)) }

// trace traces h on to the reference from in rc.
func (f *following) trace(h holder, rc *runCode, from ast.Expr) {
	if !f.tc.has[rc] || h.levels > mostDepth {
		f.lost(h)
		return
	}
	h.rc, h.at, h.kind, h.from = rc, token.NoPos, heldBehind, from
	f.comesTo(h)
}

// behindName is behind for a name.
func (f *following) behindName(h holder, x *ast.Ident) {
	obj := h.rc.info.ObjectOf(x)
	if _, isNil := obj.(*types.Nil); isNil {
		return
	}
	if !isLocalVar(obj) {
		f.lost(h)
		return
	}
	f.behindLocal(h, obj.Pos())
}

// behindLocal is behind for the local or the parameter declared at at: it holds the value, and so does what gave it
// its own.
func (f *following) behindLocal(h holder, at token.Pos) {
	f.comesTo(holder{rc: h.rc, at: at, held: h.held})
	if h.rc.params[at] {
		h.at, h.kind, h.from = at, heldByArgs, nil
		f.comesTo(h)
	}
	values, all := h.rc.sources(at)
	if !all {
		f.lost(h)
	}
	for _, value := range values {
		f.trace(h, h.rc, value)
	}
}

// behindArgs traces the parameter h to what each call of its function gives it.
func (f *following) behindArgs(h holder) {
	isCalled := false
	f.args(h, func(rc *runCode, arg ast.Expr, packed bool) {
		isCalled = true
		if !packed { // else in a slice that the call makes
			f.trace(h, rc, arg)
		}
	}, func(rc *runCode, recv ast.Expr) {
		isCalled = true
		in := h.inside()
		in.rc = rc
		f.place(in, recv)
	})
	if !isCalled {
		f.lost(h)
	}
}

// behindAddress is behind for an address: of a literal, which made the memory, or of a place.
func (f *following) behindAddress(h holder, x *ast.UnaryExpr) {
	_, isLit := ast.Unparen(x.X).(*ast.CompositeLit)
	switch {
	case x.Op != token.AND:
		f.lost(h)
	case isLit:
		f.made(h, x)
	default:
		f.place(h.inside(), x.X)
	}
}

// place traces the place p of h's code, whose own value holds the followed one as h says: in the memory of a local, or
// in memory that a reference leads to.
func (f *following) place(h holder, p ast.Expr) {
	info := h.rc.info
	p = ast.Unparen(p)
	root, from := rootIdent(info, p), reference(info, p)
	if _, isName := p.(*ast.Ident); !isName {
		h.part = partOf(info, p, from)
	}
	switch {
	case passesEmbedded(info, p, from), from == nil && (root == nil || !isLocalVar(info.ObjectOf(root))):
		f.lost(h)
	case from == nil && h.levels == 0: // the local itself is the memory
		f.comesTo(holder{rc: h.rc, at: info.ObjectOf(root).Pos(), held: h.held})
	case from == nil:
		f.behindLocal(h, info.ObjectOf(root).Pos())
	case isStruct(info.TypeOf(from)): // the result of a call, a copy
		f.trace(h, h.rc, from)
	default:
		f.trace(h.outside(), h.rc, from)
	}
}

// isStruct reports a struct or an array type.
func isStruct(t types.Type) bool {
	_, ok := t.Underlying().(*types.Struct)
	return ok || isArray(t)
}

// passesEmbedded reports that the place p is reached from the reference from, or from its variable when that is nil,
// through an embedded pointer, which no expression names.
func passesEmbedded(info *types.Info, p, from ast.Expr) bool {
	for e := ast.Unparen(p); e != nil; e = ast.Unparen(operandOf(e)) {
		if sel, isSel := e.(*ast.SelectorExpr); isSel && info.Selections[sel] != nil && passesPointer(info.Selections[sel]) {
			return true
		}
		if operandOf(e) == nil || operandOf(e) == from {
			break
		}
	}
	return false
}

// behindField is behind for a field: the struct that has it holds the value, and so does all that the code gives the
// field of any struct of its type.
func (f *following) behindField(h holder, x *ast.SelectorExpr) {
	sel := h.rc.info.Selections[x]
	if sel == nil || sel.Kind() != types.FieldVal {
		f.lost(h)
		return
	}
	f.place(h, x)
	given := 0
	for _, rc := range f.tc.code {
		values, all := rc.fieldValues(sel.Obj().(*types.Var).Origin().Pos())
		if !all {
			f.lost(h)
		}
		for _, value := range values {
			given++
			f.trace(h, rc, value)
		}
	}
	if given == 0 {
		f.lost(h)
	}
}

// behindCall is behind for a call: what it returns leads to the memory, or it made it.
func (f *following) behindCall(h holder, x *ast.CallExpr) {
	fn, tv := callee(h.rc.info, x), h.rc.info.Types[ast.Unparen(x.Fun)]
	switch {
	case tv.IsType() && h.in(h.rc.info.TypeOf(x.Args[0])):
		f.trace(h, h.rc, x.Args[0])
	case tv.IsType(), fn != nil && slices.Contains(copyingFuncs, fn.FullName()):
		f.made(h, x)
	case tv.IsBuiltin():
		f.behindBuiltin(h, x)
	case fn != nil && f.tc.r.inModule(fn):
		f.behindResults(h, fn)
	default:
		f.lost(h)
	}
}

// behindBuiltin is behind for a call of a built-in function.
func (f *following) behindBuiltin(h holder, x *ast.CallExpr) {
	switch types.ExprString(x.Fun) {
	case "append":
		f.made(h, x)
		f.trace(h, h.rc, x.Args[0])
	case "make", "new":
		f.made(h, x)
	default:
		f.lost(h)
	}
}

// behindResults traces h to what each function that a call of fn may run returns.
func (f *following) behindResults(h holder, fn *types.Func) {
	run := f.tc.r.runBy(fn)
	if len(run) == 0 {
		f.lost(h)
	}
	for _, fn := range run {
		rc := f.tc.r.codeOf(f.tc.r.k.key(fn))
		if rc == nil {
			f.lost(h)
			continue
		}
		for _, result := range rc.returns {
			if t := rc.info.TypeOf(result); t != nil && h.in(t) {
				f.trace(h, rc, result)
			}
		}
	}
}

// fieldValues are the values the code gives the field declared at at; all is false when the code may give it another.
func (rc *runCode) fieldValues(at token.Pos) (values []ast.Expr, all bool) {
	if rc.fields == nil {
		rc.fields, rc.unread = map[token.Pos][]ast.Expr{}, map[token.Pos]bool{}
		ast.Inspect(rc.body, func(n ast.Node) bool {
			rc.givesFields(n)
			return true
		})
	}
	return rc.fields[at], !rc.unread[at]
}

// givesFields records the fields that the node n gives a value: in a literal, or by an assignment. One whose address
// it takes, or that gets one of several results, may be given any.
func (rc *runCode) givesFields(n ast.Node) {
	switch n := n.(type) {
	case *ast.CompositeLit:
		rc.literalFields(n)
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			rc.unread[rc.fieldAt(n.X)] = true
		}
	case *ast.CallExpr:
		if sel, isSel := ast.Unparen(n.Fun).(*ast.SelectorExpr); isSel && byPointer(rc.info.Selections[sel]) {
			rc.unread[rc.fieldAt(sel.X)] = true
		}
	}
	targets, values := pairedTargets(n)
	for i, t := range targets {
		rc.fields[rc.fieldAt(t)] = append(rc.fields[rc.fieldAt(t)], values[i])
	}
	if len(targets) == 0 {
		for _, t := range allTargets(n) {
			rc.unread[rc.fieldAt(t)] = true
		}
	}
}

// byPointer reports a method of a pointer that is called on a value, whose address it gets.
func byPointer(sel *types.Selection) bool {
	return sel != nil && sel.Kind() == types.MethodVal && !isPointer(sel.Recv()) && !types.IsInterface(sel.Recv()) &&
		isPointer(sel.Obj().(*types.Func).Signature().Recv().Type())
}

// literalFields records the fields that the literal lit of a struct gives a value.
func (rc *runCode) literalFields(lit *ast.CompositeLit) {
	t := rc.info.TypeOf(lit).Underlying()
	if p, isPointer := t.(*types.Pointer); isPointer {
		t = p.Elem().Underlying()
	}
	fields, isStruct := t.(*types.Struct)
	if !isStruct {
		return
	}
	for i, elt := range lit.Elts {
		if pair, isPair := elt.(*ast.KeyValueExpr); isPair {
			at := rc.info.Uses[pair.Key.(*ast.Ident)].(*types.Var).Origin().Pos()
			rc.fields[at] = append(rc.fields[at], pair.Value)
		} else {
			at := fields.Field(i).Origin().Pos()
			rc.fields[at] = append(rc.fields[at], elt)
		}
	}
}

// fieldAt is where the field that the expression e selects is declared; NoPos for another expression or none.
func (rc *runCode) fieldAt(e ast.Expr) token.Pos {
	if e == nil {
		return token.NoPos
	}
	sel, isSel := ast.Unparen(e).(*ast.SelectorExpr)
	if !isSel || rc.info.Selections[sel] == nil || rc.info.Selections[sel].Kind() != types.FieldVal {
		return token.NoPos
	}
	return rc.info.Selections[sel].Obj().(*types.Var).Origin().Pos()
}
