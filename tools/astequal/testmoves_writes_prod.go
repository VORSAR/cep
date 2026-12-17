package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
)

// A production function is judged by its own code, not by what each test hands it: the package-level variables its
// assignments start from, and the parameters they lie behind, through its locals and the production functions it calls.
// What it hands the standard library is not followed (a sync.Pool's Get and Put among it).

// behindWrite is a write behind a reference, with the types of the memory it may change (regionsBehind).
type behindWrite struct {
	ref     ast.Expr
	regions []types.Type
}

// ownWrites are the package-level variables a production function's own code writes, itself or behind the variable.
func (r *runReader) ownWrites(rc *runCode) map[string]bool {
	vars := map[string]bool{}
	for _, target := range rc.targets {
		if root := rc.root(target); isPackageVar(root) && reference(rc.info, target) == nil {
			vars[varName(root)] = true
		}
	}
	for _, w := range r.writtenBehind(rc) {
		for _, obj := range rc.origins(w.ref) {
			if isPackageVar(obj) {
				maps.Copy(vars, r.changed(r.holding(varName(obj)), w.regions, false))
			}
		}
	}
	return vars
}

// writtenBehind are a function's own writes behind references: its assignments', those of the built-ins that write (an
// append only past a slice cut short), and those of the module functions it calls behind what it gives them.
func (r *runReader) writtenBehind(rc *runCode) []behindWrite {
	var writes []behindWrite
	for _, target := range rc.targets {
		if ref := reference(rc.info, target); ref != nil {
			writes = append(writes, behindWrite{target, regionsBehind(rc.info.TypeOf(ref))})
		}
	}
	for _, x := range rc.calls {
		if rc.writesBuiltin(x) {
			_, isCut := ast.Unparen(x.Args[0]).(*ast.SliceExpr)
			if isCut || !isBuiltinCall(rc.info, x, "append") {
				writes = append(writes, behindWrite{x.Args[0], regionsBehind(rc.info.TypeOf(x.Args[0]))})
			}
			continue
		}
		writes = append(writes, r.writtenByCallee(rc, x)...)
	}
	return writes
}

// writtenByCallee are the writes of the module function x calls behind its receiver and its arguments.
func (r *runReader) writtenByCallee(rc *runCode, x *ast.CallExpr) []behindWrite {
	fn := callee(rc.info, x)
	if fn == nil || !r.inModule(fn) {
		return nil
	}
	var writes []behindWrite
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && fn.Signature().Recv() != nil {
		writes = append(writes, behindWrite{sel.X, r.writesBehind(fn, -1)})
	}
	for i, arg := range x.Args {
		if !rc.keepsFromCallee(arg) {
			writes = append(writes, behindWrite{arg, r.writesBehind(fn, i)})
		}
	}
	return slices.DeleteFunc(writes, func(w behindWrite) bool { return len(w.regions) == 0 })
}

// origins are the variables a value or a place starts from, a local followed through what the code assigns it.
func (rc *runCode) origins(e ast.Expr) []types.Object {
	var found []types.Object
	for queue := []types.Object{rc.root(e)}; len(queue) > 0; queue = queue[1:] {
		obj := queue[0]
		if obj == nil || rc.own[obj] || slices.Contains(found, obj) {
			continue
		}
		found = append(found, obj)
		for _, s := range rc.stores {
			id, isName := ast.Unparen(s.target).(*ast.Ident)
			if isName && !s.into && rc.info.ObjectOf(id) == obj && sharesMemory(obj.Type()) {
				queue = append(queue, rc.root(s.value))
			}
		}
	}
	return found
}

// inModule reports an object a module file declares.
func (r *runReader) inModule(obj types.Object) bool {
	return r.c.files[r.c.fset.Position(obj.Pos()).Filename] != nil
}

// writesBehind are the types of the memory a module function, or any module method of an interface method's name,
// writes behind its parameter i, -1 its receiver; a function that calls itself is judged by the rest of its code.
func (r *runReader) writesBehind(fn *types.Func, i int) []types.Type {
	if isInterfaceMethod(fn) {
		var regions []types.Type
		for _, m := range r.named[fn.Name()] {
			if mayImplement(m, fn) {
				regions = append(regions, r.writesBehind(m, i)...)
			}
		}
		return regions
	}
	fn = fn.Origin()
	at := fmt.Sprint(r.k.key(fn), " ", i)
	if regions, judged := r.behind[at]; judged {
		return regions
	}
	r.behind[at] = nil
	rc, param := r.codeOf(r.k.key(fn)), paramOf(fn, i)
	if rc == nil || param == nil {
		return nil
	}
	reach := reachOf(param.Type())
	var regions []types.Type
	for _, w := range r.writtenBehind(rc) {
		if slices.ContainsFunc(rc.origins(w.ref), func(obj types.Object) bool { return obj.Pos() == param.Pos() }) {
			regions = append(regions, slices.DeleteFunc(slices.Clone(w.regions), func(t types.Type) bool {
				return !reach.holdsRegion(t)
			})...)
		}
	}
	r.behind[at] = regions
	return regions
}

// mayImplement reports a method m that a call of the interface method fn may run: its type has every method of fn's
// interface, by name, as the copies of a package its test variants make share no type.
func mayImplement(m, fn *types.Func) bool {
	recv := m.Signature().Recv()
	if recv == nil || m.Name() != fn.Name() {
		return false
	}
	t := recv.Type()
	if !isPointer(t) {
		t = types.NewPointer(t)
	}
	has := map[string]bool{}
	for sel := range types.NewMethodSet(t).Methods() {
		has[sel.Obj().Name()] = true
	}
	for want := range fn.Signature().Recv().Type().Underlying().(*types.Interface).Methods() {
		if !has[want.Name()] {
			return false
		}
	}
	return true
}

// returned are the variables whose memory a production function's results may hold, its parameters among them: what the
// values it returns hold (contents).
func (r *runReader) returned(fn *types.Func) []types.Object {
	key := r.k.key(fn)
	if objs, read := r.results[key]; read {
		return objs
	}
	r.results[key] = nil // a function that calls itself gives what the rest of its code does
	rc := r.codeOf(key)
	if rc == nil || rc.isTest {
		return nil
	}
	var objs []types.Object
	for _, e := range rc.returns {
		objs = append(objs, r.contents(rc, e)...)
	}
	r.results[key] = objs
	return objs
}

// contents are the variables whose memory a value of e may hold: those it names through a type that shares memory, a
// local with all the code puts in it or behind it, and a production function with the package-level variables its
// results hold.
func (r *runReader) contents(rc *runCode, e ast.Expr) []types.Object {
	var found []types.Object
	for queue := sharingNames(rc.info, e); len(queue) > 0; queue = queue[1:] {
		obj := queue[0]
		if slices.Contains(found, obj) {
			continue
		}
		found = append(found, obj)
		if fn, ok := obj.(*types.Func); ok && r.inModule(fn) {
			for _, held := range r.returned(fn.Origin()) {
				if isPackageVar(held) {
					found = append(found, held)
				}
			}
		}
		for _, s := range rc.stores {
			if isLocalVar(obj) && rc.root(s.target) == obj {
				queue = append(queue, sharingNames(rc.info, s.value)...)
			}
		}
	}
	return found
}

// sharingNames are the objects e names through a type that shares memory.
func sharingNames(info *types.Info, e ast.Expr) []types.Object {
	var objs []types.Object
	ast.Inspect(e, func(n ast.Node) bool {
		x, ok := n.(ast.Expr)
		if t := info.TypeOf(x); ok && t != nil && !sharesMemory(t) {
			return false
		}
		if id, isName := n.(*ast.Ident); isName && info.ObjectOf(id) != nil {
			objs = append(objs, info.ObjectOf(id))
		}
		return true
	})
	return objs
}

// storedParam is a parameter of a function, from, whose memory the function may put behind its parameter to, each by
// its index, -1 its receiver.
type storedParam struct{ from, to int }

// storedParams are what a production function, or any of an interface method's name, stores of one parameter behind
// another, itself or through the production functions it calls.
func (r *runReader) storedParams(fn *types.Func) []storedParam {
	if isInterfaceMethod(fn) {
		var stored []storedParam
		for _, m := range r.named[fn.Name()] {
			if mayImplement(m, fn) {
				stored = append(stored, r.storedParams(m)...)
			}
		}
		return stored
	}
	fn = fn.Origin()
	key := r.k.key(fn)
	if stored, read := r.stored[key]; read {
		return stored
	}
	r.stored[key] = nil // a function that calls itself stores what the rest of its code does
	rc := r.codeOf(key)
	if rc == nil || rc.isTest {
		return nil
	}
	for _, s := range r.storedBehind(rc) {
		r.stored[key] = append(r.stored[key], paramPairs(paramsAmong(fn, r.contents(rc, s.value)),
			paramsAmong(fn, r.contents(rc, s.target)))...)
	}
	return r.stored[key]
}

// paramPairs are the parameters of from, each stored behind every other of to.
func paramPairs(from, to []int) []storedParam {
	var pairs []storedParam
	for _, f := range from {
		for _, t := range to {
			if f != t {
				pairs = append(pairs, storedParam{f, t})
			}
		}
	}
	return pairs
}

// storedBehind are the stores of rc that put a value behind a reference, and those of the production functions it
// calls, each as the arguments it gives them.
func (r *runReader) storedBehind(rc *runCode) []memoryStore {
	var stores []memoryStore
	for _, s := range rc.stores {
		if s.into || reference(rc.info, s.target) != nil {
			stores = append(stores, s)
		}
	}
	for _, x := range rc.calls {
		called := callee(rc.info, x)
		if called == nil || !r.inModule(called) {
			continue
		}
		for _, s := range r.storedParams(called) {
			if to, value := givenTo(x, s.to), givenTo(x, s.from); to != nil && value != nil {
				stores = append(stores, memoryStore{target: to, value: value})
			}
		}
	}
	return stores
}

// paramsAmong are the indexes of fn's parameters among objs, -1 its receiver.
func paramsAmong(fn *types.Func, objs []types.Object) []int {
	var indexes []int
	for i := -1; i < fn.Signature().Params().Len(); i++ {
		param := fn.Signature().Recv()
		if i >= 0 {
			param = fn.Signature().Params().At(i)
		}
		if param != nil && slices.ContainsFunc(objs, func(obj types.Object) bool { return obj.Pos() == param.Pos() }) {
			indexes = append(indexes, i)
		}
	}
	return indexes
}
