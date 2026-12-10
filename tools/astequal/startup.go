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
// method of (startupWalk.function). (time.Time).Format qualifies for no effect, but a Local time makes it read the
// process time zone, loaded on first use, so a call of it is a read for the order rule (processReads). Left off:
// flag's functions (they register a flag, which check 2 judges) and functions outside the standard library.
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

// processReads are the functions of pureFuncs whose result may depend on process state read on first use, by
// types.Func.FullName, with what they read: a call of one is no effect, but its variable is not order-free.
var processReads = map[string]string{
	"(time.Time).Format": "the process time zone",
}

// pureBuiltins are the built-in functions a start-up may call with no effect; append, copy, clear and delete are
// judged by what they write (startupWalk.builtin).
var pureBuiltins = []string{"cap", "complex", "imag", "len", "make", "max", "min", "new", "panic", "real",
	"recover"}

// startup is what a package-level variable's start-up does beyond computing its value: its effects ("calls os.Setenv",
// "writes example.com/m/p_test.skip", "starts a goroutine") and the package-level variables it reads, each sorted.
type startup struct {
	effects, reads []string
}

// effectFree reports a start-up with no effect.
func (s startup) effectFree() bool { return len(s.effects) == 0 }

// orderFree reports a start-up whose place in the initialisation order cannot change any value: no effect and no
// package-level variable read.
func (s startup) orderFree() bool { return len(s.effects) == 0 && len(s.reads) == 0 }

// startupJudge reads the start-up of package-level variables of the side c: the initialisers' evaluation and, followed
// transitively, the bodies of the test-file functions and methods they call. A function literal's body is read only
// where the literal is called, directly or through the test-file variable it initialises.
type startupJudge struct {
	c     *typeCheckedSide
	funcs map[*types.Func]*startup // a test-file function's start-up, once read; empty while it is being read
}

func newStartupJudge(c *typeCheckedSide) *startupJudge {
	return &startupJudge{c: c, funcs: map[*types.Func]*startup{}}
}

// exprs is the start-up of initialisers whose syntax info describes.
func (j *startupJudge) exprs(info *types.Info, values ...ast.Expr) startup {
	w := newStartupWalk(j, info)
	for _, v := range values {
		w.taint(v)
	}
	for _, v := range values {
		w.walk(v)
	}
	return w.result()
}

// function is the start-up of a call of the test-file function fn: its body read with its parameters as memory the
// caller shares.
func (j *startupJudge) function(fn *types.Func) startup {
	if s, ok := j.funcs[fn]; ok {
		return *s
	}
	j.funcs[fn] = &startup{} // a recursive call adds nothing the outer read does not
	decl, _ := declNodeOf(j.c, fn).(*ast.FuncDecl)
	info := j.c.typeInfoOfFile(j.c.fset.Position(fn.Pos()).Filename)
	if decl == nil || decl.Body == nil || info == nil {
		s := startup{effects: []string{"calls " + fn.FullName()}}
		j.funcs[fn] = &s
		return s
	}
	w := newStartupWalk(j, info)
	w.shareFields(decl.Recv, decl.Type.Params)
	w.taint(decl.Body)
	w.walk(decl.Body)
	s := w.result()
	j.funcs[fn] = &s
	return s
}

// startupWalk reads one function body or initialiser for a startupJudge.
type startupWalk struct {
	j       *startupJudge
	info    *types.Info
	effects map[string]bool
	reads   map[string]bool
	shared  map[types.Object]bool // locals that may alias memory others hold: parameters, and locals set from shared
	lits    map[*ast.FuncLit]bool // the literals read, so a literal calling itself through its variable ends
}

func newStartupWalk(j *startupJudge, info *types.Info) *startupWalk {
	return &startupWalk{j: j, info: info, effects: map[string]bool{}, reads: map[string]bool{},
		shared: map[types.Object]bool{}, lits: map[*ast.FuncLit]bool{}}
}

// result is the walk's start-up, sorted.
func (w *startupWalk) result() startup {
	return startup{effects: slices.Sorted(maps.Keys(w.effects)), reads: slices.Sorted(maps.Keys(w.reads))}
}

// shareFields marks the named fields of the given lists (a receiver, parameters) as shared memory.
func (w *startupWalk) shareFields(lists ...*ast.FieldList) {
	for _, list := range lists {
		if list == nil {
			continue
		}
		for _, f := range list.List {
			for _, n := range f.Names {
				if obj := w.info.Defs[n]; obj != nil {
					w.shared[obj] = true
				}
			}
		}
	}
}

// taint marks, until nothing changes, each local that an assignment, a var declaration or a range sets from an
// expression mentioning a package-level variable or a shared local: a write through it may reach memory others hold.
func (w *startupWalk) taint(n ast.Node) {
	for changed := true; changed; {
		changed = false
		ast.Inspect(n, func(n ast.Node) bool {
			if w.markShared(assignment(n)) {
				changed = true
			}
			return true
		})
	}
}

// assignment is what a statement or a declaration sets and from what: an assignment's two sides, a var spec's names
// and values, a range's key and value and its operand; none for another node.
func assignment(n ast.Node) (lhs, rhs []ast.Expr) {
	switch x := n.(type) {
	case *ast.AssignStmt:
		return x.Lhs, x.Rhs
	case *ast.ValueSpec:
		for _, id := range x.Names {
			lhs = append(lhs, id)
		}
		return lhs, x.Values
	case *ast.RangeStmt:
		return []ast.Expr{x.Key, x.Value}, []ast.Expr{x.X}
	}
	return nil, nil
}

// markShared marks each local lhs sets as shared when an expression of rhs mentions shared memory, and reports
// whether it marked one not marked before.
func (w *startupWalk) markShared(lhs, rhs []ast.Expr) bool {
	if !slices.ContainsFunc(rhs, func(e ast.Expr) bool { return e != nil && w.sharedIn(e) != "" }) {
		return false
	}
	marked := false
	for _, l := range lhs {
		id, ok := ast.Unparen(l).(*ast.Ident)
		if !ok {
			continue
		}
		if obj := w.objectOf(id); obj != nil && !isPackageVar(obj) && !w.shared[obj] {
			w.shared[obj], marked = true, true
		}
	}
	return marked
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
			if obj := w.info.Uses[id]; obj != nil && (isPackageVar(obj) || w.shared[obj]) {
				found = varName(obj)
			}
		}
		return true
	})
	return found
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
	for _, target := range assignedTargets(n) {
		w.write(target)
	}
	switch x := n.(type) {
	case *ast.CallExpr:
		w.call(x)
	case *ast.UnaryExpr:
		w.unary(x)
	case *ast.Ident:
		if obj := w.info.Uses[x]; obj != nil && isPackageVar(obj) {
			w.reads[varName(obj)] = true
		}
	}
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

// write judges an assignment's target: a package-level variable is written; a write that reaches memory through a
// pointer, a slice or a map from a shared local writes memory others may hold; rebinding a local, writing a field or
// an array element of a local's own value, or writing memory only this walk's locals hold, is no effect.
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
	case w.shared[obj] && w.indirect(target):
		w.effects["writes through "+obj.Name()] = true
	}
}

// indirect reports a target reached from its root through a pointer, a slice or a map: a dereference, an index of a
// slice, a map or a pointer to an array, or a field selected through a pointer.
func (w *startupWalk) indirect(target ast.Expr) bool {
	for {
		switch x := ast.Unparen(target).(type) {
		case *ast.StarExpr:
			return true
		case *ast.SelectorExpr:
			if sel := w.info.Selections[x]; sel == nil || sel.Indirect() {
				return sel != nil
			}
			target = x.X
		case *ast.IndexExpr:
			if t := w.info.TypeOf(x.X); t == nil {
				return true
			} else if _, isArray := t.Underlying().(*types.Array); !isArray {
				return true
			}
			target = x.X
		default:
			return false
		}
	}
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
