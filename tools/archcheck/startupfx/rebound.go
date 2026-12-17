package startupfx

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
)

// A call through a package-level function variable runs the function literal the variable is declared with only when
// nothing ever rebinds it. The rebound variables are those some code of the module assigns or takes the address of, at
// start-up or later, keyed by package path and name since a package's test variant declares its variables anew. A file
// this machine's build leaves out has no types, nor has a library's code here: any name either assigns or takes the
// address of counts, a library's for the libraries' own variables alone, since it can name none of the module's.

// varKey identifies a package-level variable across its package's test variants.
func varKey(v *types.Var) string { return v.Pkg().Path() + "." + v.Name() }

// isPackageLevel reports a package-level variable.
func isPackageLevel(v *types.Var) bool { return v.Pkg() != nil && v.Parent() == v.Pkg().Scope() }

// isRebound reports a package-level variable some code rebinds or takes the address of.
func (p *program) isRebound(v *types.Var) bool {
	if p.rebound == nil {
		p.rebound = map[string]bool{}
		for _, k := range p.byPath {
			for _, f := range k.files {
				if k.entry.isMain() {
					p.markRebound(k, f)
				}
			}
		}
	}
	if p.rebound[varKey(v)] || p.untyped[v.Name()] {
		return true
	}
	return !p.isModules(v.Pkg()) && p.libraryNames()[v.Name()]
}

// libraryNames are the names the libraries' code rebinds or takes the address of.
func (p *program) libraryNames() map[string]bool {
	if p.library == nil {
		p.library = map[string]bool{}
		for _, k := range p.byPath {
			for _, f := range k.files {
				if !k.entry.isMain() {
					markNames(f, p.library)
				}
			}
		}
	}
	return p.library
}

// markRebound records the package-level variables f rebinds or takes the address of.
func (p *program) markRebound(k *pkg, f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		targets := reboundTargets(n)
		if sel, ok := n.(*ast.SelectorExpr); ok && takesAddress(k.info.Selections[sel]) {
			targets = []ast.Expr{sel.X}
		}
		for _, id := range targetNames(targets) {
			if v, ok := k.info.Uses[id].(*types.Var); ok && isPackageLevel(v) {
				p.rebound[varKey(v)] = true
			}
		}
		return true
	})
}

// takesAddress reports a selected method whose pointer receiver is its operand's address, taken with no & in sight.
func takesAddress(sel *types.Selection) bool {
	if sel == nil || sel.Kind() != types.MethodVal || isPointerType(sel.Recv()) {
		return false
	}
	recv := sel.Obj().(*types.Func).Signature().Recv()
	return recv != nil && isPointerType(recv.Type())
}

// markNames records in names every name f rebinds or takes the address of, a name anything is selected from included:
// with no types, the selected may be a method that takes its address.
func markNames(f *ast.File, names map[string]bool) {
	ast.Inspect(f, func(n ast.Node) bool {
		targets := reboundTargets(n)
		if sel, ok := n.(*ast.SelectorExpr); ok {
			targets = []ast.Expr{sel.X}
		}
		for _, id := range targetNames(targets) {
			names[id.Name] = true
		}
		return true
	})
}

// reboundTargets are the expressions n assigns or takes the address of with &.
func reboundTargets(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.RangeStmt:
		return []ast.Expr{n.Key, n.Value}
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			return []ast.Expr{n.X}
		}
	}
	return nil
}

// targetNames are the names among targets: x, or the X of p.X.
func targetNames(targets []ast.Expr) []*ast.Ident {
	var out []*ast.Ident
	for _, t := range targets {
		switch t := ast.Unparen(t).(type) {
		case *ast.Ident:
			out = append(out, t)
		case *ast.SelectorExpr:
			out = append(out, t.Sel)
		}
	}
	return out
}

// variable judges a call through the variable v: one declared with a function literal and never rebound runs that
// literal; any other may run a function the judge cannot name.
func (w *walker) variable(v *types.Var, c *ast.CallExpr) string {
	src := w.p.varSource(v)
	lit, ok := ast.Unparen(src.value).(*ast.FuncLit)
	if !ok || !isPackageLevel(v) || w.p.isRebound(v) {
		return "calls the function value " + varName(v, c.Fun)
	}
	if r := w.exprs(c.Args...); r != "" {
		return r
	}
	if r := w.followed(code{k: src.k, node: lit, typ: lit.Type, body: lit.Body}); r != "" {
		return "calls " + varKey(v) + ": " + r
	}
	return ""
}

// A library's variable holds one value for every start-up that reads it only when no library changes it after its own
// package has set it: crypto's table of hashes fills as each package that registers one starts, so what a read gives
// depends on which packages the binary links and on their order. A variable counts as changed unless the libraries'
// source shows that none changes it: they only read it, or copy out of it what holds no reference through which its
// memory could be written. Code its own package runs as it starts may set it, since that is over before another
// package reads it, and that package's own start-up reads it in one order in every binary. Not seen: an assembly file
// or a linkname directive of another package that writes a variable its package gives a value.

// fixedLibraryVariable is the one variable a reference to whose memory is known to be only read: package time passes
// time.UTC on as every UTC time's location, and writes no field of it.
const fixedLibraryVariable = "time.UTC"

// varUse is what code does with a variable it names, each more than the one before it.
type varUse int

const (
	partOf  varUse = iota - 1 // is an expression that still is memory of the variable
	reads                     // reads it, or part of it, and keeps nothing of it
	passes                    // copies it, or part of it, to where this expression does not show
	selects                   // selects a field or a method, which may take its address, with no types to say which
	sets                      // assigns it, or memory behind it
	changes                   // takes its address, or calls a method that does
)

// mayChange reports a library's variable that some library may change after its package has set it.
func (p *program) mayChange(v *types.Var) bool {
	if p.isModules(v.Pkg()) || v.Pkg().Path() == p.starting || varKey(v) == fixedLibraryVariable {
		return false
	}
	k := p.byPath[v.Pkg().Path()]
	if k == nil || p.withBodies(k).fault != "" {
		return true
	}
	if k.changed == nil {
		k.changed = changedAtHome(k)
	}
	return k.changed[v.Name()] || v.Exported() && p.changedAbroad(v)
}

// changedAbroad reports an exported variable that a library other than its own may change. Their code has no types
// here, so any part of it they copy may hold what its type does.
func (p *program) changedAbroad(v *types.Var) bool {
	abroad := p.usesAbroad()
	use := max(abroad[v.Pkg().Path()+"."], abroad[varKey(v)])
	switch {
	case use >= passes && holdsReference(v.Type(), nil):
		return true
	case use == selects:
		return types.NewMethodSet(types.NewPointer(v.Type())).Len() > types.NewMethodSet(v.Type()).Len()
	}
	return use >= sets
}

// changedAtHome are the variables of the library k that k's own code may change once it has started, by name: one its
// functions, or the literals its init functions make, set or take the address of, or whose references they pass on; and
// one nothing in k gives a value, which something outside its Go files must.
func changedAtHome(k *pkg) map[string]bool {
	changed, given := map[string]bool{}, map[string]bool{}
	for _, f := range k.files {
		for _, d := range f.Decls {
			gd, isGen := d.(*ast.GenDecl)
			eachIdent(d, func(stack []ast.Node) { k.useAtHome(stack, isGen || isInit(d), changed, given) })
			if isGen && gd.Tok == token.VAR {
				k.markGiven(gd, given)
			}
		}
	}
	for name, ok := range given {
		changed[name] = changed[name] || !ok
	}
	return changed
}

// useAtHome records the use of the last of stack when it names a variable of k's own: one that sets it as k starts
// gives it its value, and any that may write it later changes it.
func (k *pkg) useAtHome(stack []ast.Node, atStart bool, changed, given map[string]bool) {
	v, ok := k.info.Uses[stack[len(stack)-1].(*ast.Ident)].(*types.Var)
	if !ok || !isPackageLevel(v) || v.Pkg().Path() != k.entry.path() {
		return
	}
	use, e := useOf(stack, k.info)
	inLiteral := slices.ContainsFunc(stack, func(n ast.Node) bool { _, ok := n.(*ast.FuncLit); return ok })
	switch {
	case use == sets && atStart && !inLiteral:
		given[v.Name()] = true
	case use >= sets, use == passes && holdsReference(k.info.TypeOf(e), nil):
		changed[v.Name()] = true
	}
}

// markGiven records in given which of gd's variables have a value: an initialiser, or a type with the one value.
func (k *pkg) markGiven(gd *ast.GenDecl, given map[string]bool) {
	for _, spec := range gd.Specs {
		vs := spec.(*ast.ValueSpec)
		for _, n := range vs.Names {
			st, ok := k.info.TypeOf(n).Underlying().(*types.Struct)
			given[n.Name] = given[n.Name] || len(vs.Values) > 0 || ok && st.NumFields() == 0
		}
	}
}

// usesAbroad are what the libraries' code does with the exported names of the packages it imports, by package path and
// name, the most it does with each; with no types, a name that is no variable is among them. A dot import, whose names
// nothing marks, changes every name of its package ("<path>.").
func (p *program) usesAbroad() map[string]varUse {
	if p.abroad == nil {
		p.abroad = map[string]varUse{}
		for _, k := range p.byPath {
			for _, f := range k.files {
				if !k.entry.isMain() {
					p.markAbroad(k, f)
				}
			}
		}
	}
	return p.abroad
}

// markAbroad records what f, a file of the library k, does with the names of the packages it imports.
func (p *program) markAbroad(k *pkg, f *ast.File) {
	imported := importedNames(k, f)
	if path, ok := imported["."]; ok {
		p.abroad[path+"."] = changes
	}
	eachIdent(f, func(stack []ast.Node) {
		if len(stack) < 2 {
			return
		}
		sel, ok := stack[len(stack)-2].(*ast.SelectorExpr)
		if !ok || sel.Sel != stack[len(stack)-1] {
			return
		}
		if x, ok := sel.X.(*ast.Ident); ok && imported[x.Name] != "" {
			use, _ := useOf(stack, &types.Info{})
			key := imported[x.Name] + "." + sel.Sel.Name
			p.abroad[key] = max(p.abroad[key], use)
		}
	})
}

// importedNames maps the name each import of k's file f goes by to its package's path. Package unsafe, which has no
// variable, is left out.
func importedNames(k *pkg, f *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if im := k.imports[path]; err == nil && im != nil {
			name := im.types.Name()
			if spec.Name != nil {
				name = spec.Name.Name
			}
			names[name] = im.types.Path()
		}
	}
	return names
}

// eachIdent calls f for every identifier of root, with the nodes holding it, the identifier last.
func eachIdent(root ast.Node, f func(stack []ast.Node)) {
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		if _, ok := n.(*ast.Ident); ok {
			f(stack)
		}
		return true
	})
}

// useOf is what the code does with the variable the last of stack names, and the largest expression that still is
// memory of the variable, which it does it with. An info with no types reads every selection as selects.
func useOf(stack []ast.Node, info *types.Info) (varUse, ast.Expr) {
	e, least := stack[len(stack)-1].(ast.Expr), reads
	for i := len(stack) - 2; i >= 0; i-- {
		use := useBy(stack[i], e, info)
		if use != partOf && use != selects {
			return max(least, use), e
		}
		e, least = stack[i].(ast.Expr), max(least, use)
	}
	return passes, e
}

// useBy is what parent, the expression or statement holding e, does with it.
func useBy(parent ast.Node, e ast.Expr, info *types.Info) varUse {
	operand := ast.Expr(nil)
	switch parent := parent.(type) {
	case *ast.ParenExpr, *ast.StarExpr:
		return partOf
	case *ast.SelectorExpr:
		if parent.Sel == e {
			return partOf // the variable's own qualified name
		}
		return selection(info.Selections[parent])
	case *ast.IndexExpr:
		operand = parent.X
	case *ast.SliceExpr:
		operand = parent.X
	default:
		return useIn(parent, e, info)
	}
	if operand == e {
		return partOf
	}
	return reads // an index
}

// selection is what selecting a field or a method does with the operand; nil is a selection no types tell of.
func selection(sel *types.Selection) varUse {
	switch {
	case sel == nil:
		return selects
	case takesAddress(sel):
		return changes
	case sel.Kind() == types.FieldVal:
		return partOf
	}
	return passes
}

// useIn is useBy for a parent that is no part of the variable.
func useIn(parent ast.Node, e ast.Expr, info *types.Info) varUse {
	onlyRead := false
	switch parent := parent.(type) {
	case *ast.UnaryExpr:
		if parent.Op == token.AND {
			return changes
		}
		onlyRead = true
	case *ast.BinaryExpr:
		onlyRead = true
	case *ast.CallExpr:
		onlyRead = parent.Fun == e || isLength(parent, info)
	case *ast.RangeStmt:
		onlyRead = parent.X == e && parent.Value == nil
	}
	switch {
	case onlyRead:
		return reads
	case slices.Contains(writtenBy(parent), e):
		return sets
	}
	return passes
}

// writtenBy are the expressions the statement n stores to.
func writtenBy(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{n.X}
	case *ast.RangeStmt:
		return []ast.Expr{n.Key, n.Value}
	}
	return nil
}

// isLength reports a call of the builtin len or cap.
func isLength(c *ast.CallExpr, info *types.Info) bool {
	id, ok := ast.Unparen(c.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := info.Uses[id].(*types.Builtin)
	return ok && (b.Name() == "len" || b.Name() == "cap")
}

// holdsReference reports a type whose values may refer to memory another holder of the value can write: anything but a
// basic type, a function, which is only called, an error, which is only compared and printed, and what is made of
// these. seen are the types holding t.
func holdsReference(t types.Type, seen []types.Type) bool {
	if t == nil || slices.Contains(seen, t) {
		return t == nil
	}
	if types.Identical(t, types.Universe.Lookup("error").Type()) {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	case *types.Signature:
		return false
	case *types.Array:
		return holdsReference(u.Elem(), append(seen, t))
	case *types.Struct:
		for f := range u.Fields() {
			if holdsReference(f.Type(), append(seen, t)) {
				return true
			}
		}
		return false
	}
	return true
}
