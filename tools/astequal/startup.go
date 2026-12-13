package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// pureFuncs are the standard functions a package-level variable's start-up may call and still have no effect, by
// types.Func.FullName: the calls the repository's test-file initialisers make outside the test files, those that
// qualify. A function qualifies when, from its arguments, it computes its result and does nothing else: it writes no
// variable and mutates no argument, starts nothing, does no I/O and calls no function it is given before it returns
// (sync.OnceValue keeps its function for a later call). A panic on bad input is allowed (regexp.MustCompile): a test
// binary whose start-up panics fails every test it holds. fmt's functions qualify only with arguments fmt calls no
// method of (startupWalk.function). time.Date and (time.Time).Format qualify only for a time not in time.Local: the
// first use of time.Local loads the process time zone from TZ once for the whole binary, so a call that may use it is
// an effect (loadsLocalZone). Left off: flag's functions (they register a flag, which check 2 judges) and functions
// outside the standard library. regexp.MustCompile's panic is allowed because its pattern is a constant or a value of
// these functions, so it panics at every start-up or at none (a pattern joined by filepath.Join panicking on one
// platform only is the rare exception). fmt.Sprintf of a pointer prints a heap address, which the allocation order
// may change, so swapping two such initialisers may change a value: rare enough to leave on the list. time.UTC is a
// package-level variable, so a time.Date in UTC reads one and is never order-free: stricter than needed, not wrong.
var pureFuncs = map[string]bool{
	"errors.New":            true,
	"fmt.Sprintf":           true,
	"math.Copysign":         true,
	"path/filepath.Join":    true,
	"regexp.MustCompile":    true,
	"strings.Count":         true,
	"strings.Repeat":        true,
	"strings.Replace":       true,
	"sync.OnceValue":        true,
	"sync.OnceValues":       true,
	"time.Date":             true,
	"time.UnixMilli":        true,
	"(time.Time).Format":    true,
	"(time.Time).UTC":       true,
	"(time.Time).UnixMilli": true,
}

// pureBuiltins are the built-in functions a start-up may call with no effect; append, copy, clear and delete are
// judged by what they write (startupWalk.builtin).
var pureBuiltins = []string{"cap", "complex", "imag", "len", "make", "max", "min", "new", "panic", "real",
	"recover"}

// startup is what a package-level variable's start-up does beyond computing its value: its effects ("calls os.Setenv",
// "writes example.com/m/p_test.skip", "starts a goroutine") and the package-level variables it reads, each sorted, and
// whether it makes a call whose body the judge does not follow (an interface method, a function value, a function
// outside the test files or fmt calling a method): such a call may read a package-level variable with no
// initialisation dependency on it, which Go's order does not place first.
type startup struct {
	effects, reads []string
	dynamic        bool
}

// effectFree reports a start-up with no effect.
func (s startup) effectFree() bool { return len(s.effects) == 0 }

// orderFree reports a start-up whose place in the initialisation order cannot change any value: no effect and no
// package-level variable read. A panic is no effect, so two order-free initialisers that both panic may swap: only
// the panic's message changes, and every test of the binary fails either way.
func (s startup) orderFree() bool { return len(s.effects) == 0 && len(s.reads) == 0 }

// startupJudge reads the start-up of package-level variables of the side c: the initialisers' evaluation and, followed
// transitively, the bodies of the test-file functions and methods they call. A function literal's body is read only
// where the literal is called, directly or through the test-file variable it initialises when no code rebinds that
// variable. Each test-file function's body is read once for its own start-up and the test-file functions it calls; a
// call's start-up is the union over every function it reaches, so a recursive or mutually recursive call needs no
// placeholder.
type startupJudge struct {
	c     *typeCheckedSide
	own   map[*types.Func]*ownStartup // a test-file function's own start-up, once read
	funcs map[*types.Func]startup     // a test-file function's start-up with what it reaches, once gathered
	bound map[string]bool             // the package-level variables some file rebinds, by objectID, once gathered
	// sourced follows a call of any function a file of c declares, not only a test file's (packageWork)
	sourced bool
}

// ownStartup is one test-file function's body read alone: its start-up and the test-file functions it calls.
type ownStartup struct {
	startup
	calls []*types.Func
}

func newStartupJudge(c *typeCheckedSide) *startupJudge {
	return &startupJudge{c: c, own: map[*types.Func]*ownStartup{}, funcs: map[*types.Func]startup{}}
}

// exprs is the start-up of initialisers whose syntax info describes, with that of each test-file function they call.
func (j *startupJudge) exprs(info *types.Info, values ...ast.Expr) startup {
	w := newStartupWalk(j, info)
	for _, v := range values {
		w.taint(v)
	}
	for _, v := range values {
		w.walk(v)
	}
	for fn := range w.calls {
		s := j.function(fn)
		for _, e := range s.effects {
			w.effects[e] = true
		}
		for _, r := range s.reads {
			w.reads[r] = true
		}
		w.dynamic = w.dynamic || s.dynamic
	}
	return w.result()
}

// function is the start-up of a call of the test-file function fn: the union of the own start-ups of fn and of every
// test-file function it reaches through calls.
func (j *startupJudge) function(fn *types.Func) startup {
	if s, ok := j.funcs[fn]; ok {
		return s
	}
	effects, reads, dynamic := map[string]bool{}, map[string]bool{}, false
	seen := map[*types.Func]bool{fn: true}
	for queue := []*types.Func{fn}; len(queue) > 0; queue = queue[1:] {
		own := j.ownStartupOf(queue[0])
		for _, e := range own.effects {
			effects[e] = true
		}
		for _, r := range own.reads {
			reads[r] = true
		}
		dynamic = dynamic || own.dynamic
		for _, g := range own.calls {
			if !seen[g] {
				seen[g] = true
				queue = append(queue, g)
			}
		}
	}
	s := startup{effects: slices.Sorted(maps.Keys(effects)), reads: slices.Sorted(maps.Keys(reads)), dynamic: dynamic}
	j.funcs[fn] = s
	return s
}

// ownStartupOf is fn's body read alone, with its parameters as memory the caller shares; a function with no body the
// side holds is an effect naming it.
func (j *startupJudge) ownStartupOf(fn *types.Func) *ownStartup {
	if own, ok := j.own[fn]; ok {
		return own
	}
	decl, _ := declNodeOf(j.c, fn).(*ast.FuncDecl)
	info := j.c.typeInfoOfFile(j.c.fset.Position(fn.Pos()).Filename)
	if decl == nil || decl.Body == nil || info == nil {
		own := &ownStartup{startup: startup{effects: []string{"calls " + fn.FullName()}, dynamic: true}}
		j.own[fn] = own
		return own
	}
	w := newStartupWalk(j, info)
	w.shareFields(decl.Recv, decl.Type.Params)
	w.declareFields(decl.Type.Results)
	w.taint(decl.Body)
	w.walk(decl.Body)
	own := &ownStartup{startup: w.result(), calls: slices.Collect(maps.Keys(w.calls))}
	j.own[fn] = own
	return own
}

// startupWalk reads one function body or initialiser for a startupJudge.
type startupWalk struct {
	j       *startupJudge
	info    *types.Info
	effects map[string]bool
	reads   map[string]bool
	shared  map[types.Object]int  // locals that may reach memory others hold, by the indirections it starts at (taint)
	local   map[types.Object]bool // locals the walk sees declared, each holding only what the walk stores in it
	lits    map[*ast.FuncLit]bool // the literals read, so a literal calling itself through its variable ends
	calls   map[*types.Func]bool  // the test-file functions called, whose start-up the judge adds
	dynamic bool                  // a call whose body the judge does not follow (startup.dynamic)
}

func newStartupWalk(j *startupJudge, info *types.Info) *startupWalk {
	return &startupWalk{j: j, info: info, effects: map[string]bool{}, reads: map[string]bool{},
		shared: map[types.Object]int{}, local: map[types.Object]bool{}, lits: map[*ast.FuncLit]bool{},
		calls: map[*types.Func]bool{}}
}

// result is the walk's start-up, sorted.
func (w *startupWalk) result() startup {
	return startup{effects: slices.Sorted(maps.Keys(w.effects)), reads: slices.Sorted(maps.Keys(w.reads)),
		dynamic: w.dynamic}
}

// shareFields marks the named fields of the given lists (a receiver, parameters) as shared: what they point to may be
// memory the caller holds.
func (w *startupWalk) shareFields(lists ...*ast.FieldList) {
	for _, obj := range w.fieldObjects(lists...) {
		w.shared[obj] = 1
	}
}

// declareFields marks the named fields of the given lists (named results) as locals the walk sees declared: each
// starts as its zero value.
func (w *startupWalk) declareFields(lists ...*ast.FieldList) {
	for _, obj := range w.fieldObjects(lists...) {
		w.local[obj] = true
	}
}

// fieldObjects are the objects the named fields of the given lists define.
func (w *startupWalk) fieldObjects(lists ...*ast.FieldList) []types.Object {
	var objs []types.Object
	for _, list := range lists {
		if list == nil {
			continue
		}
		for _, f := range list.List {
			for _, n := range f.Names {
				if obj := w.info.Defs[n]; obj != nil {
					objs = append(objs, obj)
				}
			}
		}
	}
	return objs
}

// taint records the locals n declares, then marks, until nothing changes, each local that may reach memory others
// hold and the number of indirections (sharedDepth) from which it may. A declared local holds only what the walk
// stores in it: a store of a value that is not fresh shares the target's root local from one indirection past the
// target (s := get() from 1, so s[0] = 99 writes shared memory; p.s = shared from 2, so p.s itself is p's own), and a
// store in a shared local shares every local its value names (p.s = local lets others reach local). A local the walk
// does not see declared, as a type switch's, and a parameter are shared from one indirection, a literal's called
// where it is written among them before any store is judged (a loop may write through what the call sets later).
func (w *startupWalk) taint(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if obj := w.info.Defs[x]; obj != nil && isLocalVar(obj) {
				w.local[obj] = true
			}
		case *ast.CallExpr:
			if lit, ok := ast.Unparen(x.Fun).(*ast.FuncLit); ok {
				w.shareFields(lit.Type.Params)
			}
		}
		return true
	})
	for changed := true; changed; {
		changed = false
		ast.Inspect(n, func(n ast.Node) bool {
			for _, s := range w.stores(n) {
				if w.markShared(s) {
					changed = true
				}
			}
			return true
		})
	}
}

// objectOf is the object an identifier defines or uses.
func (w *startupWalk) objectOf(id *ast.Ident) types.Object {
	if obj := w.info.Defs[id]; obj != nil {
		return obj
	}
	return w.info.Uses[id]
}

// sharedIn names a package-level variable or a shared local an expression mentions outside function literals; "" for
// none.
func (w *startupWalk) sharedIn(e ast.Expr) string {
	found := ""
	ast.Inspect(e, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		if id, ok := n.(*ast.Ident); ok {
			if obj := w.info.Uses[id]; obj != nil && (isPackageVar(obj) || w.isShared(obj)) {
				found = varName(obj)
			}
		}
		return true
	})
	return found
}

// isLocalVar reports a variable declared in a function: not package-level and not a field.
func isLocalVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && !v.IsField() && !isPackageVar(v)
}

// isPackageVar reports a package-level variable of any package.
func isPackageVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && !v.IsField() && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

// varName is a variable's name in an effect: its package path and name when package-level, else its name.
func varName(obj types.Object) string {
	if isPackageVar(obj) {
		return obj.Pkg().Path() + "." + obj.Name()
	}
	return obj.Name()
}

// walk reads the effects and package-level reads of n, a function literal's body only where it is called.
func (w *startupWalk) walk(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		w.node(n)
		return true
	})
}

// node reads one node's own effect or package-level read.
func (w *startupWalk) node(n ast.Node) {
	if effect := concurrencyEffect(n); effect != "" {
		w.effects[effect] = true
	}
	if w.usesUnsafe(n) {
		w.effects["uses unsafe"] = true
	}
	for _, target := range assignedTargets(n) {
		w.write(target)
	}
	switch x := n.(type) {
	case *ast.CallExpr:
		w.call(x)
	case *ast.RangeStmt:
		w.rangeOverFunc(x)
		w.rangeOverChan(x)
	case *ast.UnaryExpr:
		w.unary(x)
	case *ast.Ident:
		if obj := w.info.Uses[x]; obj != nil && isPackageVar(obj) {
			w.reads[varName(obj)] = true
		}
	}
}

// rangeOverFunc judges a range over a function as a call of it: the loop runs the function's body, which calls the
// loop's body back through yield.
func (w *startupWalk) rangeOverFunc(x *ast.RangeStmt) {
	if t := w.info.TypeOf(x.X); t != nil {
		if _, isFunc := t.Underlying().(*types.Signature); isFunc {
			w.call(&ast.CallExpr{Fun: x.X})
		}
	}
}

// rangeOverChan judges a range over a channel as a receive, as <-ch is: each iteration takes a value from the
// channel, which another initialiser or a test may wait for. A type parameter's operand is one when its type set
// holds a channel.
func (w *startupWalk) rangeOverChan(x *ast.RangeStmt) {
	if t := w.info.TypeOf(x.X); t != nil && typeSetHolds(t, isChan) {
		w.effects["receives from a channel"] = true
	}
}

// isChan reports a channel type.
func isChan(t types.Type) bool {
	_, ok := t.Underlying().(*types.Chan)
	return ok
}

// typeSetHolds reports a type of which is holds: the type itself, or, for a type parameter or a constraint, any
// type of its type set (each term of a union, each embedded type).
func typeSetHolds(t types.Type, is func(types.Type) bool) bool {
	iface, ok := t.Underlying().(*types.Interface)
	if !ok {
		return is(t)
	}
	for e := range iface.EmbeddedTypes() {
		if u, isUnion := e.(*types.Union); isUnion {
			for term := range u.Terms() {
				if typeSetHolds(term.Type(), is) {
					return true
				}
			}
		} else if typeSetHolds(e, is) {
			return true
		}
	}
	return false
}

// concurrencyEffect is the effect a go, send or select statement is; "" for another node.
func concurrencyEffect(n ast.Node) string {
	switch n.(type) {
	case *ast.GoStmt:
		return "starts a goroutine"
	case *ast.SendStmt:
		return "sends on a channel"
	case *ast.SelectStmt:
		return "waits in a select"
	}
	return ""
}

// assignedTargets are the targets a statement assigns: an = or op= assignment's left side, ++ and --, a range with =;
// none for := or another node.
func assignedTargets(n ast.Node) []ast.Expr {
	switch x := n.(type) {
	case *ast.AssignStmt:
		if x.Tok != token.DEFINE {
			return x.Lhs
		}
	case *ast.IncDecStmt:
		return []ast.Expr{x.X}
	case *ast.RangeStmt:
		if x.Tok == token.ASSIGN {
			return []ast.Expr{x.Key, x.Value}
		}
	}
	return nil
}

// unary reads a receive as an effect and the address of a package-level variable as one: a write through the
// pointer would change memory every test of the binary shares.
func (w *startupWalk) unary(x *ast.UnaryExpr) {
	switch x.Op {
	case token.ARROW:
		w.effects["receives from a channel"] = true
	case token.AND:
		if root := rootIdent(w.info, x.X); root != nil {
			if obj := w.info.Uses[root]; obj != nil && isPackageVar(obj) {
				w.effects["takes the address of "+varName(obj)] = true
			}
		}
	}
}

// write judges an assignment's target: a package-level variable is written; a write reaching, from a local, memory
// at or past the indirections from which the local may reach memory others hold (sharedDepth) writes shared memory;
// rebinding a local, or writing memory only this walk's locals hold, is no effect.
func (w *startupWalk) write(target ast.Expr) {
	if target == nil {
		return
	}
	target = ast.Unparen(target)
	if id, ok := target.(*ast.Ident); ok && id.Name == "_" {
		return
	}
	root := rootIdent(w.info, target)
	if root == nil {
		w.effects["writes through a call's result"] = true
		return
	}
	obj := w.objectOf(root)
	switch {
	case obj == nil:
	case isPackageVar(obj):
		w.effects["writes "+varName(obj)] = true
	case w.reachesShared(obj, target):
		w.effects["writes through "+obj.Name()] = true
	}
}

// reachesShared reports a target, rooted at the local obj, that reaches memory obj may share.
func (w *startupWalk) reachesShared(obj types.Object, target ast.Expr) bool {
	d, shared := w.sharedDepth(obj)
	return shared && w.indirections(target, true) >= d
}

// rootIdent is the variable an assignment target or an addressed expression starts from (x in x.f[i], *x, pkg.x);
// nil when it starts from a call or another expression.
func rootIdent(info *types.Info, e ast.Expr) *ast.Ident {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return x
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if _, isPkg := info.Uses[id].(*types.PkgName); isPkg {
					return x.Sel
				}
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}
