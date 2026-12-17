package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// Production code runs in the directory of the test that calls it. So a move changes what production code reads, with
// no text of the moved code's own, when that code asks for its working directory, runs a command in it, or opens a
// relative name: one it spells itself, or one that starts with a parameter or a field the moved code leaves empty.

// placeReader reads the production code some moved declarations use, and how it and they start the paths they open.
type placeReader struct {
	run     *runReader
	seen    map[string]bool          // the production declarations reached, by key
	code    []reachedCode            // the moved declarations' code, then that of the production declarations reached
	byDecl  map[ast.Node]reachedCode // the same by declaration
	gives   *givesIndex
	params  map[token.Pos]bool // the parameters of the functions read that no code names but to call them
	dynamic []placedCall       // the calls of a value, and of a library's function that may be given one
	byValue []openedPart       // what the functions they run open
	fills   []filledArg        // the interfaces given to a library that may fill what they hold
	starts  map[startKey]bool  // what start has judged
	judging map[startKey]bool  // what a pass of mayBeEmpty has asked about; nil outside one
	empties map[startKey]bool  // the texts that may be empty, as far as asked
	// uses tells for each moved declaration how the production code it uses asks for its directory
	uses map[ast.Node]map[string]bool
}

// reachedCode is code with the moved declaration that uses it first: production code, or the moved declaration's own.
type reachedCode struct {
	*runCode
	by    ast.Node
	moved bool
}

// newPlaceReader reads the production code that the moved declarations nodes use. What several of them use is told of
// the first.
func newPlaceReader(run *runReader, nodes []ast.Node) *placeReader {
	r := &placeReader{run: run, seen: map[string]bool{}, byDecl: map[ast.Node]reachedCode{}, gives: newGivesIndex(),
		params: map[token.Pos]bool{}, starts: map[startKey]bool{}, empties: map[startKey]bool{},
		uses: map[ast.Node]map[string]bool{}}
	for _, node := range nodes {
		if r.uses[node] == nil {
			r.uses[node] = map[string]bool{}
			info := run.c.typeInfoOfFile(run.c.fset.Position(node.Pos()).Filename)
			r.addCode(node, reachedCode{&runCode{info: info, body: node, parents: parentsIn(node)}, node, true})
		}
	}
	for _, rc := range slices.Clone(r.code) {
		r.reach(rc.by)
	}
	r.indexGives()
	for _, rc := range r.code {
		r.read(rc)
	}
	for _, o := range r.byValue {
		r.open(o.code, o.expr, false)
	}
	return r
}

// indexGives records what the code gives each variable, field and parameter.
func (r *placeReader) indexGives() {
	for decl, rc := range r.byDecl {
		if fd, isFunc := decl.(*ast.FuncDecl); isFunc {
			for _, param := range fieldObjects(rc.info, fd.Recv, fd.Type.Params) {
				r.params[param.Pos()] = true
			}
		}
	}
	for _, rc := range r.code {
		r.dropValued(rc)
	}
	for _, rc := range r.code {
		givesReader{r, rc}.gather()
	}
	r.linkCalls()
	r.fillInterfaces()
}

// dropValued takes the parameters of the functions that rc names other than to call them from params.
func (r *placeReader) dropValued(rc reachedCode) {
	for _, id := range uncalled(rc.info, rc.body) {
		for _, m := range r.run.mayRun(rc.info.Uses[id]) {
			for param := range m.(*types.Func).Signature().Params().Variables() {
				delete(r.params, param.Pos())
			}
		}
	}
}

// addCode adds the code of the declaration decl.
func (r *placeReader) addCode(decl ast.Node, rc reachedCode) {
	if _, added := r.byDecl[decl]; !added {
		r.byDecl[decl] = rc
		r.code = append(r.code, rc)
	}
}

// codeAt is the code of the function decl, told of the same moved declaration as the code from when no code read
// reaches it.
func (r *placeReader) codeAt(decl *ast.FuncDecl, from reachedCode) reachedCode {
	if rc, added := r.byDecl[decl]; added {
		return rc
	}
	info := r.run.c.typeInfoOfFile(r.run.c.fset.Position(decl.Pos()).Filename)
	return reachedCode{&runCode{info: info, body: decl, parents: parentsIn(decl)}, from.by, from.moved}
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
					r.addProduction(rc, node)
					next = append(next, rc.interfaceCalls()...)
				}
			}
		}
		used = next
	}
}

// addProduction adds the code of rc's declaration, told of the moved declaration by: a function's, or what a variable
// is declared with.
func (r *placeReader) addProduction(rc *runCode, by ast.Node) {
	decl := declNodeOf(r.run.c, rc.obj)
	if _, isVar := rc.obj.(*types.Var); isVar {
		rc = &runCode{obj: rc.obj, info: rc.info, body: decl, isTest: rc.isTest, parents: parentsIn(decl)}
	}
	r.addCode(decl, reachedCode{rc, by, false})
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

// read records how production code asks for its directory, and judges the paths the code opens.
func (r *placeReader) read(rc reachedCode) {
	if !rc.moved {
		r.readDirectory(rc)
	}
	ast.Inspect(rc.body, func(n ast.Node) bool {
		targets, values := pairedTargets(n)
		for i, target := range targets {
			if isCmdDir(namedVar(rc.info, target)) {
				r.open(rc, values[i], true)
			}
		}
		if lit, isLit := n.(*ast.CompositeLit); isLit {
			givenFields(rc.info, lit, func(field types.Object, value ast.Expr) {
				if isCmdDir(field) {
					r.open(rc, value, true)
				}
			})
		}
		if call, isCall := n.(*ast.CallExpr); isCall {
			r.readCall(rc, call)
		} else if e, isExpr := n.(ast.Expr); isExpr && rc.info.Types[e].Value != nil && isServedDirectory(rc.info.TypeOf(e)) {
			r.open(rc, e, true)
		}
		return true
	})
}

// readDirectory records how the code asks for its directory, or runs a command in it.
func (r *placeReader) readDirectory(rc reachedCode) {
	given := givenDirectory(rc.info, rc.body)
	for n, how := range commandUses(rc.info, rc.body) {
		if how == noDir && r.mayRunAt(rc, n) {
			r.say(rc, how, n)
		}
	}
	ast.Inspect(rc.body, func(n ast.Node) bool {
		if id, isName := n.(*ast.Ident); isName && !given[id] {
			if fn, isFunc := rc.info.Uses[id].(*types.Func); isFunc && asksDirectory[fn.FullName()] && r.mayRunAt(rc, id) {
				r.say(rc, "calls "+fn.FullName(), id)
			}
		}
		return true
	})
}

// readCall judges each path the call itself opens, or takes for a directory.
func (r *placeReader) readCall(rc reachedCode, call *ast.CallExpr) {
	for _, arg := range openedBy(rc.info, call) {
		r.open(rc, arg, false)
	}
	fn := callee(rc.info, call)
	empty, takes := takesDirectory[fullName(fn)]
	if rc.info.Types[ast.Unparen(call.Fun)].IsType() && isServedDirectory(rc.info.TypeOf(call)) {
		empty, takes = true, true
	}
	if takes {
		r.open(rc, call.Args[0], empty)
	}
	for _, arg := range systemPaths(rc.info, call, fn) {
		r.open(rc, arg, false)
	}
}

// systemPaths are the arguments that name a path in a system call of fn, or in one of package net on a Unix socket.
func systemPaths(info *types.Info, call *ast.CallExpr, fn *types.Func) []ast.Expr {
	switch {
	case fn == nil || fn.Pkg() == nil:
	case isPathSyscall(fn):
		return slices.DeleteFunc(slices.Clone(call.Args), func(e ast.Expr) bool { return !isTextType(info.TypeOf(e)) })
	case opensSocket(info, call, fn):
		return call.Args[1:2]
	}
	return nil
}

// opensSocket reports a call of package net whose argument 1 is the path of a Unix socket.
func opensSocket(info *types.Info, call *ast.CallExpr, fn *types.Func) bool {
	if fn.Pkg().Path() != "net" || len(call.Args) < 2 {
		return false
	}
	network, _ := constantText(info, call.Args[0])
	return strings.HasPrefix(network, "unix")
}

// isServedDirectory reports net/http's type Dir, whose value opens files in the directory it names.
func isServedDirectory(t types.Type) bool {
	return t != nil && types.TypeString(t, nil) == "net/http.Dir"
}

// open judges the path e that the code opens; joined reports that an empty one names the code's own directory.
func (r *placeReader) open(rc reachedCode, e ast.Expr, joined bool) {
	if r.mayRunAt(rc, e) {
		r.start(rc, e, textSource{code: rc, expr: e, result: anyResult, joined: joined})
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
