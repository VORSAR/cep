package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// A text given to production code that opens nothing is text, not a path, unless the code keeps it: in a variable of
// its package, in what its caller gave it, in the environment. Other code may then open it. What the code returns is
// followed on in the moved code.

// onlyReads reports a production function of the module that opens nothing, by itself or through what it calls, and
// keeps no text it is given but in its results.
func (r *textReader) onlyReads(fn *types.Func) bool {
	if reads, judged := r.readers[fn]; judged {
		return reads
	}
	r.readers[fn] = r.run.inModule(fn) && !isTestFileObject(r.c, fn) && !r.mayOpen(fn) &&
		!codeReached(r.run, fn, r.keepsText)
	return r.readers[fn]
}

// keepsText reports whether the code may keep a text it is given, judged once.
func (r *textReader) keepsText(rc *runCode) bool {
	keeps, judged := r.keepers[rc]
	if !judged {
		keeps = (&textKeeper{r.run, rc}).keeps()
		r.keepers[rc] = keeps
	}
	return keeps
}

// codeReached reports whether is holds for some code that the module's function fn reaches, through an interface too.
func codeReached(r *runReader, fn *types.Func, is func(*runCode) bool) bool {
	seen := map[string]bool{}
	for used := []types.Object{fn}; len(used) > 0; {
		var next []types.Object
		for _, obj := range used {
			for _, m := range r.mayRun(obj) {
				code := r.reachedOnce(r.k.key(m), seen)
				if slices.ContainsFunc(code, is) {
					return true
				}
				for _, rc := range code {
					next = append(next, rc.interfaceCalls()...)
				}
			}
		}
		used = next
	}
	return false
}

// textKeeper judges whether one function's code keeps a text it is given.
type textKeeper struct {
	run *runReader
	rc  *runCode
}

// keeps reports whether the code stores or sends a text in memory it did not make itself, or calls what may.
func (k *textKeeper) keeps() bool {
	found := false
	ast.Inspect(k.rc.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt, *ast.RangeStmt:
			found = found || slices.ContainsFunc(allTargets(n), k.isOthers)
		case *ast.SendStmt:
			found = found || !k.isFresh(x.Chan)
		case *ast.CallExpr:
			found = found || k.mayKeep(x)
		}
		return !found
	})
	return found
}

// isOthers reports a place, which may hold text, in memory that the code did not make: a variable of a package, or a
// part of what a parameter refers to.
func (k *textKeeper) isOthers(place ast.Expr) bool {
	if place == nil {
		return false // a range's, when it has none
	}
	if t := k.rc.info.TypeOf(place); t != nil && !holdsText(t) {
		return false
	}
	id := rootIdent(k.rc.info, place)
	if id == nil {
		return true
	}
	if obj := k.rc.info.ObjectOf(id); obj != nil && !isLocalVar(obj) {
		return true
	}
	return id.End() != ast.Unparen(place).End() && !k.isFresh(id)
}

// isFresh reports a value whose memory the code makes: a literal, a new one, a variable without a value, or a local
// given nothing else. A parameter's and a receiver's are the caller's.
func (k *textKeeper) isFresh(e ast.Expr) bool {
	info := k.rc.info
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit, *ast.BasicLit:
		return true
	case *ast.UnaryExpr:
		return x.Op == token.AND && k.isFresh(x.X)
	case *ast.CallExpr:
		return isBuiltinCall(info, x, "make", "new") || isBuiltinCall(info, x, "append") && k.isFresh(x.Args[0])
	case *ast.Ident:
		return info.Types[x].IsNil() || k.isFreshLocal(info.ObjectOf(x))
	}
	return false
}

// isFreshLocal reports a local that the code declares and gives only memory it makes.
func (k *textKeeper) isFreshLocal(obj types.Object) bool {
	return obj != nil && declaredIn(k.rc)[obj.Pos()] && k.givenFresh(obj)
}

// givenFresh reports a local that the code gives only memory it makes.
func (k *textKeeper) givenFresh(obj types.Object) bool {
	fresh := true
	ast.Inspect(k.rc.body, func(n ast.Node) bool {
		targets, values := pairedTargets(n)
		at := append(named(targets, k.rc.info.Uses, obj), named(targets, k.rc.info.Defs, obj)...)
		for _, i := range at {
			if call, isCall := ast.Unparen(values[i]).(*ast.CallExpr); isCall && isBuiltinCall(k.rc.info, call, "append") &&
				len(named(call.Args[:1], k.rc.info.Uses, obj)) == 1 { // s = append(s, …)
				continue
			}
			fresh = fresh && k.isFresh(values[i])
		}
		if len(at) == 0 && len(named(allTargets(n), k.rc.info.Uses, obj))+len(named(allTargets(n), k.rc.info.Defs, obj)) > 0 {
			fresh = false // a part of a value, or one of several results
		}
		return fresh
	})
	return fresh
}

// declaredIn are the places of the locals the code declares, but for the parameters of its function literals.
func declaredIn(rc *runCode) map[token.Pos]bool {
	declared := map[token.Pos]bool{}
	ast.Inspect(rc.body, func(n ast.Node) bool { // a literal is visited before the names it holds
		switch x := n.(type) {
		case *ast.FuncLit:
			for _, param := range fieldObjects(rc.info, x.Type.Params) {
				declared[param.Pos()] = false
			}
		case *ast.Ident:
			if obj := rc.info.Defs[x]; obj != nil {
				if _, isParam := declared[obj.Pos()]; !isParam {
					declared[obj.Pos()] = true
				}
			}
		}
		return true
	})
	return declared
}

// textPackages are the packages of the standard library whose functions keep no text but in their results.
var textPackages = []string{"bytes", "cmp", "errors", "maps", "math", "math/bits", "path", "path/filepath",
	"slices", "sort", "strconv", "strings", "time", "unicode", "unicode/utf8"}

// mayKeep reports a call that may keep a text it is given: of a function this check does not see, or of a library's
// with a text beside memory the code did not make, where it may put it.
func (k *textKeeper) mayKeep(call *ast.CallExpr) bool {
	info := k.rc.info
	fun := info.Types[ast.Unparen(call.Fun)]
	fn := callee(info, call)
	switch {
	case isBuiltinCall(info, call, "copy"):
		return holdsText(elementType(info.TypeOf(call.Args[0]))) && !k.isFresh(call.Args[0])
	case fun.IsType(), fun.IsBuiltin():
		return false
	case fn == nil:
		return !k.isOwnLiteral(call.Fun)
	}
	if slices.ContainsFunc(call.Args, k.isOthersFunction) {
		return true
	}
	return fn.Pkg() != nil && !k.run.inModule(fn) && !keepsNoText(fn) &&
		slices.ContainsFunc(call.Args, func(e ast.Expr) bool { return holdsText(info.TypeOf(e)) }) &&
		!k.writesToOwn(call, fn)
}

// keepsNoText reports a function of a library that keeps a text only in its results.
func keepsNoText(fn *types.Func) bool {
	at, name := fn.Pkg().Path(), fn.FullName()
	switch {
	case at == "regexp", name == "io.ReadAll", name == "fmt.Errorf", strings.HasPrefix(name, "fmt.Sprint"):
		return true
	case name == "maps.Copy", name == "maps.Insert", fn.Signature().Recv() != nil:
		return false
	}
	return slices.Contains(textPackages, at)
}

// writesToOwn reports a call that puts what it is given in memory the code made: a method's receiver, or the writer
// that a function of fmt or io takes first.
func (k *textKeeper) writesToOwn(call *ast.CallExpr, fn *types.Func) bool {
	if fn.Signature().Recv() == nil {
		return (fn.Pkg().Path() == "fmt" || fn.Pkg().Path() == "io") && k.isFresh(call.Args[0])
	}
	sel, isSel := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	return isSel && k.isFresh(sel.X)
}

// isOthersFunction reports a function value that the code is given: what it is called with reaches code this check does
// not see.
func (k *textKeeper) isOthersFunction(e ast.Expr) bool {
	t := k.rc.info.TypeOf(e)
	if t == nil {
		return false
	}
	_, isFunc := t.Underlying().(*types.Signature)
	return isFunc && callee(k.rc.info, &ast.CallExpr{Fun: e}) == nil && !k.isOwnLiteral(e)
}

// isOwnLiteral reports a function value that is a literal of the code.
func (k *textKeeper) isOwnLiteral(fun ast.Expr) bool {
	switch x := ast.Unparen(fun).(type) {
	case *ast.FuncLit:
		return true
	case *ast.Ident:
		values, all := givenValues(k.rc.info, k.rc.body, k.rc.info.ObjectOf(x))
		return all && !slices.ContainsFunc(values, func(v ast.Expr) bool {
			_, isLit := ast.Unparen(v).(*ast.FuncLit)
			_, isNone := v.(*ast.BasicLit)
			return !isLit && !isNone
		})
	}
	return false
}

// elementType is the type of the elements of the list t; t itself for another type.
func elementType(t types.Type) types.Type {
	if list, isList := t.Underlying().(*types.Slice); isList {
		return list.Elem()
	}
	return t
}
