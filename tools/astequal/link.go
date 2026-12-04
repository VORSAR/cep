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

// linkRefusals judges methods linked through interfaces and embedded fields over the before side: for each mapped
// method X.M its link set L (the methods that must share its name through module interfaces), for each mapped type T
// every field embedding it; every member listed in the map with the same to (else refused; each listed member yields a
// linked line), the module's edge (edgeRefusals) and scope rule 6 (satisfactionRefusals). Refusals and linked lines are
// sorted per entry, the entries in map order. The after side is not read: every judgement is made on the before side,
// its "after" read under spellings.
func linkRefusals(before, _ *typeCheckedSide, m *renameMap, targets []target, spellings map[string]string) (
	refused, linked []string) {
	world := newLinkWorld(before)
	keyer := newSymbolicKeyer(before, nil)
	byID := map[string]target{}
	for _, tg := range targets {
		byID[tg.id] = tg
	}
	satisfaction := world.satisfactionRefusals(m, targets, spellings)
	for _, tg := range targets {
		j := &linkJudgement{world: world, rename: m.goNames[tg.entry], target: tg, spellings: spellings}
		var lines []string
		switch obj := tg.obj.(type) {
		case *types.TypeName:
			j.members = world.embeddedFields(tg.id, keyer)
		case *types.Func:
			if obj.Signature().Recv() == nil {
				continue
			}
			j.members = world.linkSet(tg.id, obj.Name())
			lines = append(j.edgeRefusals(), satisfaction[tg.entry]...)
		default:
			continue
		}
		unlisted, links := j.memberLines(m, byID, keyer)
		lines = append(lines, unlisted...)
		slices.Sort(lines)
		for _, line := range slices.Compact(lines) {
			refused = append(refused, fmt.Sprintf("go[%d]: %s", tg.entry, line))
		}
		linked = append(linked, slices.Compact(links)...)
	}
	return refused, linked
}

// memberLines holds the judgement's members to the map: a refusal for each member not listed with the same to,
// and a linked line, sorted, for each member listed with it.
func (j *linkJudgement) memberLines(m *renameMap, byID map[string]target, keyer *symbolicKeyer) (
	unlisted, links []string) {
	for _, id := range slices.Sorted(maps.Keys(j.members)) {
		member := j.members[id]
		switch listed, ok := byID[id]; {
		case id == j.target.id:
		case ok && m.goNames[listed.entry].to == j.rename.to:
			links = append(links, fmt.Sprintf("linked %s -> %s", keyer.key(member.obj), j.rename.to))
		default:
			unlisted = append(unlisted, fmt.Sprintf("%s is linked to %s (%s); add it to the map with the same to",
				j.key(), keyer.key(member.obj), member.why))
		}
	}
	slices.Sort(links)
	return unlisted, links
}

// embeddedFields is every field of every module unit that embeds the type id names (T or *T, from any package), keyed
// by objectID, each "embedded in <S>" with S its key's owner part.
func (w *linkWorld) embeddedFields(id string, keyer *symbolicKeyer) map[string]linkMember {
	members := map[string]linkMember{}
	for _, cu := range w.side.units {
		for _, obj := range cu.info.Defs {
			if f, ok := obj.(*types.Var); ok && f.Embedded() && scopeEmbeddedID(w.side, f) == id {
				owner := strings.TrimSuffix(strings.TrimPrefix(keyer.key(f), f.Pkg().Path()+"."), "."+f.Name())
				members[w.side.objectID(f)] = linkMember{obj: f, why: "embedded in " + owner}
			}
		}
	}
	return members
}

// linkMember is one method of a link set, or one field embedding a mapped type, with why it joined.
type linkMember struct {
	obj types.Object
	why string // "<type> satisfies <interface>" or "embedded in <S>"; "" for the mapped object itself
}

// linkInterface is one interface the module mentions: a named module interface or an interface literal.
type linkInterface struct {
	typ   types.Type // the named type, or the literal
	iface *types.Interface
	name  string // its name, or its literal, as a message prints it
}

// linkAssertion is one type-assertion or type-switch target in a module file, with its operand's static type.
type linkAssertion struct {
	target, operand types.Type
	at              string // <file:line>
}

// linkView is what one unit sees: its module interfaces, its named non-interface module types, its assertions and
// its conversions to an interface (each with its operand as an assertion's).
type linkView struct {
	interfaces  []linkInterface
	concrete    []*types.Named
	assertions  []linkAssertion
	conversions []linkAssertion
}

// linkWorld is every unit's view of one side, and the interfaces declared outside the module that the units loaded.
type linkWorld struct {
	side    *typeCheckedSide
	views   []linkView
	outside []linkInterface // every interface of a non-module package the type-check loaded, and the universe's error
}

// newLinkWorld collects each unit's view of the side: the named module types of its package and of every module
// package it imports, directly or not, with its function-local ones, as interfaces or concrete types; its interface
// literals; its type assertions and type-switch cases, whatever their target, with their operands; and its conversions
// to an interface. The outside set is every interface of a non-module package the units load, and the universe's
// error.
func newLinkWorld(c *typeCheckedSide) *linkWorld {
	w := &linkWorld{side: c}
	modulePaths := map[string]bool{}
	for _, cu := range c.units {
		modulePaths[cu.unit.path] = true
	}
	outside := map[string]linkInterface{}
	for _, cu := range c.units {
		v := linkView{}
		w.collectPackage(cu.pkg, modulePaths, map[*types.Package]bool{}, &v, outside)
		for _, obj := range cu.info.Defs {
			if tn, ok := obj.(*types.TypeName); ok && tn.Parent() != tn.Pkg().Scope() {
				linkAddTypeName(tn, &v)
			}
		}
		w.collectLiterals(cu, &v)
		w.views = append(w.views, v)
	}
	errorType := types.Universe.Lookup("error").Type()
	outside["error"] = linkInterface{typ: errorType, iface: errorType.Underlying().(*types.Interface), name: "error"}
	for _, name := range slices.Sorted(maps.Keys(outside)) {
		w.outside = append(w.outside, outside[name])
	}
	return w
}

// collectPackage adds a module package's package-level types to the view and walks its imports; a non-module
// package's interfaces go to outside, keyed by their printed name.
func (w *linkWorld) collectPackage(pkg *types.Package, modulePaths map[string]bool, seen map[*types.Package]bool,
	v *linkView, outside map[string]linkInterface) {
	if seen[pkg] {
		return
	}
	seen[pkg] = true
	module := modulePaths[pkg.Path()]
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		switch {
		case !ok || tn.IsAlias():
		case module:
			linkAddTypeName(tn, v)
		default:
			if iface, ok := tn.Type().Underlying().(*types.Interface); ok {
				label := types.TypeString(tn.Type(), (*types.Package).Name)
				outside[label] = linkInterface{typ: tn.Type(), iface: iface, name: label}
			}
		}
	}
	for _, imported := range pkg.Imports() {
		w.collectPackage(imported, modulePaths, seen, v, outside)
	}
}

// linkAddTypeName files a module type name under the view's interfaces or concrete types.
func linkAddTypeName(tn *types.TypeName, v *linkView) {
	named, ok := tn.Type().(*types.Named)
	if !ok || tn.IsAlias() {
		return
	}
	if iface, ok := named.Underlying().(*types.Interface); ok {
		v.interfaces = append(v.interfaces, linkInterface{typ: named, iface: iface, name: tn.Name()})
		return
	}
	v.concrete = append(v.concrete, named)
}

// collectLiterals adds the unit's interface literals (not a type declaration's body: its named interface stands for
// it), its assertion targets with their operands, and its conversions to an interface.
func (w *linkWorld) collectLiterals(cu typeCheckedUnit, v *linkView) {
	declared := map[ast.Expr]bool{}
	for _, name := range cu.unit.files {
		ast.Inspect(w.side.files[name], func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.TypeSpec:
				declared[n.Type] = true
			case *ast.InterfaceType:
				if !declared[n] {
					linkAddLiteral(cu.info.Types[n].Type, v)
				}
			case *ast.TypeAssertExpr:
				if n.Type != nil {
					v.assertions = append(v.assertions, w.newLinkAssertion(cu, n.Type, n.X))
				}
			case *ast.TypeSwitchStmt:
				w.switchAssertions(cu, n, v)
			case *ast.CallExpr:
				w.addConversion(cu, n, v)
			}
			return true
		})
	}
}

// linkAddLiteral files an interface literal's type under the view's interfaces.
func linkAddLiteral(t types.Type, v *linkView) {
	if iface, ok := t.(*types.Interface); ok {
		v.interfaces = append(v.interfaces, linkInterface{typ: iface, iface: iface, name: scopeTypeName(iface)})
	}
}

// addConversion adds a call that converts its one operand to an interface type, as an assertion's site.
func (w *linkWorld) addConversion(cu typeCheckedUnit, call *ast.CallExpr, v *linkView) {
	if tv := cu.info.Types[call.Fun]; tv.IsType() && types.IsInterface(tv.Type) && len(call.Args) == 1 {
		v.conversions = append(v.conversions, w.newLinkAssertion(cu, call.Fun, call.Args[0]))
	}
}

// switchAssertions adds each case type of a type switch as an assertion on the switch's operand.
func (w *linkWorld) switchAssertions(cu typeCheckedUnit, sw *ast.TypeSwitchStmt, v *linkView) {
	var operand ast.Expr
	ast.Inspect(sw.Assign, func(n ast.Node) bool {
		if ta, ok := n.(*ast.TypeAssertExpr); ok {
			operand = ta.X
		}
		return operand == nil
	})
	for _, stmt := range sw.Body.List {
		for _, typ := range stmt.(*ast.CaseClause).List {
			v.assertions = append(v.assertions, w.newLinkAssertion(cu, typ, operand))
		}
	}
}

// newLinkAssertion is one assertion target with its operand's static type and its position.
func (w *linkWorld) newLinkAssertion(cu typeCheckedUnit, target, operand ast.Expr) linkAssertion {
	p := w.side.fset.Position(target.Pos())
	return linkAssertion{
		target: cu.info.Types[target].Type, operand: cu.info.Types[operand].Type,
		at: fmt.Sprintf("%s:%d", p.Filename, p.Line),
	}
}

// linkSet is the link set: the methods named name that must share the mapped method's spelling, keyed by objectID (the
// mapped method's own entry has no object), grown over every unit's view to a fixed point.
func (w *linkWorld) linkSet(id, name string) map[string]linkMember {
	members := map[string]linkMember{id: {}}
	for grown := true; grown; {
		grown = false
		for _, v := range w.views {
			grown = w.growView(v, name, members) || grown
		}
	}
	return members
}

// growView adds, from one view, the method of every interface that a type with a member method satisfies, and the
// method of every type that satisfies an interface with a member method; true when it added any.
func (w *linkWorld) growView(v linkView, name string, members map[string]linkMember) bool {
	grown := false
	in := func(f *types.Func) bool { _, ok := members[w.side.objectID(f)]; return ok }
	for _, t := range v.concrete {
		f := linkMethod(t, name)
		if f == nil {
			continue
		}
		for _, i := range v.interfaces {
			im := interfaceMethod(i.iface, name)
			if im == nil || in(f) == in(im) {
				continue
			}
			if satisfier := linkSatisfier(t, i.iface); satisfier != "" {
				joined := map[bool]*types.Func{true: im, false: f}[in(f)]
				members[w.side.objectID(joined)] = linkMember{obj: joined, why: satisfier + " satisfies " + i.name}
				grown = true
			}
		}
	}
	return grown
}

// linkMethod is the method named name in *t's method set; nil when there is none.
func linkMethod(t *types.Named, name string) *types.Func {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(t), false, t.Obj().Pkg(), name)
	f, _ := obj.(*types.Func)
	return f
}

// interfaceMethod is the interface's method named name; nil when it has none.
func interfaceMethod(iface *types.Interface, name string) *types.Func {
	for f := range iface.Methods() {
		if f.Name() == name {
			return f
		}
	}
	return nil
}

// linkSatisfier is t's name when t satisfies iface, *t's when only *t does, "" when neither does.
func linkSatisfier(t *types.Named, iface *types.Interface) string {
	switch {
	case types.Implements(t, iface):
		return t.Obj().Name()
	case types.Implements(types.NewPointer(t), iface):
		return "*" + t.Obj().Name()
	}
	return ""
}

// linkJudgement judges one mapped method's link set at the module's edge.
type linkJudgement struct {
	world     *linkWorld
	rename    goRename
	target    target
	spellings map[string]string
	members   map[string]linkMember
}

// key is the target's key as the map writes it, <pkg>.<object>.
func (j *linkJudgement) key() string {
	return j.rename.pkg + "." + j.rename.object
}

// edgeRefusals is the module's edge, without the go[<i>] prefix: the link set is refused when (a) a receiver of it
// satisfies an interface declared outside the module that has the old or new spelling (outsideSatisfied), (b) an
// interface of it is asserted on an operand of an outside or empty interface type (outsideAssertions), or (c) the
// old or new spelling is one the standard library calls by name at run time (linkCalledByName): a type the module
// does not own could then be asked for the method.
func (j *linkJudgement) edgeRefusals() []string {
	old := j.target.obj.Name()
	var lines []string
	refuse := func(ext, reason string) {
		lines = append(lines, fmt.Sprintf("%s is linked to %s outside the module (%s); a type the module does not "+
			"own can be asked for %s", j.key(), ext, reason, old))
	}
	for _, spelling := range []string{old, j.rename.to} {
		if linkCalledByName(spelling) {
			refuse(spelling, spelling+" is called by name at run time by fmt or errors")
		}
	}
	for _, ext := range j.outsideSatisfied() {
		refuse(ext, "satisfies "+ext)
	}
	for _, a := range j.outsideAssertions() {
		refuse(scopeTypeName(a.target), fmt.Sprintf("asserted on %s at %s",
			types.TypeString(a.operand, (*types.Package).Name), a.at))
	}
	return lines
}

// outsideSatisfied is (a): every outside interface with the old or new spelling that a receiver of the link set
// satisfies before, or after with every method spelled under the map.
func (j *linkJudgement) outsideSatisfied() []string {
	var names []string
	for _, ext := range j.world.outside {
		if interfaceMethod(ext.iface, j.target.obj.Name()) == nil && interfaceMethod(ext.iface, j.rename.to) == nil {
			continue
		}
		for _, v := range j.world.views {
			for _, t := range v.concrete {
				if j.receives(t) && (linkSatisfier(t, ext.iface) != "" ||
					j.satisfiesUnderMap(types.NewPointer(t), ext.iface)) {
					names = append(names, ext.name)
				}
			}
		}
	}
	return names
}

// receives reports whether t's method of the target's name is a member of the link set.
func (j *linkJudgement) receives(t *types.Named) bool {
	f := linkMethod(t, j.target.obj.Name())
	if f == nil {
		return false
	}
	_, ok := j.members[j.world.side.objectID(f)]
	return ok
}

// satisfiesUnderMap reports whether t has, for every method of iface, a method spelled the same under the map with
// an identical signature (an unexported spelling from the same package only, as types.Implements matches by Id).
func (j *linkJudgement) satisfiesUnderMap(t types.Type, iface *types.Interface) bool {
	methods := slices.Collect(types.NewMethodSet(t).Methods())
	for want := range iface.Methods() {
		name := j.spellingOf(want)
		if !slices.ContainsFunc(methods, func(sel *types.Selection) bool {
			f := sel.Obj().(*types.Func)
			return j.spellingOf(f) == name && types.Identical(f.Signature(), want.Signature()) &&
				(token.IsExported(name) || f.Pkg().Path() == want.Pkg().Path())
		}) {
			return false
		}
	}
	return true
}

// spellingOf is obj's spelling under the map: its new spelling when the map renames it, else its name.
func (j *linkJudgement) spellingOf(obj types.Object) string {
	if s, ok := j.spellings[j.world.side.objectID(obj)]; ok {
		return s
	}
	return obj.Name()
}

// outsideAssertions is (b): every assertion whose target is an interface of the link set and whose operand's static
// type is an interface declared outside the module, or the empty interface.
func (j *linkJudgement) outsideAssertions() []linkAssertion {
	var found []linkAssertion
	for _, v := range j.world.views {
		for _, a := range v.assertions {
			iface, ok := a.target.Underlying().(*types.Interface)
			if !ok {
				continue
			}
			im := interfaceMethod(iface, j.target.obj.Name())
			if im == nil {
				continue
			}
			if _, in := j.members[j.world.side.objectID(im)]; in && j.outsideOperand(a.operand) {
				found = append(found, a)
			}
		}
	}
	return found
}

// outsideOperand reports whether an operand's static type is an interface declared outside the module, or empty.
func (j *linkJudgement) outsideOperand(t types.Type) bool {
	iface, ok := t.Underlying().(*types.Interface)
	if !ok {
		return false
	}
	if iface.Empty() {
		return true
	}
	named, ok := t.(*types.Named)
	return ok && !strings.Contains(j.world.side.objectID(named.Obj()), "@")
}

// linkCalledByName reports whether the standard library calls a method of this name at run time (the edge's (c)).
func linkCalledByName(name string) bool {
	switch name {
	case "String", "GoString", "Format", "Error", "Unwrap", "Is", "As", "MarshalJSON", "UnmarshalJSON",
		"MarshalText", "UnmarshalText", "MarshalBinary", "UnmarshalBinary":
		return true
	}
	return false
}
