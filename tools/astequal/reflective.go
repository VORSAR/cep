package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// reflectiveRefusal is one refusal line with the go[] entry it belongs to, so the lines sort in entry order.
type reflectiveRefusal struct {
	entry int
	line  string
}

// reflectiveRefusals returns the refusals of design note §2.11 (P7, reflective consumers) for the resolved go[]
// entries, in entry order and, within an entry, in unit order: the strict json rule (v4) over every production unit
// of the before side. module is the module path ("github.com/vorsar/cep").
func reflectiveRefusals(before *checkedSide, module string, m *renameMap, targets []target) []string {
	_ = module
	byID := map[string][]target{}
	for _, tg := range targets {
		byID[tg.id] = append(byID[tg.id], tg)
	}
	var found []reflectiveRefusal
	for _, cu := range before.units {
		if cu.unit.variant != cu.unit.path {
			continue // a test variant: its non-test files are the plain unit's, its test files exempt (§2.11)
		}
		found = append(found, before.encodedFieldRefusals(cu, m, byID)...)
	}
	slices.SortStableFunc(found, func(a, b reflectiveRefusal) int { return cmp.Compare(a.entry, b.entry) })
	lines := make([]string, 0, len(found))
	for _, r := range found {
		if !slices.Contains(lines, r.line) {
			lines = append(lines, r.line)
		}
	}
	return lines
}

// encodingTagKey is the struct tag key that names a field for an encoding import path ("" for encoding/gob, which
// has no tags); ok is false for any other path.
func encodingTagKey(importPath string) (key string, ok bool) {
	switch importPath {
	case "encoding/json", "encoding/json/v2":
		return "json", true
	case "encoding/xml":
		return "xml", true
	case "encoding/gob":
		return "", true
	}
	return "", false
}

// encodedFieldRefusals applies the strict json rule (design note §2.11, v4) to one production unit: when it imports
// encoding/json, encoding/json/v2, encoding/xml or encoding/gob, every exported field without an explicit name tag for
// one of them, of every struct type the unit references (closed over pointer, slice, array, map, channel, signature
// and struct-field types), refuses the entries naming it. An embedded interface field is keyed by its type name, so
// it also refuses the entries naming that interface type. No flow is modelled.
func (c *checkedSide) encodedFieldRefusals(cu checkedUnit, m *renameMap, byID map[string][]target) []reflectiveRefusal {
	encodings := unitEncodings(cu)
	if len(encodings) == 0 {
		return nil
	}
	structs := referencedStructs(cu)
	var found []reflectiveRefusal
	for _, rs := range structs {
		for i := range rs.st.NumFields() {
			f := rs.st.Field(i)
			untagged := untaggedEncodings(f, rs.st.Tag(i), encodings)
			if len(untagged) == 0 {
				continue
			}
			ids := []string{c.objectID(f)}
			if named, ok := types.Unalias(derefType(f.Type())).(*types.Named); ok && f.Embedded() && types.IsInterface(named) {
				ids = append(ids, c.objectID(named.Obj()))
			}
			for _, id := range ids {
				for _, tg := range byID[id] {
					g := m.goNames[tg.entry]
					found = append(found, reflectiveRefusal{entry: tg.entry, line: fmt.Sprintf(
						"go[%d]: %s.%s is an untagged field of %s, which %s (imports %s) references; a rename can change "+
							"encoded keys", tg.entry, g.pkg, g.object, rs.name, cu.unit.path, strings.Join(untagged, ", "))})
				}
			}
		}
	}
	return found
}

// unitEncodings returns the encoding import paths (encodingTagKey's) the unit's non-test files import, sorted.
func unitEncodings(cu checkedUnit) []string {
	var encodings []string
	for _, imp := range cu.pkg.Imports() {
		if _, ok := encodingTagKey(imp.Path()); ok {
			encodings = append(encodings, imp.Path())
		}
	}
	slices.Sort(encodings)
	return encodings
}

// untaggedEncodings returns the encodings among encodings for which field f, with struct tag tag, has no explicit
// name: an unexported, non-embedded field has none (no encoding reads it); gob has no tags, so every exported field.
func untaggedEncodings(f *types.Var, tag string, encodings []string) []string {
	if !f.Exported() {
		return nil
	}
	var untagged []string
	for _, enc := range encodings {
		key, _ := encodingTagKey(enc)
		name, _, _ := strings.Cut(reflect.StructTag(tag).Get(key), ",")
		if key == "" || name == "" {
			untagged = append(untagged, enc)
		}
	}
	return untagged
}

// derefType is t's element when t is a pointer, else t.
func derefType(t types.Type) types.Type {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// referencedStruct is one struct type a unit references, with the name the refusal prints for it.
type referencedStruct struct {
	st   *types.Struct
	name string
}

// referencedStructs returns every struct type the unit references in any expression, declaration or signature,
// closed over pointer, slice, array, map, channel, signature and struct-field types, in first-reached order (the
// unit's syntax in file order).
func referencedStructs(cu checkedUnit) []referencedStruct {
	walk := &referencedStructWalk{seen: map[types.Type]bool{}}
	for _, expr := range sortedExprs(cu) {
		walk.add(cu.info.Types[expr].Type, "")
	}
	for _, obj := range sortedObjects(cu) {
		walk.add(obj.Type(), "")
	}
	return walk.structs
}

// referencedStructWalk closes a set of types over their element, field and signature types.
type referencedStructWalk struct {
	seen    map[types.Type]bool
	structs []referencedStruct
}

// add records t and every type it reaches; name is the named type whose underlying type t is ("" for none).
func (w *referencedStructWalk) add(t types.Type, name string) {
	if t == nil || w.seen[t] {
		return
	}
	w.seen[t] = true
	if named, ok := t.(*types.Named); ok {
		w.add(named.Underlying(), types.TypeString(named, nil))
		return
	}
	if st, ok := t.(*types.Struct); ok {
		w.structs = append(w.structs, referencedStruct{st: st, name: cmp.Or(name, types.TypeString(st, nil))})
	}
	for _, inner := range innerTypes(t) {
		w.add(inner, "")
	}
}

// innerTypes returns the types t is made of: an alias's target; a map's key and element; a pointer's, slice's,
// array's or channel's element; a signature's parameters and results; a tuple's or struct's member types.
func innerTypes(t types.Type) []types.Type {
	var inner []types.Type
	switch t := t.(type) {
	case *types.Alias:
		inner = append(inner, types.Unalias(t))
	case *types.Map:
		inner = append(inner, t.Key(), t.Elem())
	case interface{ Elem() types.Type }: // pointer, slice, array, channel
		inner = append(inner, t.Elem())
	case *types.Signature:
		inner = append(inner, t.Params(), t.Results())
	case *types.Tuple:
		for v := range t.Variables() {
			inner = append(inner, v.Type())
		}
	case *types.Struct:
		for f := range t.Fields() {
			inner = append(inner, f.Type())
		}
	}
	return inner
}

// sortedExprs returns the unit's typed expressions in source order (position, then end), so the walk is
// deterministic.
func sortedExprs(cu checkedUnit) []ast.Expr {
	exprs := slices.Collect(maps.Keys(cu.info.Types))
	slices.SortFunc(exprs, func(a, b ast.Expr) int {
		return cmp.Or(cmp.Compare(a.Pos(), b.Pos()), cmp.Compare(a.End(), b.End()))
	})
	return exprs
}

// sortedObjects returns every object the unit's identifiers define or use, ordered by the identifier's position.
func sortedObjects(cu checkedUnit) []types.Object {
	idents := slices.Collect(maps.Keys(cu.info.Defs))
	idents = slices.AppendSeq(idents, maps.Keys(cu.info.Uses))
	slices.SortFunc(idents, func(a, b *ast.Ident) int { return cmp.Compare(a.Pos(), b.Pos()) })
	objs := make([]types.Object, 0, len(idents))
	for _, id := range idents {
		if obj := cmp.Or(cu.info.Defs[id], cu.info.Uses[id]); obj != nil {
			objs = append(objs, obj)
		}
	}
	return objs
}
