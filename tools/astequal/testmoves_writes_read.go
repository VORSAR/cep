package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
)

// runCode is what one package-level function, or a variable's initialiser as a use of the variable may run it (its
// function literals), does when it runs, as its syntax says.
type runCode struct {
	obj      types.Object
	info     *types.Info
	body     ast.Node
	isTest   bool                  // declared in a test file
	own      map[types.Object]bool // the locals that hold only memory the code made (ownLocals)
	lits     []types.Object        // the parameters of its function literals
	uses     []string              // the declarations it names, by key; a variable it only sets left out
	reads    []string              // the package-level variables among them, by name
	stores   []memoryStore
	targets  []ast.Expr
	calls    []*ast.CallExpr
	returns  []ast.Expr // what its return statements, its function literals' among them, and its named results give
	slices   []*ast.SliceExpr
	switches []*ast.TypeSwitchStmt
	// methodValues are the methods it names as values, each with what it is selected from
	methodValues []*ast.SelectorExpr
}

// runReader reads the declarations of one side on demand.
type runReader struct {
	c        *typeCheckedSide
	k        *symbolicKeyer
	parts    map[string]func() *runCode // each package-level function and variable → its reading
	code     map[string]*runCode        // those read
	types    map[string][]string        // a type → its methods and the types its declaration names
	named    map[string][]*types.Func   // the module's methods by name, which a call through an interface may run
	initial  map[string][]string        // a package-level variable → those its initialiser names, by name
	varTypes map[string]types.Type      // a package-level variable's type, by name
	varReach map[string]*typeReach      // what it may reach, once asked for
	behind   map[string][]types.Type    // what a production function writes behind a parameter, once judged
	results  map[string][]types.Object  // what its results hold, once asked for
	stored   map[string][]storedParam   // what it stores of one parameter behind another, once asked for
	tests    map[string][]string        // a directory → its tests, benchmarks, fuzz targets and examples, sorted
}

// newRunReader lists the declarations of every module file of c.
func newRunReader(c *typeCheckedSide) *runReader {
	r := &runReader{c: c, k: newSymbolicKeyer(c, map[string]string{}), parts: map[string]func() *runCode{},
		code: map[string]*runCode{}, types: map[string][]string{}, named: map[string][]*types.Func{},
		initial: map[string][]string{}, tests: map[string][]string{}, varTypes: map[string]types.Type{},
		varReach: map[string]*typeReach{}, behind: map[string][]types.Type{},
		results: map[string][]types.Object{}, stored: map[string][]storedParam{}}
	for name, f := range c.files {
		info := c.typeInfoOfFile(name)
		if info == nil {
			continue
		}
		for _, decl := range f.Decls {
			for _, part := range declParts(decl) {
				switch obj := info.Defs[part.name].(type) {
				case *types.Func:
					r.function(name, obj, decl.(*ast.FuncDecl), info)
				case *types.Var:
					r.variable(name, obj, part, info)
				case *types.TypeName:
					r.types[r.k.key(obj)] = append(r.types[r.k.key(obj)], r.typeKeys(part.nodes[0], info)...)
				}
			}
		}
	}
	for _, tests := range r.tests {
		slices.Sort(tests)
	}
	return r
}

// function lists one function, a method also under its type and its name, and a test under its directory.
func (r *runReader) function(file string, fn *types.Func, fd *ast.FuncDecl, info *types.Info) {
	key, isTest := r.k.key(fn), strings.HasSuffix(file, "_test.go")
	if tn := receiverTypeName(fn); tn != nil {
		r.types[r.k.key(tn)] = append(r.types[r.k.key(tn)], key)
		r.named[fn.Name()] = append(r.named[fn.Name()], fn)
	} else if isTest && isRunTestName(fn.Name()) {
		r.tests[path.Dir(file)] = append(r.tests[path.Dir(file)], key)
	}
	if fd.Body != nil {
		r.parts[key] = func() *runCode {
			return r.read(&runCode{obj: fn, info: info, body: fd.Body, isTest: isTest, returns: resultNames(fd.Type),
				uses: r.typeKeys(fd.Type, info)}, fieldObjects(info, fd.Recv, fd.Type.Params))
		}
	}
}

// typeKeys are the module's types the node names: a value of a type made of one may hold it, and have its methods.
func (r *runReader) typeKeys(node ast.Node, info *types.Info) []string {
	var keys []string
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if tn, isType := info.Uses[id].(*types.TypeName); isType && r.inModule(tn) {
				keys = append(keys, r.k.key(tn))
			}
		}
		return true
	})
	return keys
}

// variable lists one variable. What a use of it may run is its initialiser's function literals and the functions the
// initialiser names without calling them: what it calls ran when the binary started.
func (r *runReader) variable(file string, v *types.Var, part declPart, info *types.Info) {
	r.varTypes[varName(v)] = v.Type()
	body := &ast.BlockStmt{}
	called := map[ast.Expr]bool{}
	for _, node := range part.nodes {
		ast.Inspect(node, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				body.List = append(body.List, &ast.ExprStmt{X: x})
				return false
			case *ast.CallExpr:
				called[calledExpr(ast.Unparen(x.Fun))] = true
			case *ast.SelectorExpr:
				called[x.Sel] = called[x]
			case *ast.Ident:
				switch obj := info.Uses[x].(type) {
				case *types.Func:
					if !called[x] {
						body.List = append(body.List, &ast.ExprStmt{X: x})
					}
				case *types.Var:
					if isPackageVar(obj) {
						r.initial[varName(v)] = append(r.initial[varName(v)], varName(obj))
					}
				}
			}
			return true
		})
	}
	r.parts[r.k.key(v)] = func() *runCode {
		return r.read(&runCode{obj: v, info: info, body: body, isTest: strings.HasSuffix(file, "_test.go")}, nil)
	}
}

// read gathers rc's facts; given are the function's receiver and parameters.
func (r *runReader) read(rc *runCode, given []types.Object) *runCode {
	sets := map[*ast.Ident]bool{}
	ast.Inspect(rc.body, func(n ast.Node) bool {
		rc.targets = append(rc.targets, assignedTargets(n)...)
		rc.stores = append(rc.stores, storesOf(rc.info, n)...)
		switch x := n.(type) {
		case *ast.FuncLit:
			rc.lits = append(rc.lits, fieldObjects(rc.info, x.Type.Params)...)
			rc.returns = append(rc.returns, resultNames(x.Type)...)
		case *ast.CallExpr:
			rc.calls = append(rc.calls, x)
			rc.stores = append(rc.stores, rc.storesOfValue(x)...)
		case *ast.ReturnStmt:
			rc.returns = append(rc.returns, x.Results...)
		case *ast.TypeSwitchStmt:
			rc.switches = append(rc.switches, x)
		case *ast.SliceExpr:
			rc.slices = append(rc.slices, x)
		case *ast.AssignStmt:
			if x.Tok == token.ASSIGN {
				for _, l := range x.Lhs {
					sets[wholeVariable(rc.info, l)] = true
				}
			}
		case *ast.Ident:
			r.use(rc, x, sets)
		}
		return true
	})
	rc.methodValues = methodValuesOf(rc.info, rc.body)
	rc.own = ownLocals(rc.info, rc.body, rc.stores, append(given, rc.lits...))
	return rc
}

// methodValuesOf are the selections of body that give a method of a value other than to call it.
func methodValuesOf(info *types.Info, body ast.Node) []*ast.SelectorExpr {
	values := uncalled(info, body)
	var found []*ast.SelectorExpr
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if ok && slices.Contains(values, sel.Sel) && info.Selections[sel] != nil &&
			info.Selections[sel].Kind() == types.MethodVal {
			found = append(found, sel)
		}
		return true
	})
	return found
}

// storesOfValue are what a production function's call of a function's value may store: what the function holds, behind
// each argument.
func (rc *runCode) storesOfValue(x *ast.CallExpr) []memoryStore {
	if tv := rc.info.Types[ast.Unparen(x.Fun)]; rc.isTest || tv.IsType() || tv.IsBuiltin() || callee(rc.info, x) != nil {
		return nil
	}
	var stores []memoryStore
	for _, arg := range x.Args {
		stores = append(stores, memoryStore{target: arg, value: x.Fun, into: true})
	}
	return stores
}

// root is the variable a place or a part of a value starts from; nil for another start (rootIdent).
func (rc *runCode) root(e ast.Expr) types.Object {
	if id := rootIdent(rc.info, e); id != nil {
		return rc.info.ObjectOf(id)
	}
	return nil
}

// wholeVariable is the name of the variable target is: x or pkg.x; nil for a part of one or what it refers to.
func wholeVariable(info *types.Info, target ast.Expr) *ast.Ident {
	if reference(info, target) != nil {
		return nil
	}
	id := rootIdent(info, target)
	if id == nil || id.End() != ast.Unparen(target).End() {
		return nil
	}
	return id
}

// use records the package-level declaration x names, unless x only sets it.
func (r *runReader) use(rc *runCode, x *ast.Ident, sets map[*ast.Ident]bool) {
	obj := rc.info.Uses[x]
	if fn, ok := obj.(*types.Func); ok {
		obj = fn.Origin()
	}
	if obj == nil || obj.Pkg() == nil || isLocalVar(obj) || sets[x] {
		return
	}
	rc.uses = append(rc.uses, r.k.key(obj))
	if isPackageVar(obj) {
		rc.reads = append(rc.reads, varName(obj))
	}
}

// reached is the code the declaration key may run: its own and that of every declaration it names, directly or not, a
// type standing for its methods and for the types it is made of.
func (r *runReader) reached(key string) []*runCode { return r.reachedOnce(key, map[string]bool{}) }

// reachedOnce is reached without the declarations seen before, which it adds to.
func (r *runReader) reachedOnce(key string, seen map[string]bool) []*runCode {
	var code []*runCode
	for queue := []string{key}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		if seen[at] {
			continue
		}
		seen[at] = true
		queue = append(queue, r.types[at]...)
		if rc := r.codeOf(at); rc != nil {
			code = append(code, rc)
			queue = append(queue, rc.uses...)
		}
	}
	return code
}

// codeOf is the declaration key's code, read once; nil for another key.
func (r *runReader) codeOf(key string) *runCode {
	if rc, ok := r.code[key]; ok {
		return rc
	}
	if read := r.parts[key]; read != nil {
		r.code[key] = read()
	}
	return r.code[key]
}

// holding are the package-level variables named, with those their initialisers name, whose memory they may hold.
func (r *runReader) holding(named ...string) map[string]bool {
	seen := map[string]bool{}
	for queue := named; len(queue) > 0; queue = queue[1:] {
		if !seen[queue[0]] {
			seen[queue[0]] = true
			queue = append(slices.Clip(queue), r.initial[queue[0]]...)
		}
	}
	return seen
}

// fieldObjects are the variables the named fields of the lists declare.
func fieldObjects(info *types.Info, lists ...*ast.FieldList) []types.Object {
	var objs []types.Object
	for _, list := range lists {
		if list == nil {
			continue
		}
		for _, f := range list.List {
			for _, n := range f.Names {
				if obj := info.Defs[n]; obj != nil {
					objs = append(objs, obj)
				}
			}
		}
	}
	return objs
}

// resultNames are the names a function's type gives its results.
func resultNames(ft *ast.FuncType) []ast.Expr {
	var names []ast.Expr
	if ft.Results != nil {
		for _, f := range ft.Results.List {
			for _, name := range f.Names {
				names = append(names, name)
			}
		}
	}
	return names
}

// varName is a package-level variable's name in a refusal.
func varName(obj types.Object) string { return obj.Pkg().Path() + "." + obj.Name() }
