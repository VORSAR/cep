package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"maps"
	"path"
	"slices"
	"strings"
)

// Production code runs in the directory of the test that calls it. So a move changes what production code reads, with
// no text of the moved code's own, when that code asks for its working directory, runs a command in it, or opens a
// relative name: one it spells itself, or one that starts with a parameter or a field the moved code leaves empty.

// placeReader reads the production code some moved declarations use.
type placeReader struct {
	run  *runReader
	seen map[string]bool // the production declarations reached, by key
	code []reachedCode
	// leads are the parameters, fields and variables whose value production code opens a path with, by place, each with
	// whether an empty one names the code's own directory: more of the path follows it
	leads  map[token.Pos]bool
	starts map[pathStart]bool           // what start has judged
	uses   map[ast.Node]map[string]bool // each moved declaration → how the production code it uses asks for its directory
}

// reachedCode is production code with the moved declaration that uses it first.
type reachedCode struct {
	*runCode
	by ast.Node
}

// newPlaceReader reads the production code that the moved declarations nodes use. What several of them use is told of
// the first.
func newPlaceReader(run *runReader, nodes []ast.Node) *placeReader {
	r := &placeReader{run: run, seen: map[string]bool{}, leads: map[token.Pos]bool{},
		starts: map[pathStart]bool{}, uses: map[ast.Node]map[string]bool{}}
	for _, node := range nodes {
		if r.uses[node] == nil {
			r.uses[node] = map[string]bool{}
			r.reach(node)
		}
	}
	for _, rc := range r.code {
		r.read(rc)
	}
	for known := map[token.Pos]bool(nil); !maps.Equal(known, r.leads); { // what gives a lead its value is a lead too
		known = maps.Clone(r.leads)
		for _, rc := range r.code {
			r.eachGiven(rc.info, rc.body, func(obj types.Object, value ast.Expr) {
				if joined, leads := r.leads[obj.Pos()]; leads && value != nil {
					r.start(rc, pathStart{value, value, joined})
				}
			})
		}
		for _, node := range nodes {
			r.leadsOf(node)
		}
	}
	for _, node := range nodes {
		r.emptyNames(node)
	}
	return r
}

// movedPlaces is the placeReader of the pairs that a move puts in another directory.
func movedPlaces(run *runReader, pairs []movedPair) *placeReader {
	return newPlaceReader(run, declNodes(run.c, slices.DeleteFunc(slices.Clone(pairs), func(p movedPair) bool {
		return mustTestObject(p.path).dir == mustTestObject(p.afterPath).dir
	})))
}

// refusals refuse the moved or copied declaration of p for the production code it uses.
func (r *placeReader) refusals(p movedPair) []string {
	var refused []string
	for _, use := range r.usesOf(declNodeOf(r.run.c, p.before)) {
		refused = append(refused, fmt.Sprintf("%s %s %s, whose result depends on the package's directory", p.at, p.path, use))
	}
	return refused
}

// usesOf are the uses of one of the moved declarations, sorted.
func (r *placeReader) usesOf(node ast.Node) []string { return slices.Sorted(maps.Keys(r.uses[node])) }

// reach adds the production code that the functions and variables node names may run.
func (r *placeReader) reach(node ast.Node) {
	info := r.run.c.typeInfoOfFile(r.run.c.fset.Position(node.Pos()).Filename)
	var used []types.Object
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && isProductionCode(r.run.c, info.Uses[id]) {
			used = append(used, info.Uses[id])
		}
		return true
	})
	for len(used) > 0 {
		var next []types.Object
		for _, obj := range used {
			for _, m := range r.run.mayRun(obj) {
				for _, rc := range r.run.reachedOnce(r.run.k.key(m), r.seen) {
					r.code = append(r.code, reachedCode{rc, node})
					next = append(next, rc.interfaceCalls()...)
				}
			}
		}
		used = next
	}
}

// isProductionCode reports a function, or a package-level variable, which may hold one, that no test file declares.
func isProductionCode(c *typeCheckedSide, obj types.Object) bool {
	_, isFunc := obj.(*types.Func)
	return (isFunc || isPackageVar(obj)) && !isTestFileObject(c, obj)
}

// say records how the code rc asks for its directory, at the node n.
func (r *placeReader) say(rc reachedCode, how string, n ast.Node) {
	r.uses[rc.by]["uses production code that "+how+" ("+positionOf(r.run.c, n.Pos())+")"] = true
}

// read records how the code asks for its directory, and the leads of the paths it opens.
func (r *placeReader) read(rc reachedCode) {
	given := givenDirectory(rc.info, rc.body)
	for n, how := range commandUses(rc.info, rc.body) {
		if how == noDir {
			r.say(rc, how, n)
		}
	}
	ast.Inspect(rc.body, func(n ast.Node) bool {
		if id, isName := n.(*ast.Ident); isName && !given[id] {
			if fn, isFunc := rc.info.Uses[id].(*types.Func); isFunc && asksDirectory[fn.FullName()] {
				r.say(rc, "calls "+fn.FullName(), id)
			}
		}
		r.readPaths(rc, n)
		return true
	})
}

// readPaths starts each path the node n itself opens, or makes the directory of a command.
func (r *placeReader) readPaths(rc reachedCode, n ast.Node) {
	targets, values := pairedTargets(n)
	for i, target := range targets {
		if isCmdDir(namedVar(rc.info, target)) {
			r.start(rc, pathStart{values[i], values[i], true})
		}
	}
	call, isCall := n.(*ast.CallExpr)
	if !isCall {
		return
	}
	for _, arg := range openedBy(rc.info, call) {
		r.start(rc, pathStart{arg, arg, false})
	}
	if empty, takes := takesDirectory[fullName(callee(rc.info, call))]; takes {
		r.start(rc, pathStart{call.Args[0], call.Args[0], empty})
	}
}

// asksDirectory are the functions that give the working directory, and those that make a command, which runs in it
// unless the code gives the command another at once (givenDirectory).
var asksDirectory = map[string]bool{"os.Getwd": true, "syscall.Getwd": true, "os.StartProcess": true,
	"os/exec.Command": true, "os/exec.CommandContext": true}

// takesDirectory are the functions, beside openedArgs, that read their first argument in the working directory, each
// with whether an empty one names that directory.
var takesDirectory = map[string]bool{"path/filepath.Abs": true, "os.DirFS": false, "os.Chdir": false}

// fullName is a function's full name, "" for nil.
func fullName(fn *types.Func) string {
	if fn == nil {
		return ""
	}
	return fn.FullName()
}

// pathStart is what a path that code opens starts with: opens is the path, and first its first part, of which joined
// reports that an empty one leaves a name of the code's own directory.
type pathStart struct {
	opens, first ast.Expr
	joined       bool
}

// start judges what a path starts with. A relative constant names a file of the code's own directory, and so does an
// empty one before another part. A variable may hold either, so it is a lead, judged by what it is given. A function of
// the module is judged by what it returns.
func (r *placeReader) start(rc reachedCode, s pathStart) {
	if r.starts[s] {
		return
	}
	r.starts[s] = true
	if text, known := textOf(rc.info, rc.body, s.first); known {
		r.startText(rc, s, text)
		return
	}
	if first := firstPart(rc.info, s.first); first != nil {
		r.start(rc, pathStart{s.opens, first, true})
		return
	}
	obj := namedVar(rc.info, s.first)
	if obj == nil {
		r.startResult(rc, s)
		return
	}
	r.leads[obj.Pos()] = r.leads[obj.Pos()] || s.joined
	values, _ := givenValues(rc.info, rc.body, obj)
	for _, v := range values {
		if v.End() <= s.first.Pos() || s.first.Pos() == obj.Pos() { // a named result takes a later value
			r.start(rc, pathStart{s.opens, v, s.joined})
		}
	}
	if text, isConst := initialText(r.run.c, obj); isConst {
		r.startText(rc, s, text)
	}
}

// startResult is start for a path that starts with the result of a call. A variable of the environment may be unset.
func (r *placeReader) startResult(rc reachedCode, s pathStart) {
	call, isCall := ast.Unparen(s.first).(*ast.CallExpr)
	if !isCall {
		return
	}
	fn := callee(rc.info, call)
	switch {
	case fn == nil:
	case fn.FullName() == "os.Getenv" && s.joined:
		r.say(rc, "starts a path with a variable of the environment", s.opens)
	case r.run.inModule(fn):
		for _, m := range r.run.mayRun(fn) {
			code := r.run.codeOf(r.run.k.key(m))
			if code == nil {
				continue
			}
			for _, result := range code.returns {
				if isTextType(code.info.TypeOf(result)) {
					r.start(reachedCode{code, rc.by}, pathStart{result, result, s.joined})
				}
			}
		}
	}
}

// isTextType reports a type of text.
func isTextType(t types.Type) bool {
	b, isBasic := t.Underlying().(*types.Basic)
	return isBasic && b.Info()&types.IsString != 0
}

// startText is start for a path that starts with the constant text.
func (r *placeReader) startText(rc reachedCode, s pathStart, text string) {
	if !path.IsAbs(text) && (text != "" || s.joined) {
		r.say(rc, "opens a relative name", s.opens)
	}
}

// firstPart is the first part of the text e makes of several: the left of a sum, the first argument of a function of
// package path or path/filepath or of a conversion, and what a format starts with; nil for other text.
func firstPart(info *types.Info, e ast.Expr) ast.Expr {
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		return x.X
	case *ast.CallExpr:
		name := fullName(callee(info, x))
		switch {
		case len(x.Args) == 0:
		case name == "fmt.Sprintf" && len(x.Args) > 1:
			if format, _ := constantText(info, x.Args[0]); strings.HasPrefix(format, "%") {
				return x.Args[1]
			}
			return x.Args[0]
		case info.Types[ast.Unparen(x.Fun)].IsType(), slices.Contains(holders, name) && strings.HasPrefix(name, "path"):
			return x.Args[0]
		}
	}
	return nil
}

// namedVar is the variable or field e names; nil for another expression.
func namedVar(info *types.Info, e ast.Expr) types.Object {
	if id := typeIdent(e); id != nil {
		if v, isVar := info.ObjectOf(id).(*types.Var); isVar {
			return v
		}
	}
	return nil
}

// initialText is the constant a package-level variable is declared with; isConst is false for any other.
func initialText(c *typeCheckedSide, obj types.Object) (text string, isConst bool) {
	if !isPackageVar(obj) {
		return "", false
	}
	spec, isSpec := declNodeOf(c, obj).(*ast.ValueSpec)
	if !isSpec || len(spec.Values) != len(spec.Names) {
		return "", false
	}
	info := c.typeInfoOfFile(c.fset.Position(spec.Pos()).Filename)
	return constantText(info, spec.Values[slices.IndexFunc(spec.Names, func(id *ast.Ident) bool {
		return id.Pos() == obj.Pos()
	})])
}

// leadsOf makes each variable of the moved declaration node a lead that gives a lead its value, and judges what a
// production function gives one. The texts of the node itself are judged by their shape (pathForm).
func (r *placeReader) leadsOf(node ast.Node) {
	info := r.run.c.typeInfoOfFile(r.run.c.fset.Position(node.Pos()).Filename)
	r.eachGiven(info, node, func(obj types.Object, value ast.Expr) {
		joined, leads := r.leads[obj.Pos()]
		if value == nil || !leads {
			return
		}
		for first := value; first != nil; first, joined = firstPart(info, first), true {
			if v := namedVar(info, first); v != nil {
				r.leads[v.Pos()] = r.leads[v.Pos()] || joined
			}
			if call, isCall := first.(*ast.CallExpr); isCall && callee(info, call) != nil &&
				isProductionCode(r.run.c, callee(info, call)) {
				r.startResult(reachedCode{&runCode{info: info, body: node}, node}, pathStart{value, first, joined})
			}
		}
	})
}

// emptyNames records where the moved declaration node leaves a lead empty.
func (r *placeReader) emptyNames(node ast.Node) {
	info := r.run.c.typeInfoOfFile(r.run.c.fset.Position(node.Pos()).Filename)
	r.eachGiven(info, node, func(obj types.Object, value ast.Expr) {
		if !r.leads[obj.Pos()] {
			return
		}
		at := node
		if value != nil {
			if text, known := textOf(info, node, value); !known || text != "" {
				return
			}
			at = value
		}
		r.uses[node]["leaves "+obj.Name()+" empty, with which production code starts a path ("+
			positionOf(r.run.c, at.Pos())+")"] = true
	})
}

// giver is told each parameter, field and package-level variable some code gives a value, with the value: nil for a
// field of text that a struct the code makes leaves out, when the code assigns it nowhere.
type giver func(obj types.Object, value ast.Expr)

// eachGiven tells give what the node gives: an assignment's value, a call's argument, an element of a struct.
func (r *placeReader) eachGiven(info *types.Info, node ast.Node, give giver) {
	assigned := assignedVars(info, node, give)
	leftOut := func(t types.Type, set map[string]bool) { leftOutFields(t, set, assigned, give) }
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if isBuiltinCall(info, x, "new") {
				leftOut(info.TypeOf(x.Args[0]), nil)
			}
			r.givenArgs(info, x, give)
		case *ast.ValueSpec:
			if len(x.Values) == 0 && x.Type != nil {
				leftOut(info.TypeOf(x.Type), nil)
			}
		case *ast.CompositeLit:
			leftOut(info.TypeOf(x), givenFields(info, x, give))
		}
		return true
	})
}

// leftOutFields tells give each field of text of the struct t that is neither set nor assigned.
func leftOutFields(t types.Type, set map[string]bool, assigned map[token.Pos]bool, give giver) {
	for field := range fieldsOf(t) {
		if isTextType(field.Type()) && !set[field.Name()] && !assigned[field.Pos()] {
			give(field, nil)
		}
	}
}

// assignedVars tells give each field and package-level variable the node assigns, and returns them by place.
func assignedVars(info *types.Info, node ast.Node, give giver) map[token.Pos]bool {
	assigned := map[token.Pos]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		targets, values := pairedTargets(n)
		for i, target := range targets {
			if v := namedVar(info, target); v != nil && !isLocalVar(v) {
				assigned[v.Pos()] = true
				give(v, values[i])
			}
		}
		return true
	})
	return assigned
}

// givenArgs tells give the parameters of each function the call may run, with their arguments.
func (r *placeReader) givenArgs(info *types.Info, call *ast.CallExpr, give giver) {
	fn := callee(info, call)
	if fn == nil || !r.run.inModule(fn) {
		return
	}
	for _, m := range r.run.mayRun(fn) {
		for i, arg := range call.Args {
			if param := paramOf(m.(*types.Func), i); param != nil {
				give(param, arg)
			}
		}
	}
}

// givenFields tells give the fields that the literal of a struct sets, and returns their names.
func givenFields(info *types.Info, lit *ast.CompositeLit, give giver) map[string]bool {
	set := map[string]bool{}
	fields := slices.Collect(fieldsOf(info.TypeOf(lit)))
	for i, e := range lit.Elts {
		kv, isPair := e.(*ast.KeyValueExpr)
		switch {
		case len(fields) == 0:
		case !isPair:
			set[fields[i].Name()] = true
			give(fields[i], e)
		default:
			if field := info.Uses[typeIdent(kv.Key)]; field != nil {
				set[field.Name()] = true
				give(field, kv.Value)
			}
		}
	}
	return set
}

// fieldsOf are the fields of the struct t is, or points to; none for another type.
func fieldsOf(t types.Type) iter.Seq[*types.Var] {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	if st, ok := t.Underlying().(*types.Struct); ok {
		return st.Fields()
	}
	return func(func(*types.Var) bool) {}
}
