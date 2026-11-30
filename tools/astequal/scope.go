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

// The scope relations of design note §2.4a rules 1–3, as a refusal prints them.
const (
	scopeRelationSame      = "in the same scope as"
	scopeRelationInside    = "in a scope inside"
	scopeRelationEnclosing = "in a scope enclosing"
)

// scopeRefusals is design note §2.4a's new-name refusal by scope, rules 1–5 and 7, over the before side with the
// whole map applied: an object's spelling is spellings[objectID] (every renamed object's new spelling) when present,
// else its name, so a swap or a chain is judged on its result. Every refusal of every target is returned, the
// targets in entry order and each target's lines sorted.
func scopeRefusals(before *checkedSide, m *renameMap, targets []target, spellings map[string]string) []string {
	var refused []string
	for _, t := range targets {
		j := &scopeJudgement{side: before, spellings: spellings, target: t, rename: m.goNames[t.entry]}
		refused = append(refused, j.refusals()...)
	}
	return refused
}

// scopeJudgement judges one target's new spelling against every declaration it could meet.
type scopeJudgement struct {
	side      *checkedSide
	spellings map[string]string
	target    target
	rename    goRename
	lines     []string // the refusals found so far, without the go[<i>] prefix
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

// at is obj's declaration as <file:line>.
func (j *scopeJudgement) at(obj types.Object) string {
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
			j.lines = append(j.lines, fmt.Sprintf("%q is declared at %s %s %s", j.rename.to, j.at(obj), relation, j.key()))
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
			j.lines = append(j.lines, fmt.Sprintf("%s.%s already exists (%s)", ownerName, j.rename.to, j.at(m)))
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
					e.Obj().Name(), j.rename.to, j.at(m), j.key()))
			}
		})
	}
}

// throughTarget reports whether an embedding path passes through the target (an embedded field renamed).
func (j *scopeJudgement) throughTarget(via []*types.Var) bool {
	return slices.ContainsFunc(via, func(f *types.Var) bool { return j.side.objectID(f) == j.target.id })
}

// memberOwner is the type a member target belongs to, with its name as a refusal prints it: a method's receiver
// type; a field's named type, or the anonymous struct holding it inside a module type. nil when none is found.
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
	return nil, ""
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
func scopeEmbeddedID(side *checkedSide, f *types.Var) string {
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
