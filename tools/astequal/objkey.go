package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
)

// target is one go[] entry resolved to the object its go[].object names.
type target struct {
	entry int          // the entry's index in go[]
	id    string       // objectID(obj): one id however many units reach the declaration
	obj   types.Object // any one unit's object for it
}

// resolveTargets resolves every go[] entry of m to its object. An entry that names no object, names several without @k,
// or names a label, a generic type or function or a member of one, or a type alias is refused, its key printed as the
// map writes it, <pkg>.<object>.
func (c *typeCheckedSide) resolveTargets(m *renameMap) (targets []target, refused []string) {
	for i, g := range m.goNames {
		obj, generic, msg := c.resolveEntry(g)
		switch {
		case msg != "":
			refused = append(refused, fmt.Sprintf("go[%d]: %s", i, msg))
		case obj == nil:
			refused = append(refused, fmt.Sprintf("go[%d]: %s has no object %s", i, g.pkg, g.object))
		case unrenameableReason(obj, generic) != "":
			refused = append(refused, fmt.Sprintf("go[%d]: %s.%s is %s", i, g.pkg, g.object, unrenameableReason(obj, generic)))
		default:
			targets = append(targets, target{entry: i, id: c.objectID(obj), obj: obj})
		}
	}
	return targets, refused
}

// resolveEntry returns the entry's object (nil when it names none), whether it is a member of a generic type, and
// the ambiguity message when its local names several objects and no @k picks one.
func (c *typeCheckedSide) resolveEntry(g goRename) (obj types.Object, generic bool, msg string) {
	units := c.unitsOf(g.pkg)
	if !g.path.hasLocal {
		obj, generic = resolveScoped(units, g.path.scope)
		return obj, generic, ""
	}
	return c.resolveLocal(units, g)
}

// resolveScoped resolves Name, Type.Member and Type.outer.inner…: the object, and whether it is a member of a
// generic type. A member path through a type alias returns the alias, refused as one.
func resolveScoped(units []typeCheckedUnit, scope []string) (types.Object, bool) {
	obj := lookupPackageLevel(units, scope[0])
	if len(scope) == 1 {
		return obj, false
	}
	tn, ok := obj.(*types.TypeName)
	switch {
	case !ok:
		return nil, false
	case tn.IsAlias():
		return tn, false
	}
	return memberOf(tn, scope[1:]), isGeneric(tn)
}

// resolveLocal resolves Func#local[@k][.member…] and Type.Method#local[@k][.member…]: the k-th object of the
// local's spelling the declaration declares (the only one when there is no @k), then the member path from it, which
// must then be a type name.
func (c *typeCheckedSide) resolveLocal(units []typeCheckedUnit, g goRename) (types.Object, bool, string) {
	p := g.path
	decl, file := findFuncDecl(c.files, units, p.scope)
	if decl == nil {
		return nil, false, ""
	}
	objs := localsNamed(decl, c.typeInfoOfFile(file), p.local)
	if p.ordinal == 0 && len(objs) > 1 {
		return nil, false, fmt.Sprintf("%s names %d objects; add @1 … @%d", g.object, len(objs), len(objs))
	}
	obj := objectAtOrdinal(objs, p.ordinal)
	if obj == nil || len(p.member) == 0 {
		return obj, false, ""
	}
	tn, ok := obj.(*types.TypeName)
	if !ok {
		return nil, false, ""
	}
	return memberOf(tn, p.member), false, ""
}

// objectAtOrdinal is the k-th of objs (k ≥ 1), or the only one when k is 0; nil when there is no such object (k beyond
// the count, k not a declaration ordinal, or no objects).
func objectAtOrdinal(objs []types.Object, k int) types.Object {
	switch {
	case k > 0 && k <= len(objs):
		return objs[k-1]
	case k == 0 && len(objs) == 1:
		return objs[0]
	}
	return nil
}

// unitsOf returns the checked units of the package path pkg ("<path>_test" for an external test package), the plain
// unit first, then its test variants in check order.
func (c *typeCheckedSide) unitsOf(pkg string) []typeCheckedUnit {
	var units []typeCheckedUnit
	for _, cu := range c.units {
		if cu.unit.path == pkg {
			units = append(units, cu)
		}
	}
	slices.SortStableFunc(units, func(a, b typeCheckedUnit) int {
		return oneIfTrue(a.unit.variant != a.unit.path) - oneIfTrue(b.unit.variant != b.unit.path)
	})
	return units
}

// oneIfTrue is 1 for true, 0 for false.
func oneIfTrue(b bool) int {
	if b {
		return 1
	}
	return 0
}

// lookupPackageLevel returns the package-level object name of the first unit that declares it: the plain unit's, else
// the in-package test variant's (a declaration in a _test.go file); nil when none does.
func lookupPackageLevel(units []typeCheckedUnit, name string) types.Object {
	for _, cu := range units {
		if obj := cu.pkg.Scope().Lookup(name); obj != nil {
			return obj
		}
	}
	return nil
}

// isGeneric reports whether the type name declares type parameters.
func isGeneric(tn *types.TypeName) bool {
	named, ok := tn.Type().(*types.Named)
	return ok && named.TypeParams().Len() > 0
}

// unrenameableReason is the reason the resolved object cannot be renamed ("a label", "a type alias", "a
// generic type or function, or a member of one"); "" when it can. member says the object is a field or method of a
// generic type.
func unrenameableReason(obj types.Object, member bool) string {
	const generic = "a generic type or function, or a member of one"
	switch o := obj.(type) {
	case *types.Label:
		return "a label"
	case *types.TypeName:
		if o.IsAlias() {
			return "a type alias"
		}
		if isGeneric(o) {
			return generic
		}
	case *types.Func:
		if sig := o.Signature(); sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
			return generic
		}
	}
	if member {
		return generic
	}
	return ""
}

// memberOf follows a member path from a named type: the first element a field of its struct (an embedded field by
// its type's name), a method declared on it (not promoted), or an explicit method of its interface; each further
// element a field of the anonymous struct the previous field's type is. nil when an element names nothing.
func memberOf(tn *types.TypeName, names []string) types.Object {
	obj := directMember(tn, names[0])
	for _, name := range names[1:] {
		v, ok := obj.(*types.Var)
		if !ok {
			return nil
		}
		st, ok := v.Type().(*types.Struct)
		if !ok {
			return nil
		}
		obj = fieldNamed(st, name)
	}
	return obj
}

// directMember is a field, declared method or explicit interface method of the named type tn spelled name; nil when
// it has none.
func directMember(tn *types.TypeName, name string) types.Object {
	named, ok := tn.Type().(*types.Named)
	if !ok {
		return nil
	}
	switch u := named.Underlying().(type) {
	case *types.Struct:
		if f := fieldNamed(u, name); f != nil {
			return f
		}
	case *types.Interface:
		for m := range u.ExplicitMethods() {
			if m.Name() == name {
				return m
			}
		}
	}
	for m := range named.Methods() {
		if m.Name() == name {
			return m
		}
	}
	return nil
}

// fieldNamed is st's field spelled name; nil when it has none.
func fieldNamed(st *types.Struct, name string) types.Object {
	for f := range st.Fields() {
		if f.Name() == name {
			return f
		}
	}
	return nil
}

// findFuncDecl finds the top-level declaration a local's scope names, [Func] or [Type Method], in the units' files,
// with the file it is in; nil when there is none.
func findFuncDecl(files map[string]*ast.File, units []typeCheckedUnit, scope []string) (*ast.FuncDecl, string) {
	if len(scope) > 2 {
		return nil, ""
	}
	for _, cu := range units {
		for _, name := range cu.unit.files {
			for _, d := range files[name].Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Name.Name != scope[len(scope)-1] || (fd.Recv == nil) != (len(scope) == 1) {
					continue
				}
				if len(scope) == 1 || receiverBase(fd) == scope[0] {
					return fd, name
				}
			}
		}
	}
	return nil, ""
}

// receiverBase is the base type name of a method's receiver: T in T, *T, T[P] and *T[P, Q].
func receiverBase(fd *ast.FuncDecl) string {
	if id := baseTypeIdent(fd.Recv.List[0].Type); id != nil {
		return id.Name
	}
	return ""
}

// typeInfoOfFile is the facts of the first checked unit that compiles the file; every other unit's objects for that
// file merge with its objects by objectID.
func (c *typeCheckedSide) typeInfoOfFile(file string) *types.Info {
	for _, cu := range c.units {
		if slices.Contains(cu.unit.files, file) {
			return cu.info
		}
	}
	return nil
}

// namedObjects are the objects an identifier names, its definition first: the one it declares or the one it uses, and
// both for an embedded field's, which declares the field and uses its type. A receiver's type parameter is declared and
// used by one identifier as one object. None for the package clause, _ and a type switch's symbol.
func namedObjects(info *types.Info, id *ast.Ident) []types.Object {
	objs := slices.Compact([]types.Object{info.Defs[id], info.Uses[id]})
	return slices.DeleteFunc(objs, func(obj types.Object) bool { return obj == nil })
}

// localsNamed returns the objects spelled name that the top-level declaration declares, in source order: every
// identifier info defines inside it except the declaration's own name and the fields and methods of types declared
// inside it (a member path reaches those) — the receiver, parameters, results, locals of var, :=, const and type,
// function-literal parameters and locals, range variables, labels — plus, for a type switch, the one object per case
// clause that info.Implicits records, in its clause's place.
func localsNamed(decl *ast.FuncDecl, info *types.Info, name string) []types.Object {
	var objs []types.Object
	ast.Inspect(decl, func(n ast.Node) bool {
		var obj types.Object
		switch n := n.(type) {
		case *ast.Ident:
			if n != decl.Name {
				obj = info.Defs[n]
			}
		case *ast.CaseClause:
			obj = info.Implicits[n]
		}
		if obj == nil || obj.Name() != name {
			return true
		}
		if v, ok := obj.(*types.Var); ok && v.IsField() {
			return true
		}
		if _, ok := obj.(*types.Func); !ok {
			objs = append(objs, obj)
		}
		return true
	})
	return objs
}

// recordClauses records, for each object info.Implicits holds for a type switch's case clause, that clause's
// position (its case or default keyword) in c.clauses, for objectID.
func (c *typeCheckedSide) recordClauses(info *types.Info) {
	for n, obj := range info.Implicits {
		if clause, ok := n.(*ast.CaseClause); ok {
			c.clauses[obj] = clause.Pos()
		}
	}
}
