package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// newSpellings maps each resolved target's objectID to its entry's to: the spellings the before side's keys use
// (design note §2.4 item 3).
func newSpellings(targets []target, m *renameMap) map[string]string {
	spellings := make(map[string]string, len(targets))
	for _, tg := range targets {
		spellings[tg.id] = m.goNames[tg.entry].to
	}
	return spellings
}

// symbolicKeyer prints one side's objects as design note §2.4 item 2's symbolic keys, every element of a key spelled
// through spellings (objectID → new spelling: the before side's map applied; empty on the after side).
type symbolicKeyer struct {
	side      *typeCheckedSide
	spellings map[string]string
	keys      map[string]string     // objectID → key, for every object declared in a module file
	symbols   map[*ast.Ident]string // a type switch's symbol → its clause objects' keys, sorted, joined by |
}

// newSymbolicKeyer keys every object the side's module files declare, file by file in name order, each top-level
// declaration in source order.
func newSymbolicKeyer(c *typeCheckedSide, spellings map[string]string) *symbolicKeyer {
	k := &symbolicKeyer{side: c, spellings: spellings, keys: map[string]string{}, symbols: map[*ast.Ident]string{}}
	unnamedFuncs := map[string]int{} // "<pkg> init" or "<pkg> _" → how many such functions came before
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		info := c.typeInfoOfFile(name)
		for _, d := range c.files[name].Decls {
			k.keyTopLevel(d, info, unnamedFuncs)
		}
	}
	return k
}

// key is obj's symbolic key: a package name as `import "<path>" <name>`, an object declared in a module file as
// keyed, any other object by objectID's non-module form. An instantiated field or method is keyed by its origin.
func (k *symbolicKeyer) key(obj types.Object) string {
	switch o := obj.(type) {
	case *types.PkgName:
		return fmt.Sprintf("import %q %s", o.Imported().Path(), o.Name())
	case *types.Var:
		obj = o.Origin()
	case *types.Func:
		obj = o.Origin()
	}
	id := k.side.objectID(obj)
	if key, ok := k.keys[id]; ok {
		return key
	}
	return id
}

// typeSwitchSymbolKey is the key of a type switch's symbol (v in switch v := x.(type)), which has no object of its
// own: its clause objects' keys, sorted, joined by |. "" for an identifier that is no type switch's symbol.
func (k *symbolicKeyer) typeSwitchSymbolKey(ident *ast.Ident) string {
	return k.symbols[ident]
}

// spellingOf is obj's spelling on this side: its new spelling when the map renames it, else its name.
func (k *symbolicKeyer) spellingOf(obj types.Object) string {
	if s, ok := k.spellings[k.side.objectID(obj)]; ok {
		return s
	}
	return obj.Name()
}

// keyTopLevel keys one top-level declaration's objects; unnamedFuncs numbers init and blank functions per package.
func (k *symbolicKeyer) keyTopLevel(d ast.Decl, info *types.Info, unnamedFuncs map[string]int) {
	switch d := d.(type) {
	case *ast.FuncDecl:
		fn := info.Defs[d.Name]
		pkg := fn.Pkg().Path()
		name := k.funcDeclName(d, fn, info, unnamedFuncs)
		k.keys[k.side.objectID(fn)] = pkg + "." + name
		k.newDeclWalk(pkg+"."+name, info).walk(d)
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			k.keyTopLevelSpec(spec, info)
		}
	}
}

// funcDeclName is a function declaration's <Decl>: Func, Recv.Method, or init@n and _@n (n the function's order
// among the package's functions of that spelling, file name order, then source order).
func (k *symbolicKeyer) funcDeclName(
	d *ast.FuncDecl, fn types.Object, info *types.Info, unnamedFuncs map[string]int,
) string {
	switch {
	case d.Recv != nil:
		return k.spellingOf(info.Uses[baseTypeIdent(d.Recv.List[0].Type)]) + "." + k.spellingOf(fn)
	case d.Name.Name == "init" || d.Name.Name == "_":
		counter := fn.Pkg().Path() + " " + d.Name.Name
		unnamedFuncs[counter]++
		return fmt.Sprintf("%s@%d", d.Name.Name, unnamedFuncs[counter])
	}
	return k.spellingOf(fn)
}

// keyTopLevelSpec keys a top-level var, const or type spec's names as package-level objects, a type's fields and
// methods under the type, and the objects declared inside the spec under its first name.
func (k *symbolicKeyer) keyTopLevelSpec(spec ast.Spec, info *types.Info) {
	switch s := spec.(type) {
	case *ast.ValueSpec:
		pkg := info.Defs[s.Names[0]].Pkg().Path()
		for _, n := range s.Names {
			k.keys[k.side.objectID(info.Defs[n])] = pkg + "." + k.spellingOf(info.Defs[n])
		}
		w := k.newDeclWalk(pkg+"."+k.spellingOf(info.Defs[s.Names[0]]), info)
		if s.Type != nil {
			w.walk(s.Type)
		}
		for _, v := range s.Values {
			w.walk(v)
		}
	case *ast.TypeSpec:
		tn := info.Defs[s.Name]
		decl := tn.Pkg().Path() + "." + k.spellingOf(tn)
		k.keys[k.side.objectID(tn)] = decl
		w := k.newDeclWalk(decl, info)
		w.keyMembers(decl, s.Type, true)
		if s.TypeParams != nil {
			w.walk(s.TypeParams)
		}
		w.walk(s.Type)
	}
}

// declWalk keys the objects declared inside one top-level declaration, in source order (§2.4 item 2's
// <pkg>.<Decl>#… and <pkg>.<Decl>:<label> forms).
type declWalk struct {
	keyer    *symbolicKeyer
	info     *types.Info
	decl     string                // "<pkg>.<Decl>"
	counts   map[string]int        // a spelling → the declared objects of that spelling so far
	literals int                   // the anonymous struct and interface type literals so far
	named    map[ast.Node]bool     // the type literals keyed as a named type's members
	switches []*ast.TypeSwitchStmt // the type switches seen, keyed once the walk is done
}

func (k *symbolicKeyer) newDeclWalk(decl string, info *types.Info) *declWalk {
	return &declWalk{keyer: k, info: info, decl: decl, counts: map[string]int{}, named: map[ast.Node]bool{}}
}

// walk keys the objects n declares, then the symbols of the type switches in it.
func (w *declWalk) walk(n ast.Node) {
	ast.Inspect(n, w.visit)
	for _, sw := range w.switches {
		w.keySwitchSymbol(sw)
	}
	w.switches = nil
}

func (w *declWalk) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.Ident:
		w.keyLocal(w.info.Defs[n])
	case *ast.CaseClause:
		w.keyLocal(w.info.Implicits[n])
	case *ast.TypeSpec:
		tn := w.info.Defs[n.Name]
		w.keyLocal(tn)
		w.keyMembers(w.keyer.keys[w.keyer.side.objectID(tn)], n.Type, true)
	case *ast.StructType, *ast.InterfaceType:
		if !w.named[n] {
			w.literals++
			w.keyMembers(fmt.Sprintf("%s#%d", w.decl, w.literals), n.(ast.Expr), false)
		}
	case *ast.TypeSwitchStmt:
		w.switches = append(w.switches, n)
	}
	return true
}

// keyLocal keys a parameter, result, local, closure local, range variable, type-switch clause object or local type
// as <pkg>.<Decl>#<name>@<k>, and a label as <pkg>.<Decl>:<label>; k counts the declared objects of that spelling,
// labels included as declared does. Fields and functions (a member path keys them) and objects already keyed are
// skipped.
func (w *declWalk) keyLocal(obj types.Object) {
	if obj == nil {
		return
	}
	id := w.keyer.side.objectID(obj)
	if v, ok := obj.(*types.Var); ok && v.IsField() {
		return
	}
	if _, ok := obj.(*types.Func); ok {
		return
	}
	if _, done := w.keyer.keys[id]; done {
		return
	}
	spelling := w.keyer.spellingOf(obj)
	w.counts[spelling]++
	if _, ok := obj.(*types.Label); ok {
		w.keyer.keys[id] = w.decl + ":" + spelling
		return
	}
	w.keyer.keys[id] = fmt.Sprintf("%s#%s@%d", w.decl, spelling, w.counts[spelling])
}

// keyMembers keys the fields and methods of the struct or interface type literal lit as <prefix>.<name> (an embedded
// field by its type's name). For a named type's literal (nested), it also keys the type literals in each field's
// type as <prefix>.<field>.<name>, and marks every literal it keys so the walk does not count it as anonymous.
func (w *declWalk) keyMembers(prefix string, lit ast.Expr, nested bool) {
	var fields *ast.FieldList
	switch t := lit.(type) {
	case *ast.StructType:
		fields = t.Fields
	case *ast.InterfaceType:
		fields = t.Methods
	default:
		return
	}
	if nested {
		w.named[lit] = true
	}
	for _, f := range fields.List {
		names := f.Names
		if _, isStruct := lit.(*ast.StructType); isStruct && len(names) == 0 {
			names = []*ast.Ident{baseTypeIdent(f.Type)}
		}
		for _, n := range names {
			member := w.info.Defs[n]
			w.keyer.keys[w.keyer.side.objectID(member)] = prefix + "." + w.keyer.spellingOf(member)
		}
		if nested && len(names) > 0 {
			w.keyNestedMembers(prefix+"."+w.keyer.spellingOf(w.info.Defs[names[0]]), f.Type)
		}
	}
}

// keyNestedMembers keys the outermost type literals in a named type's field type t under prefix (the field's key).
func (w *declWalk) keyNestedMembers(prefix string, t ast.Expr) {
	ast.Inspect(t, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.StructType, *ast.InterfaceType:
			w.keyMembers(prefix, n.(ast.Expr), true)
			return false
		}
		return true
	})
}

// keySwitchSymbol records the key of the type switch's symbol, when it declares one.
func (w *declWalk) keySwitchSymbol(sw *ast.TypeSwitchStmt) {
	assign, ok := sw.Assign.(*ast.AssignStmt)
	if !ok {
		return
	}
	var keys []string
	for _, clause := range sw.Body.List {
		if obj := w.info.Implicits[clause]; obj != nil {
			keys = append(keys, w.keyer.key(obj))
		}
	}
	slices.Sort(keys)
	w.keyer.symbols[assign.Lhs[0].(*ast.Ident)] = strings.Join(keys, "|")
}

// baseTypeIdent is the identifier naming the type in a receiver or embedded field type: T in T, *T, T[P], *T[P, Q],
// (T) and pkg.T; nil for any other expression.
func baseTypeIdent(t ast.Expr) *ast.Ident {
	for {
		switch e := t.(type) {
		case *ast.StarExpr:
			t = e.X
		case *ast.ParenExpr:
			t = e.X
		case *ast.IndexExpr:
			t = e.X
		case *ast.IndexListExpr:
			t = e.X
		case *ast.SelectorExpr:
			return e.Sel
		case *ast.Ident:
			return e
		default:
			return nil
		}
	}
}
