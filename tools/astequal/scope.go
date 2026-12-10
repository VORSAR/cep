package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The scope relations of scope rules 1–3 (scopeChainRefusals), as a refusal prints them.
const (
	scopeRelationSame      = "in the same scope as"
	scopeRelationInside    = "in a scope inside"
	scopeRelationEnclosing = "in a scope enclosing"
)

// scopeRefusals is the new-name refusal by scope over the before side with the whole map applied: an object's spelling
// is spellings[objectID] (every renamed object's new spelling) when present, else its name, so a swap or a chain is
// judged on its result. A target that renames a test function, its old or new name a test name as go test reads it, is
// refused too (testFunctionRefusal). Every refusal of every target is returned, the targets in entry order and each
// target's lines sorted. The scope rules: 1–3 the new spelling declared in the object's scope, a scope inside it or one
// enclosing it (scopeChainRefusals); 4 a predeclared new spelling; 5 a field or method's new spelling reachable on its
// owner or an embedder (memberRefusals); 6 an interface satisfaction the map changes (satisfactionRefusals, run from
// linkRefusals); 7 an Example test naming the old or new spelling (exampleRefusals).
func scopeRefusals(before *typeCheckedSide, m *renameMap, targets []target, spellings map[string]string) []string {
	var refused []string
	for _, t := range targets {
		j := &scopeJudgement{side: before, spellings: spellings, target: t, rename: m.goNames[t.entry], schema: m.schema}
		j.testFunctionRefusal()
		refused = append(refused, j.refusals()...)
	}
	return refused
}

// scopeJudgement judges one target's new spelling against every declaration it could meet.
type scopeJudgement struct {
	side      *typeCheckedSide
	spellings map[string]string
	target    target
	rename    goRename
	lines     []string // the refusals found so far, without the go[<i>] prefix
	schema    int      // the map's schema: 2 lets a test function be renamed within its kind
}

// refusals runs rules 4, 1–3 (an object in a scope) or 5 (a field or method), and 7, and returns the target's
// refusal lines, sorted, each once.
func (j *scopeJudgement) refusals() []string {
	if types.Universe.Lookup(j.rename.to) != nil {
		j.lines = append(j.lines, fmt.Sprintf("%q is predeclared", j.rename.to))
	}
	if scopeIsMember(j.target.obj) {
		j.memberRefusals()
	} else {
		j.scopeChainRefusals()
	}
	j.exampleRefusals()
	slices.Sort(j.lines)
	lines := slices.Compact(j.lines)
	for i, line := range lines {
		lines[i] = fmt.Sprintf("go[%d]: %s", j.target.entry, line)
	}
	return lines
}

// key is the target's key as the map writes it, <pkg>.<object>.
func (j *scopeJudgement) key() string {
	return j.rename.pkg + "." + j.rename.object
}

// collides reports whether obj is another object than the target spelled, under the map, the target's new spelling.
func (j *scopeJudgement) collides(obj types.Object) bool {
	if obj == nil {
		return false
	}
	id := j.side.objectID(obj)
	spelling, ok := j.spellings[id]
	if !ok {
		spelling = obj.Name()
	}
	return spelling == j.rename.to && id != j.target.id
}

// declaredAt is obj's declaration as <file:line>.
func (j *scopeJudgement) declaredAt(obj types.Object) string {
	p := j.side.fset.Position(obj.Pos())
	return fmt.Sprintf("%s:%d", p.Filename, p.Line)
}

// scopeIsMember reports whether obj is a field or a method (an interface's included): an object no scope declares.
func scopeIsMember(obj types.Object) bool {
	switch o := obj.(type) {
	case *types.Var:
		return o.IsField()
	case *types.Func:
		return o.Signature().Recv() != nil
	}
	return false
}

// scopeChainRefusals is rules 1–3 for an object a scope declares. A package-level object's scope is the package scope
// of every unit of its package (rules 1 and 2 there; rule 3 has no module scope above it); a local's is its declaring
// scope (rules 1 and 2), its enclosing scopes up to its file's scope and the package scope of every unit (rule 3).
func (j *scopeJudgement) scopeChainRefusals() {
	obj := j.target.obj
	declaring, packageScope := obj.Parent(), obj.Pkg().Scope()
	if declaring == nil {
		return
	}
	var packageScopes []*types.Scope
	for _, cu := range j.side.unitsOf(obj.Pkg().Path()) {
		packageScopes = append(packageScopes, cu.pkg.Scope())
	}
	if declaring == packageScope {
		for _, s := range packageScopes {
			j.scopeDeclares(s, scopeRelationSame)
			j.scopeDeclaresInside(s)
		}
		return
	}
	j.scopeDeclares(declaring, scopeRelationSame)
	j.scopeDeclaresInside(declaring)
	for up := declaring.Parent(); up != nil && up != packageScope && up != types.Universe; up = up.Parent() {
		j.scopeDeclares(up, scopeRelationEnclosing)
	}
	for _, s := range packageScopes {
		j.scopeDeclares(s, scopeRelationEnclosing)
	}
}

// scopeDeclares refuses every object of s spelled, under the map, the new spelling, naming the relation.
func (j *scopeJudgement) scopeDeclares(s *types.Scope, relation string) {
	for _, name := range s.Names() {
		if obj := s.Lookup(name); j.collides(obj) {
			j.lines = append(j.lines, fmt.Sprintf("%q is declared at %s %s %s", j.rename.to, j.declaredAt(obj), relation,
				j.key()))
		}
	}
}

// scopeDeclaresInside runs scopeDeclares over every scope below s (rule 2).
func (j *scopeJudgement) scopeDeclaresInside(s *types.Scope) {
	for child := range s.Children() {
		j.scopeDeclares(child, scopeRelationInside)
		j.scopeDeclaresInside(child)
	}
}

// scopeMemberVisit receives one field or method a type reaches, with the embedded fields on the path to it.
type scopeMemberVisit func(member types.Object, via []*types.Var)

// scopeMembers calls visit with every field and method t (or *t) reaches at any embedding depth, each embedded field
// before the members reached through it; seen stops an embedding cycle.
func scopeMembers(t types.Type, via []*types.Var, seen map[*types.Named]bool, visit scopeMemberVisit) {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		if seen[named] {
			return
		}
		seen[named] = true
		for m := range named.Methods() {
			visit(m, via)
		}
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for f := range u.Fields() {
			visit(f, via)
			if f.Embedded() {
				scopeMembers(f.Type(), append(slices.Clone(via), f), seen, visit)
			}
		}
	case *types.Interface:
		for m := range u.Methods() {
			visit(m, via)
		}
	}
}

// memberRefusals is rule 5 for a field or method O of its owner T: T or *T reaches the new spelling at any depth
// (another member), or a module type E embedding T reaches it by a path not through O and not a member of T.
func (j *scopeJudgement) memberRefusals() {
	owner, ownerName := j.memberOwner()
	if owner == nil {
		return
	}
	ofOwner := map[string]bool{}
	scopeMembers(owner, nil, map[*types.Named]bool{}, func(m types.Object, _ []*types.Var) {
		if j.collides(m) {
			ofOwner[j.side.objectID(m)] = true
			j.lines = append(j.lines, fmt.Sprintf("%s.%s already exists (%s)", ownerName, j.rename.to, j.declaredAt(m)))
		}
	})
	named, ok := owner.(*types.Named)
	if !ok {
		return
	}
	for _, e := range j.scopeEmbedders(named) {
		scopeMembers(e, nil, map[*types.Named]bool{}, func(m types.Object, via []*types.Var) {
			if j.collides(m) && !ofOwner[j.side.objectID(m)] && !j.throughTarget(via) {
				j.lines = append(j.lines, fmt.Sprintf("%s.%s at %s would hide the promoted %s",
					e.Obj().Name(), j.rename.to, j.declaredAt(m), j.key()))
			}
		})
	}
}

// throughTarget reports whether an embedding path passes through the target (an embedded field renamed).
func (j *scopeJudgement) throughTarget(via []*types.Var) bool {
	return slices.ContainsFunc(via, func(f *types.Var) bool { return j.side.objectID(f) == j.target.id })
}

// memberOwner is the type a member target belongs to, with its name as a refusal prints it: a method's receiver
// type (an interface literal's methods have the literal); a field's named type, or the anonymous struct holding it
// inside a module type, or else inside a type literal of any module file (a struct declared in a function, which
// has no named embedders). nil when none is found.
func (j *scopeJudgement) memberOwner() (types.Type, string) {
	if f, ok := j.target.obj.(*types.Func); ok {
		recv := f.Signature().Recv().Type()
		if p, ok := recv.(*types.Pointer); ok {
			recv = p.Elem()
		}
		return recv, scopeTypeName(recv)
	}
	for _, tn := range j.scopeModuleTypes() {
		if st := j.structHolding(tn.Type().Underlying()); st != nil {
			if st == tn.Type().Underlying() {
				return tn.Type(), tn.Name()
			}
			return st, scopeTypeName(st)
		}
	}
	if st := j.literalHolding(); st != nil {
		return st, scopeTypeName(st)
	}
	return nil, ""
}

// literalHolding is the struct literal of a module file, or an anonymous struct nested in one, that declares the
// target field; nil when none does.
func (j *scopeJudgement) literalHolding() *types.Struct {
	for _, cu := range j.side.units {
		for _, name := range cu.unit.files {
			var found *types.Struct
			ast.Inspect(j.side.files[name], func(n ast.Node) bool {
				if lit, ok := n.(*ast.StructType); ok && found == nil {
					found = j.structHolding(cu.info.Types[lit].Type)
				}
				return found == nil
			})
			if found != nil {
				return found
			}
		}
	}
	return nil
}

// scopeTypeName is a type's name without its package: a named type's name, else its type literal.
func scopeTypeName(t types.Type) string {
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return types.TypeString(t, func(*types.Package) string { return "" })
}

// structHolding is the struct, t or an anonymous struct nested in its fields, that declares the target field; nil
// when none does.
func (j *scopeJudgement) structHolding(t types.Type) *types.Struct {
	st, ok := t.(*types.Struct)
	if !ok {
		return nil
	}
	for f := range st.Fields() {
		if j.side.objectID(f) == j.target.id {
			return st
		}
		if _, named := f.Type().(*types.Named); !named {
			if inner := j.structHolding(f.Type()); inner != nil {
				return inner
			}
		}
	}
	return nil
}

// scopeModuleTypes is every non-alias type name declared in a module unit's files, package-level or local, one per
// declaration (the first unit's), ordered by objectID.
func (j *scopeJudgement) scopeModuleTypes() []*types.TypeName {
	byID := map[string]*types.TypeName{}
	for _, cu := range j.side.units {
		for _, obj := range cu.info.Defs {
			tn, ok := obj.(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			if id := j.side.objectID(tn); byID[id] == nil {
				byID[id] = tn
			}
		}
	}
	typeNames := make([]*types.TypeName, 0, len(byID))
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		typeNames = append(typeNames, byID[id])
	}
	return typeNames
}

// scopeEmbedders is every named module type other than owner that embeds it, directly or through embedded fields.
func (j *scopeJudgement) scopeEmbedders(owner *types.Named) []*types.Named {
	ownerID := j.side.objectID(owner.Obj())
	var embedders []*types.Named
	for _, tn := range j.scopeModuleTypes() {
		e, ok := tn.Type().(*types.Named)
		if !ok || j.side.objectID(tn) == ownerID {
			continue
		}
		embeds := false
		scopeMembers(e, nil, map[*types.Named]bool{}, func(m types.Object, _ []*types.Var) {
			if f, ok := m.(*types.Var); ok && f.Embedded() && scopeEmbeddedID(j.side, f) == ownerID {
				embeds = true
			}
		})
		if embeds {
			embedders = append(embedders, e)
		}
	}
	return embedders
}

// scopeEmbeddedID is the objectID of the named type an embedded field embeds (through a pointer); "" for another.
func scopeEmbeddedID(side *typeCheckedSide, f *types.Var) string {
	t := f.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		return side.objectID(named.Obj())
	}
	return ""
}

// exampleRefusals is rule 7: a test function Example<Ident>, Example<Ident>_<Method> or Example_<suffix> of the
// target's package (its in-package and external test files) whose name parts include the old or the new spelling.
func (j *scopeJudgement) exampleRefusals() {
	base := strings.TrimSuffix(j.target.obj.Pkg().Path(), "_test")
	old := j.target.obj.Name()
	for _, cu := range j.side.units {
		if cu.unit.path != base && cu.unit.path != base+"_test" {
			continue
		}
		for _, name := range cu.unit.files {
			if strings.HasSuffix(name, "_test.go") {
				j.examplesIn(j.side.files[name], old)
			}
		}
	}
}

// examplesIn refuses each example function of the file that names old or the new spelling.
func (j *scopeJudgement) examplesIn(f *ast.File, old string) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil {
			continue
		}
		parts, ok := scopeExampleParts(fd.Name.Name)
		if !ok {
			continue
		}
		for _, spelling := range []string{old, j.rename.to} {
			if slices.Contains(parts, spelling) {
				p := j.side.fset.Position(fd.Name.Pos())
				j.lines = append(j.lines, fmt.Sprintf("%s at %s:%d names %s; a test rename is S1.1c-13's",
					fd.Name.Name, p.Filename, p.Line, spelling))
			}
		}
	}
}

// scopeExampleParts splits an example function's name after "Example" at each '_' (ExampleT_M → [T M],
// Example_suffix → ["" suffix]); false for a name go test does not take as an example (Examples).
func scopeExampleParts(name string) ([]string, bool) {
	rest, ok := strings.CutPrefix(name, "Example")
	if !ok {
		return nil, false
	}
	if r, _ := utf8.DecodeRuneInString(rest); rest != "" && r != '_' && !unicode.IsUpper(r) {
		return nil, false
	}
	return strings.Split(rest, "_"), true
}

// satisfactionPair is one rule 6 refusal before its sites: the entry blamed and "<key> → <to> makes <R> … <I>".
type satisfactionPair struct {
	entry int
	text  string
}

// satisfactionRefusals is scope rule 6, on the before side: for every view's named non-interface type R (as R, then *R)
// and every interface I of I*, R satisfies I under the old names (types.Implements) exactly when it does under the new
// ones (satisfiesUnderMap); a pair that changes is refused on the first method entry whose old or new spelling I's
// methods spell, once per site in any unit that asserts, type-switches or converts to I ("nowhere" when none). I* is
// the interfaces whose method names include an old or a new spelling of a method entry: an interface whose method set
// the map changes has a method of an old spelling, and an answer can change only through a method of I spelled old or
// new, so a wider I*, holding also every interface a renamed or linked receiver satisfies, adds no pair that can
// change. The lines are keyed by entry, without the go[<i>] prefix.
func (w *linkWorld) satisfactionRefusals(m *renameMap, targets []target, spellings map[string]string) map[int][]string {
	j := &linkJudgement{world: w, spellings: spellings}
	sites := map[satisfactionPair]map[string]bool{}
	for _, v := range w.views {
		for _, i := range v.interfaces {
			if blamed, ok := satisfactionBlamed(m, targets, i.iface); ok {
				j.satisfactionPairs(v, i, blamed.entry, m.goNames[blamed.entry], sites)
			}
		}
	}
	refused := map[int][]string{}
	for pair, at := range sites {
		if len(at) == 0 {
			at["nowhere"] = true
		}
		for _, site := range slices.Sorted(maps.Keys(at)) {
			refused[pair.entry] = append(refused[pair.entry], fmt.Sprintf("%s, tested at %s", pair.text, site))
		}
	}
	return refused
}

// satisfactionPairs adds to sites each of the view's types whose answer for i the map changes, blamed on the entry
// g, with the view's sites testing i.
func (j *linkJudgement) satisfactionPairs(v linkView, i linkInterface, entry int, g goRename,
	sites map[satisfactionPair]map[string]bool) {
	for _, r := range v.concrete {
		change := j.satisfactionChange(r, i)
		if change == "" {
			continue
		}
		pair := satisfactionPair{entry: entry, text: fmt.Sprintf("%s.%s → %s %s", g.pkg, g.object, g.to, change)}
		if sites[pair] == nil {
			sites[pair] = map[string]bool{}
		}
		for _, at := range v.satisfactionSites(i.typ) {
			sites[pair][at] = true
		}
	}
}

// satisfactionBlamed is the first method entry (in entry order) whose old spelling or to is a method name of iface.
func satisfactionBlamed(m *renameMap, targets []target, iface *types.Interface) (target, bool) {
	for _, tg := range targets {
		f, ok := tg.obj.(*types.Func)
		if ok && f.Signature().Recv() != nil &&
			(interfaceMethod(iface, f.Name()) != nil || interfaceMethod(iface, m.goNames[tg.entry].to) != nil) {
			return tg, true
		}
	}
	return target{}, false
}

// satisfactionChange is "makes <R> satisfy <I>" or "makes <R> stop satisfying <I>" when the map changes whether r
// satisfies i, else the same for *r; "" when neither answer changes.
func (j *linkJudgement) satisfactionChange(r *types.Named, i linkInterface) string {
	for _, t := range []types.Type{r, types.NewPointer(r)} {
		switch before, after := types.Implements(t, i.iface), j.satisfiesUnderMap(t, i.iface); {
		case before == after:
		case after:
			return fmt.Sprintf("makes %s satisfy %s", scopeTypeName(t), i.name)
		default:
			return fmt.Sprintf("makes %s stop satisfying %s", scopeTypeName(t), i.name)
		}
	}
	return ""
}

// satisfactionSites is the <file:line> of every assertion, type-switch case and conversion of the view to typ.
func (v linkView) satisfactionSites(typ types.Type) []string {
	var at []string
	for _, a := range slices.Concat(v.assertions, v.conversions) {
		if types.Identical(a.target, typ) {
			at = append(at, a.at)
		}
	}
	return at
}
