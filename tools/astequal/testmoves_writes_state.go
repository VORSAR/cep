package main

import (
	"go/ast"
	"go/types"
	"slices"
)

// A function is shared as memory is when it keeps something from one call to the next. One that names only
// package-level variables does not, as their own uses tell of that: a literal made by a call may keep what that call's
// variables hold, and a method's value its receiver.

// functionKind tells of the functions a variable holds.
type functionKind int

const (
	keepState functionKind = iota // one may keep state of its own
	runOnce                       // one that sync's Once functions made gives every caller one result; none keeps more
	keepNone                      // where one goes is of no account
)

// functionsOf is the kind of the functions that the variable v, or one whose memory v may refer to, holds.
func (r *runReader) functionsOf(v string) functionKind {
	kind, judged := r.functions[v]
	if !judged {
		kind = keepNone
		for u := range r.holding(v) {
			switch {
			case r.bindsState[u] || slices.ContainsFunc(r.makes[u], r.givesState):
				kind = keepState
			case r.bindsOnce[u]:
				kind = min(kind, runOnce)
			}
		}
		r.functions[v] = kind
	}
	return kind
}

// binds records what the node n of the initialiser of the variable name gives it, that is not called there: a function
// that runs once, or one that may keep state.
func (r *runReader) binds(name string, info *types.Info, n ast.Node) {
	if call, isCall := n.(*ast.CallExpr); isCall && isOnceCall(info, call) {
		r.bindsOnce[name] = true
	} else {
		r.bindsState[name] = r.bindsState[name] || r.bindsMore(info, n)
	}
}

// bindsMore reports that the node n may give a function that keeps state, other than by a call of a module function: it
// is a method's value, or a call of any other function that may give one.
func (r *runReader) bindsMore(info *types.Info, n ast.Node) bool {
	switch n := n.(type) {
	case *ast.SelectorExpr:
		sel := info.Selections[n]
		return sel != nil && sel.Kind() == types.MethodVal && mayHoldFunction(info.TypeOf(n))
	case *ast.CallExpr:
		tv, fn := info.Types[ast.Unparen(n.Fun)], callee(info, n)
		return !tv.IsType() && !tv.IsBuiltin() && (fn == nil || !r.inModule(fn) || isInterfaceMethod(fn)) &&
			mayHoldFunction(info.TypeOf(n))
	}
	return false
}

// givesState reports that a call of the module function key may give a function that keeps state: in its own code, or
// in that of a function it names.
func (r *runReader) givesState(key string) bool {
	seen := map[string]bool{}
	for queue := []string{key}; len(queue) > 0; queue = queue[1:] {
		rc := r.codeOf(queue[0])
		if seen[queue[0]] || rc == nil {
			continue
		}
		seen[queue[0]] = true
		if _, isFunc := rc.obj.(*types.Func); isFunc && r.closesOver(rc) {
			return true
		}
		queue = append(queue, rc.uses...)
	}
	return false
}

// closesOver reports that rc's code makes a function that may keep state.
func (r *runReader) closesOver(rc *runCode) bool {
	keeps := false
	called := map[ast.Expr]bool{}
	ast.Inspect(rc.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			called[ast.Unparen(x.Fun)] = true
		case *ast.FuncLit:
			keeps = keeps || rc.literalKeeps(x)
		}
		e, isExpr := n.(ast.Expr)
		keeps = keeps || isExpr && !called[e] && r.bindsMore(rc.info, n)
		return true
	})
	return keeps
}

// literalKeeps reports that the function literal lit uses a local or a parameter declared outside it that it may
// change: one that some literal sets or whose address the code takes, or that may hold a reference.
func (rc *runCode) literalKeeps(lit *ast.FuncLit) bool {
	taken := addressed(rc.info, rc.body)
	keeps := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, isName := n.(*ast.Ident)
		if !isName || keeps {
			return true
		}
		obj := rc.info.Uses[id]
		if isLocalVar(obj) && (obj.Pos() < lit.Pos() || obj.Pos() > lit.End()) {
			keeps = holdsMemory(obj.Type()) || slices.Contains(taken, obj) || rc.isSetInLiteral(obj)
		}
		return true
	})
	return keeps
}

// isSetInLiteral reports that a function literal of rc's, in which the local obj is not declared, sets it.
func (rc *runCode) isSetInLiteral(obj types.Object) bool {
	return slices.ContainsFunc(rc.locals[obj.Pos()], func(id *ast.Ident) bool {
		if !isAssigned(rc.parents[id], id) {
			return false
		}
		for n := rc.parents[id]; n != nil; n = rc.parents[n] {
			if lit, isLit := n.(*ast.FuncLit); isLit && (obj.Pos() < lit.Pos() || obj.Pos() > lit.End()) {
				return true
			}
		}
		return false
	})
}

// mayHoldFunction reports a type whose values may hold a function: an interface may, but for an error.
func mayHoldFunction(t types.Type) bool {
	seen := map[types.Type]bool{}
	for queue := []types.Type{t}; len(queue) > 0; queue = queue[1:] {
		at := types.Unalias(queue[0])
		if seen[at] || isErrorType(at) || isHandle(at) {
			continue
		}
		seen[at] = true
		switch u := at.Underlying().(type) {
		case *types.Signature, *types.Interface:
			return true
		case *types.Struct:
			for f := range u.Fields() {
				queue = append(queue, f.Type())
			}
		case *types.Tuple:
			for v := range u.Variables() {
				queue = append(queue, v.Type())
			}
		default:
			queue = append(queue, elementTypes(at)...)
		}
	}
	return false
}
