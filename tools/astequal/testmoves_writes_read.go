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
	obj     types.Object
	info    *types.Info
	body    ast.Node
	isTest  bool            // declared in a test file
	uses    []string        // the declarations it names, by key; a variable it only sets left out
	makes   []string        // the module functions a variable's initialiser calls, by key
	valued  []string        // the module functions it names other than to call them, by key
	outside map[string]bool // the functions and the variables outside the module among its uses
	// settings are the functions among its uses that set something for the whole process
	settings []setting
	reads    []string // the package-level variables among its uses, by name
	calls    []*ast.CallExpr
	named    []calledAt                 // the calls among them that name what they call
	vars     map[string][]*ast.Ident    // a package-level variable → the names of it
	locals   map[token.Pos][]*ast.Ident // a local or a parameter, by where it is declared → the names of it
	params   map[token.Pos]bool         // the parameters, by where they are declared; false for a function literal's
	results  map[token.Pos]bool         // the named results, by where they are declared; true for a function literal's
	// returns are what its return statements, its function literals' among them, and its named results give
	returns []ast.Expr
	parents map[ast.Node]ast.Node
	fields  map[token.Pos][]ast.Expr // the values it gives each field, by where that is declared, once asked for
	unread  map[token.Pos]bool       // the fields it may give others
}

// calledAt is a call in a function's code, and the function or method it names.
type calledAt struct {
	rc *runCode
	x  *ast.CallExpr
	fn *types.Func
}

// runReader reads the declarations of one side on demand.
type runReader struct {
	c          *typeCheckedSide
	k          *symbolicKeyer
	parts      map[string]func() *runCode // each package-level function and variable → its reading
	code       map[string]*runCode        // those read
	types      map[string][]string        // a type → its methods and the types its declaration names
	named      map[string][]*types.Func   // the module's methods by name, which a call through an interface may run
	initial    map[string][]string        // a package-level variable → those its initialiser may refer to, by name
	makes      map[string][]string        // a package-level variable → the module functions its initialiser calls
	fixed      map[string]bool            // the variables holding an error no code can change (isFixedVar)
	varTypes   map[string]types.Type      // a package-level variable's type, by name
	values     map[string]typedValue      // a package-level variable → the one value it is declared with
	bindsState map[string]bool            // the variables whose initialiser itself may give a function that keeps state
	bindsOnce  map[string]bool            // those whose initialiser gives one that runs once
	functions  map[string]functionKind    // the functions a variable holds (functionsOf), once asked for
	made       map[string][]string        // a function → the types its code names, once asked for
	held       map[string]map[string]bool // a variable → those whose memory it may refer to, once asked for
	imported   []*types.Package           // the packages the module's files import
	library    []map[string]bool          // the methods of the types outside the module (libraryMethods), once asked for
	followed   map[valueAt]*valueUse      // an expression → where its value goes, once asked for
	cut        map[string]bool            // the types of the elements of the lists the module cuts (isCut), once asked for
	tests      map[string][]string        // a directory → its tests, benchmarks, fuzz targets and examples, sorted
}

// typedValue is an expression with the types of its file.
type typedValue struct {
	info *types.Info
	expr ast.Expr
}

// newRunReader lists the declarations of every module file of c.
func newRunReader(c *typeCheckedSide) *runReader {
	r := &runReader{c: c, k: newSymbolicKeyer(c, map[string]string{}), parts: map[string]func() *runCode{},
		code: map[string]*runCode{}, types: map[string][]string{}, named: map[string][]*types.Func{},
		initial: map[string][]string{}, makes: map[string][]string{}, fixed: map[string]bool{},
		varTypes: map[string]types.Type{}, values: map[string]typedValue{}, bindsState: map[string]bool{},
		bindsOnce: map[string]bool{}, functions: map[string]functionKind{}, made: map[string][]string{},
		held: map[string]map[string]bool{}, followed: map[valueAt]*valueUse{}, tests: map[string][]string{}}
	for name, f := range c.files {
		if info := c.typeInfoOfFile(name); info != nil {
			r.file(name, f, info)
		}
	}
	for _, tests := range r.tests {
		slices.Sort(tests)
	}
	return r
}

// file lists the declarations of one file, and what it imports.
func (r *runReader) file(name string, f *ast.File, info *types.Info) {
	for _, spec := range f.Imports {
		if pkg := info.PkgNameOf(spec); pkg != nil {
			r.imported = append(r.imported, pkg.Imported())
		}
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
			rc := r.read(&runCode{obj: fn, info: info, body: fd.Body, isTest: isTest, returns: resultNames(fd.Type),
				uses: r.typeKeys(fd.Type, info)})
			for _, param := range fieldObjects(info, fd.Recv, fd.Type.Params) {
				rc.params[param.Pos()] = true
			}
			for _, result := range fieldObjects(info, fd.Type.Results) {
				rc.results[result.Pos()] = false
			}
			return rc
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

// variable lists one variable. What a use of it may run is its initialiser's function literals, the functions the
// initialiser names without calling them, and the methods of the types it and the functions it calls make: what it
// calls ran when the binary started.
func (r *runReader) variable(file string, v *types.Var, part declPart, info *types.Info) {
	name, body := varName(v), &ast.BlockStmt{}
	rc := &runCode{obj: v, info: info, body: body, isTest: strings.HasSuffix(file, "_test.go")}
	r.varTypes[name], r.initial[name] = v.Type(), heldByValue(part.nodes, info)
	for _, node := range part.nodes {
		if value, ok := node.(ast.Expr); ok && info.Types[value].IsValue() {
			r.values[name] = typedValue{info, value}
		}
		rc.uses = append(rc.uses, r.typeKeys(node, info)...)
		for _, id := range uncalled(info, node) {
			body.List = append(body.List, &ast.ExprStmt{X: id})
		}
		called := map[ast.Node]bool{}
		inspectOutsideLiterals(node, func(n ast.Node) {
			switch x := n.(type) {
			case *ast.FuncLit:
				body.List = append(body.List, &ast.ExprStmt{X: x})
			case *ast.CallExpr:
				called[ast.Unparen(x.Fun)] = true
				if fn := callee(info, x); fn != nil && r.inModule(fn) {
					rc.makes = append(rc.makes, r.k.key(fn))
				}
			}
			if !called[n] {
				r.binds(name, info, n)
			}
		})
	}
	r.makes[name] = rc.makes
	r.parts[r.k.key(v)] = func() *runCode { return r.read(rc) }
}

// inspectOutsideLiterals does do for each node of the tree of node, a function literal without what it holds.
func inspectOutsideLiterals(node ast.Node, do func(ast.Node)) {
	ast.Inspect(node, func(n ast.Node) bool {
		do(n)
		_, isLit := n.(*ast.FuncLit)
		return !isLit
	})
}

// heldByValue are the package-level variables whose memory the value the nodes give a variable may refer to: those
// named outside its function literals through a type that holds a reference, or whose address or slice it takes.
func heldByValue(nodes []ast.Node, info *types.Info) []string {
	var held []string
	for _, node := range nodes {
		taken := addressed(info, node)
		inspectOutsideLiterals(node, func(n ast.Node) {
			switch x := n.(type) {
			case *ast.SliceExpr:
				if id := rootIdent(info, x); id != nil {
					taken = append(taken, info.ObjectOf(id))
				}
			case *ast.Ident:
				obj := info.Uses[x]
				if isPackageVar(obj) && (holdsMemory(obj.Type()) || slices.Contains(taken, obj)) {
					held = append(held, varName(obj))
				}
			}
		})
	}
	return held
}

// typesMade are the types named by the code the function key may run, which the values it returns may be of.
func (r *runReader) typesMade(key string) []string {
	if made, read := r.made[key]; read {
		return made
	}
	r.made[key] = nil // a function that calls itself makes what the rest of its code does
	var made []string
	for _, rc := range r.reached(key) {
		for _, use := range rc.uses {
			if r.types[use] != nil && !slices.Contains(made, use) {
				made = append(made, use)
			}
		}
	}
	r.made[key] = made
	return made
}

// read gathers rc's facts.
func (r *runReader) read(rc *runCode) *runCode {
	rc.vars, rc.locals, rc.outside = map[string][]*ast.Ident{}, map[token.Pos][]*ast.Ident{}, map[string]bool{}
	rc.params, rc.results, rc.parents = map[token.Pos]bool{}, map[token.Pos]bool{}, parentsIn(rc.body)
	sets := map[*ast.Ident]bool{}
	ast.Inspect(rc.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			rc.literal(x)
		case *ast.ReturnStmt:
			rc.returns = append(rc.returns, x.Results...)
		case *ast.CallExpr:
			rc.called(x)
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
	for _, id := range uncalled(rc.info, rc.body) {
		rc.valued = append(rc.valued, r.k.key(rc.info.Uses[id]))
	}
	return rc
}

// called records the call x.
func (rc *runCode) called(x *ast.CallExpr) {
	rc.calls = append(rc.calls, x)
	if fn := callee(rc.info, x); fn != nil {
		rc.named = append(rc.named, calledAt{rc, x, fn})
	}
}

// literal records the parameters and the results of a function literal of rc's.
func (rc *runCode) literal(x *ast.FuncLit) {
	for _, param := range fieldObjects(rc.info, x.Type.Params) {
		rc.params[param.Pos()] = false
	}
	for _, result := range fieldObjects(rc.info, x.Type.Results) {
		rc.results[result.Pos()] = true
	}
	rc.returns = append(rc.returns, resultNames(x.Type)...)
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

// parentsIn are the nodes of root's tree, each with the one that holds it.
func parentsIn(root ast.Node) map[ast.Node]ast.Node {
	parents := map[ast.Node]ast.Node{}
	var open []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			open = open[:len(open)-1]
			return true
		}
		if len(open) > 0 {
			parents[n] = open[len(open)-1]
		}
		open = append(open, n)
		return true
	})
	return parents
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

// use records what x names; a package-level variable x only sets is no use of it.
func (r *runReader) use(rc *runCode, x *ast.Ident, sets map[*ast.Ident]bool) {
	obj := rc.info.Uses[x]
	if fn, ok := obj.(*types.Func); ok {
		obj = fn.Origin()
	}
	switch {
	case obj == nil || obj.Pkg() == nil:
		return
	case isLocalVar(obj):
		rc.locals[obj.Pos()] = append(rc.locals[obj.Pos()], x)
		return
	case isPackageVar(obj):
		rc.vars[varName(obj)] = append(rc.vars[varName(obj)], x)
	}
	if sets[x] {
		return
	}
	rc.uses = append(rc.uses, r.k.key(obj))
	if fn, isFunc := obj.(*types.Func); isFunc && !r.inModule(fn) {
		rc.outside[fn.FullName()] = true
		r.sets(rc, x, fn)
	}
	if isPackageVar(obj) {
		rc.outside[varName(obj)] = !r.inModule(obj)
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
			for _, fn := range rc.makes {
				queue = append(queue, r.typesMade(fn)...)
			}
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

// varName is a package-level variable's name in a refusal.
func varName(obj types.Object) string { return obj.Pkg().Path() + "." + obj.Name() }
