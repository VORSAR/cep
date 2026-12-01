package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"
)

// fmtRefusals applies §2.11's fmt row to a production unit's non-test files: %+v and %#v show the field names of every
// struct an argument's static type reaches, %T and %#v the type names. An argument whose static type is, or reaches
// through pointer, slice, array, map, channel or struct-field elements, a non-empty interface I can hold at run time a
// value of any type implementing I, made in any unit: read as every named non-interface type and struct literal R the
// module's units reference for which R or *R implements I (types.Implements). The empty interface, or a type
// parameter whose constraint is empty or carries type terms, may hold any type: read, as the design note does, as
// every type the unit references. From each type it can hold the reach goes on through that type's own fields and
// elements (%+v and %#v print a nested struct's field names too), transitively. %T spells the dynamic type: a named
// type by its name (and its type arguments), not the types it contains; a type literal through its elements; a struct
// literal with its fields' names; a type parameter as each type it can hold. implementers is shared by the side's
// units.
func (c *typeCheckedSide) fmtRefusals(cu typeCheckedUnit, m *renameMap, byID map[string][]target,
	implementers *moduleImplementers) []reflectiveRefusal {
	var found []reflectiveRefusal
	held := &unitHeldTypes{cu: cu, implementers: implementers}
	for _, name := range cu.unit.files {
		for n := range ast.Preorder(c.files[name]) {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				continue
			}
			for _, pa := range fmtPrintedArgs(cu.info, call) {
				pos := c.fset.Position(pa.expr.Pos())
				for _, id := range c.printedNameIDs(cu.info.Types[pa.expr].Type, pa, held) {
					for _, tg := range byID[id] {
						found = append(found, readByNameRefusal(m, tg, "fmt", fmt.Sprintf("%s:%d", pos.Filename, pos.Line)))
					}
				}
			}
		}
	}
	return found
}

// printedNameIDs returns the ids of the names a printed argument of static type static shows, read as fmtRefusals
// states: with fields, everything the static type and the types its interfaces can hold reach, transitively; with
// type names only (%T), the spelling of the static type or, for an interface, of each type it can hold.
func (c *typeCheckedSide) printedNameIDs(static types.Type, pa printedArg, held *unitHeldTypes) []string {
	switch {
	case pa.fields:
		walk := walkTypeStructs(static)
		for i := 0; i < len(walk.interfaces); i++ { // the walk grows: a held type can reach another interface
			for _, t := range held.heldBy(walk.interfaces[i]) {
				walk.add(t, "")
			}
		}
		return c.nameIDs(walk, true, pa.typeNames)
	case pa.typeNames:
		spelling := &typeSpelling{side: c, held: held, seen: map[types.Type]bool{}}
		if iface, ok := static.Underlying().(*types.Interface); ok { // a type parameter's: its constraint
			for _, t := range held.heldBy(iface) {
				spelling.add(t)
			}
		} else {
			spelling.add(static)
		}
		return spelling.ids
	}
	return nil
}

// typeSpelling collects the ids of the names %T spells for the types added (fmtRefusals' reading).
type typeSpelling struct {
	side *typeCheckedSide
	held *unitHeldTypes
	seen map[types.Type]bool
	ids  []string
}

// add records the names t's spelling shows: a named type's name and its type arguments' spellings; a struct literal's
// fields' names and their types' spellings; a type parameter's held types'; any other type's elements' (innerTypes).
func (s *typeSpelling) add(t types.Type) {
	if t == nil || s.seen[t] {
		return
	}
	s.seen[t] = true
	switch t := t.(type) {
	case *types.Named:
		s.ids = append(s.ids, s.side.objectID(t.Obj()))
		for arg := range t.TypeArgs().Types() {
			s.add(arg)
		}
	case *types.Struct:
		for f := range t.Fields() {
			s.ids = append(s.ids, s.side.objectID(f))
			s.add(f.Type())
		}
	case *types.TypeParam:
		constraint, _ := t.Underlying().(*types.Interface)
		for _, held := range s.held.heldBy(constraint) {
			s.add(held)
		}
	default:
		for _, inner := range innerTypes(t) {
			s.add(inner)
		}
	}
}

// moduleImplementers answers which types the side's module units reference implement a non-empty interface; the
// module-wide walk is built on first need and each interface's answer kept.
type moduleImplementers struct {
	units       []typeCheckedUnit
	referenced  *referencedStructWalk
	byInterface map[*types.Interface][]types.Type
}

// of returns the named non-interface types and struct literals the module's units reference that, or whose pointers,
// implement iface, in first-reached order.
func (mi *moduleImplementers) of(iface *types.Interface) []types.Type {
	if held, ok := mi.byInterface[iface]; ok {
		return held
	}
	if mi.referenced == nil {
		mi.referenced = &referencedStructWalk{seen: map[types.Type]bool{}}
		for _, cu := range mi.units {
			mi.referenced.addUnit(cu)
		}
	}
	var held []types.Type
	for _, t := range mi.referenced.holdable {
		if !types.IsInterface(t) && canHold(iface, t) {
			held = append(held, t)
		}
	}
	mi.byInterface[iface] = held
	return held
}

// unitHeldTypes answers, for one unit, which types a value of an interface can hold (fmtRefusals' reading); the
// unit's walk is built on first need.
type unitHeldTypes struct {
	cu           typeCheckedUnit
	referenced   *referencedStructWalk
	implementers *moduleImplementers
}

// heldBy returns the types a value of interface iface can hold: the module's implementers of a non-empty iface; every
// type the unit references when iface is nil, empty or carries type terms.
func (u *unitHeldTypes) heldBy(iface *types.Interface) []types.Type {
	if iface != nil && !iface.Empty() && iface.IsMethodSet() {
		return u.implementers.of(iface)
	}
	if u.referenced == nil {
		u.referenced = walkUnitStructs(u.cu)
	}
	return u.referenced.holdable
}

// canHold reports whether a value of interface iface can hold a t: t or *t implements it; an uninstantiated generic
// type is read as able (types.Implements leaves it unspecified).
func canHold(iface *types.Interface, t types.Type) bool {
	if named, ok := t.(*types.Named); ok && named.TypeParams().Len() > named.TypeArgs().Len() {
		return true
	}
	return types.Implements(t, iface) || types.Implements(types.NewPointer(t), iface)
}

// printedArg is one argument of a fmt call whose names the call prints: field names, type names, or both.
type printedArg struct {
	expr              ast.Expr
	fields, typeNames bool
}

// fmtCall returns, for a call of a fmt function with a format (Printf, Sprintf, Errorf, Fprintf, Appendf; Print,
// Println, Sprint, … print %v-like defaults, showing no names), the arguments after it and its constant value.
func fmtCall(info *types.Info, call *ast.CallExpr) (args []ast.Expr, format constant.Value) {
	callee, _ := ast.Unparen(call.Fun).(*ast.Ident)
	if sel, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSelector {
		callee = sel.Sel
	}
	fn, isFunc := info.Uses[callee].(*types.Func)
	if !isFunc || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
		return nil, nil
	}
	at, known := map[string]int{"Printf": 0, "Sprintf": 0, "Errorf": 0, "Fprintf": 1, "Appendf": 1}[fn.Name()]
	if !known || len(call.Args) <= at {
		return nil, nil
	}
	return call.Args[at+1:], info.Types[call.Args[at]].Value
}

// fmtPrintedArgs returns the arguments of a fmt call that its format prints by name, every one for a non-constant
// format; a spread argument (args...) stands for every argument from its position on.
func fmtPrintedArgs(info *types.Info, call *ast.CallExpr) []printedArg {
	args, format := fmtCall(info, call)
	var printed []printedArg
	if format == nil || format.Kind() != constant.String {
		for _, arg := range args {
			printed = append(printed, printedArg{expr: arg, fields: true, typeNames: true})
		}
		return printed
	}
	for _, v := range fmtVerbs(constant.StringVal(format)) {
		i := v.index
		if call.Ellipsis.IsValid() {
			i = min(i, len(args)-1)
		}
		if fields, typeNames := v.printsNames(); i >= 0 && i < len(args) {
			printed = append(printed, printedArg{expr: args[i], fields: fields, typeNames: typeNames})
		}
	}
	return printed
}

// fmtVerb is one format directive: its verb, its flags, width and precision, and the index of the argument it prints.
type fmtVerb struct {
	verb  byte
	flags string
	index int
}

// printsNames reports whether the directive prints field names (%+v, %#v) and type names (%T, %#v).
func (v fmtVerb) printsNames() (fields, typeNames bool) {
	sharp := strings.Contains(v.flags, "#")
	return v.verb == 'v' && (sharp || strings.Contains(v.flags, "+")), v.verb == 'T' || v.verb == 'v' && sharp
}

// fmtVerbs returns the directives of format that print an argument, in order, numbering the arguments as fmt does:
// one per directive and one per '*' before it, an explicit [n] setting the number.
func fmtVerbs(format string) []fmtVerb {
	var verbs []fmtVerb
	next := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		v, span := fmtDirective(format[i+1:], next)
		i += span
		if v.verb != 0 && v.verb != '%' {
			verbs = append(verbs, v)
			next = v.index + 1
		}
	}
	return verbs
}

// fmtDirective reads one directive after its '%', next being the argument it prints unless it says otherwise: the
// directive (verb 0 when the format ends first) and the bytes it spans.
func fmtDirective(s string, next int) (fmtVerb, int) {
	v := fmtVerb{index: next}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '*':
			v.index++
		case c == '[':
			end := strings.IndexByte(s[i:], ']')
			if end < 0 {
				return fmtVerb{}, len(s)
			}
			if n, err := strconv.Atoi(s[i+1 : i+end]); err == nil {
				v.index = n - 1
			}
			i += end
		case strings.IndexByte("+#- 0123456789.", c) >= 0:
			v.flags += string(c)
		default:
			v.verb = c
			return v, i + 1
		}
	}
	return fmtVerb{}, len(s)
}

// reflectNameRefusals applies §2.11's last row: once a test file of a package directory reads a name through reflect
// (readsReflectName), each constant string of that directory's test files that spells a renamed type, field or method
// (reflectSpellings) refuses its entry, unless a literals entry edits it: the proof does not follow the name to what
// it is compared with, so a comparison may live in any of those files. Failure text that only prints a name holds no
// such string.
func (c *typeCheckedSide) reflectNameRefusals(m *renameMap, targets []target) []reflectiveRefusal {
	spelled := map[string][]target{}
	for _, tg := range targets {
		for _, spelling := range reflectSpellings(tg.obj) {
			spelled[spelling] = append(spelled[spelling], tg)
		}
	}
	if len(spelled) == 0 {
		return nil
	}
	reading := map[string]bool{}
	for _, cu := range c.units {
		for _, name := range testFilesOf(cu) {
			reading[path.Dir(name)] = reading[path.Dir(name)] || c.readsReflectName(cu.info, name)
		}
	}
	var found []reflectiveRefusal
	for _, cu := range c.units {
		for _, name := range testFilesOf(cu) {
			if reading[path.Dir(name)] {
				found = append(found, c.spelledNameRefusals(cu.info, name, m, reachableSpellings(cu, spelled))...)
			}
		}
	}
	return found
}

// spelledNameRefusals refuses the entries of spelled (a spelling → its targets) that a constant string of the test
// file name spells, unless a literals entry edits it.
func (c *typeCheckedSide) spelledNameRefusals(info *types.Info, name string, m *renameMap,
	spelled map[string][]target) []reflectiveRefusal {
	var found []reflectiveRefusal
	for n := range ast.Preorder(c.files[name]) {
		expr, value := c.comparableString(info, n)
		if len(spelled[value]) == 0 || c.literalsEdit(expr, m) {
			continue
		}
		pos := c.fset.Position(expr.Pos())
		for _, tg := range spelled[value] {
			found = append(found, readByNameRefusal(m, tg, "reflect", fmt.Sprintf("%s:%d", pos.Filename, pos.Line)))
		}
	}
	return found
}

// reachableSpellings keeps the targets of spelled declared in the unit's package or a package it imports, directly
// or through others: a value the unit's test reads by reflect has a type of its test binary.
func reachableSpellings(cu typeCheckedUnit, spelled map[string][]target) map[string][]target {
	linked := map[string]bool{} // the package paths of the unit's test binary
	var link func(p *types.Package)
	link = func(p *types.Package) {
		if !linked[p.Path()] {
			linked[p.Path()] = true
			for _, imported := range p.Imports() {
				link(imported)
			}
		}
	}
	link(cu.pkg)
	reachable := map[string][]target{}
	for spelling, tgs := range spelled {
		for _, tg := range tgs {
			if linked[tg.obj.Pkg().Path()] {
				reachable[spelling] = append(reachable[spelling], tg)
			}
		}
	}
	return reachable
}

// testFilesOf are the unit's _test.go files.
func testFilesOf(cu typeCheckedUnit) []string {
	return slices.DeleteFunc(slices.Clone(cu.unit.files), func(name string) bool {
		return !strings.HasSuffix(name, "_test.go")
	})
}

// reflectSpellings are the strings reflect shows for an object: a type's name and its name after the package's
// (reflect.Type.String), a field's or a method's name; none for any other object.
func reflectSpellings(obj types.Object) []string {
	switch obj := obj.(type) {
	case *types.TypeName:
		return []string{obj.Name(), obj.Pkg().Name() + "." + obj.Name()}
	case *types.Var:
		if obj.IsField() {
			return []string{obj.Name()}
		}
	case *types.Func:
		if obj.Signature().Recv() != nil {
			return []string{obj.Name()}
		}
	}
	return nil
}

// readsReflectName reports whether the file reads a name through package reflect: a Type's Name or String, a
// StructField's or Method's Name, or a lookup of a field or method by its name.
func (c *typeCheckedSide) readsReflectName(info *types.Info, name string) bool {
	for n := range ast.Preorder(c.files[name]) {
		id, ok := n.(*ast.Ident)
		if !ok {
			continue
		}
		obj := info.Uses[id]
		if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "reflect" {
			continue
		}
		if field, isField := obj.(*types.Var); isField && field.Name() == "Name" {
			return true
		}
		if method, isFunc := obj.(*types.Func); isFunc && slices.Contains([]string{"(reflect.Type).Name",
			"(reflect.Type).String", "(reflect.Type).FieldByName", "(reflect.Type).FieldByNameFunc",
			"(reflect.Type).MethodByName", "(reflect.Value).FieldByName", "(reflect.Value).FieldByNameFunc",
			"(reflect.Value).MethodByName"}, method.FullName()) {
			return true
		}
	}
	return false
}

// comparableString is the constant string at n: a string literal, a concatenation, or a name of a constant declared
// outside the test files (one declared in them is read at its literal). expr is nil for any other node.
func (c *typeCheckedSide) comparableString(info *types.Info, n ast.Node) (expr ast.Expr, value string) {
	switch n := n.(type) {
	case *ast.BasicLit:
		expr = n
	case *ast.BinaryExpr:
		expr = n
	case *ast.Ident:
		constantName, isConst := info.Uses[n].(*types.Const)
		if !isConst || constantName.Val().Kind() != constant.String ||
			strings.HasSuffix(c.fset.Position(constantName.Pos()).Filename, "_test.go") {
			return nil, ""
		}
		return n, constant.StringVal(constantName.Val())
	}
	if expr == nil {
		return nil, ""
	}
	value, _ = constantString(info, expr)
	return expr, value
}

// calleeName is the name a call spells its callee by: f in f(…) and x.f(…); "" for any other callee.
func calleeName(call *ast.CallExpr) string {
	switch callee := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return callee.Name
	case *ast.SelectorExpr:
		return callee.Sel.Name
	}
	return ""
}

// mapKeyNames are the keys of the composite literal value that initialises the variable named variable.
func mapKeyNames(info *types.Info, variable string, value ast.Expr) []grammarName {
	composite, isComposite := ast.Unparen(value).(*ast.CompositeLit)
	if !isComposite {
		return nil
	}
	var found []grammarName
	for _, element := range composite.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			found = append(found, grammarName{info: info, expr: pair.Key, text: variable + " key %q", isKey: true})
		}
	}
	return found
}
