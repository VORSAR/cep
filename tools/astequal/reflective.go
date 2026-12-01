package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// reflectiveRefusal is one refusal line with the go[] entry it belongs to, so the lines sort in entry order.
type reflectiveRefusal struct {
	entry int
	line  string
}

// reflectiveRefusals returns design note §2.11's refusals (P7) for the resolved go[] entries over the before side's
// production units (_test.go files exempt: S1.1c-12's G1 decision 4, but for the names a test reads by reflect), by
// entry, then row (json, fmt, other imports, the canonical encoder, participle, reflect in a test), then unit; then
// §2.7's directive refusals. module is the module path ("github.com/vorsar/cep").
func reflectiveRefusals(before *checkedSide, module string, m *renameMap, targets []target) []string {
	byID := map[string][]target{}
	for _, tg := range targets {
		byID[tg.id] = append(byID[tg.id], tg)
	}
	var production []checkedUnit
	for _, cu := range before.units {
		if cu.unit.variant == cu.unit.path { // the plain unit: never a _test.go file (go build leaves them out)
			production = append(production, cu)
		}
	}
	var encoded, printed, imported []reflectiveRefusal
	implementers := &moduleImplementers{units: before.units, byInterface: map[*types.Interface][]types.Type{}}
	for _, cu := range production {
		encoded = append(encoded, before.encodedFieldRefusals(cu, m, byID)...)
		printed = append(printed, before.fmtRefusals(cu, m, byID, implementers)...)
		imported = append(imported, before.reflectiveImportRefusals(cu, m, targets)...)
	}
	found := slices.Concat(encoded, printed, imported, before.canonicalEncoderRefusals(production, module, m, byID),
		before.participleRefusals(production, module, m, targets), before.reflectNameRefusals(m, targets))
	slices.SortStableFunc(found, func(a, b reflectiveRefusal) int { return cmp.Compare(a.entry, b.entry) })
	lines := make([]string, 0, len(found))
	for _, r := range found {
		if !slices.Contains(lines, r.line) {
			lines = append(lines, r.line)
		}
	}
	return append(lines, directiveRefusals(before, m, targets)...)
}

// readByNameRefusal is the refusal "go[<i>]: <key> is read by name by <consumer> (<where>)"; where "" drops the
// parenthesis.
func readByNameRefusal(m *renameMap, tg target, consumer, where string) reflectiveRefusal {
	g := m.goNames[tg.entry]
	line := fmt.Sprintf("go[%d]: %s.%s is read by name by %s", tg.entry, g.pkg, g.object, consumer)
	if where != "" {
		line += " (" + where + ")"
	}
	return reflectiveRefusal{entry: tg.entry, line: line}
}

// productionScope is the package scope of the production unit with path pkg; an empty scope when there is none.
func productionScope(production []checkedUnit, pkg string) *types.Scope {
	if i := slices.IndexFunc(production, func(cu checkedUnit) bool { return cu.unit.path == pkg }); i >= 0 {
		return production[i].pkg.Scope()
	}
	return types.NewScope(nil, 0, 0, "")
}

// encodingTagKey is the struct tag key that names a field for an encoding import path ("" for encoding/gob, which
// has no tags); ok is false for any other path.
func encodingTagKey(importPath string) (key string, ok bool) {
	key, ok = map[string]string{
		"encoding/json": "json", "encoding/json/v2": "json", "encoding/xml": "xml", "encoding/gob": "",
	}[importPath]
	return key, ok
}

// encodedFieldRefusals applies the strict json rule (§2.11, v4) to a production unit importing encoding/json, json/v2,
// xml or gob: every exported field untagged for one of them, of every struct type the unit references, refuses the
// entries naming it; an embedded interface field (keyed by its type name) also those naming the type. No flow.
func (c *checkedSide) encodedFieldRefusals(cu checkedUnit, m *renameMap, byID map[string][]target) []reflectiveRefusal {
	encodings := unitEncodings(cu)
	if len(encodings) == 0 {
		return nil
	}
	var found []reflectiveRefusal
	for _, rs := range walkUnitStructs(cu).structs {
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
		tagged, _ := lookupStructTag(tag, key)
		name, _, _ := strings.Cut(tagged, ",")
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

// walkUnitStructs walks every type the unit references (expressions, declarations, signatures), in first-reached order.
func walkUnitStructs(cu checkedUnit) *referencedStructWalk {
	walk := &referencedStructWalk{seen: map[types.Type]bool{}}
	walk.addUnit(cu)
	return walk
}

// addUnit records every type the unit references (expressions, declarations, signatures), in first-reached order.
func (w *referencedStructWalk) addUnit(cu checkedUnit) {
	for _, expr := range sortedExprs(cu) {
		w.add(cu.info.Types[expr].Type, "")
	}
	for _, obj := range sortedObjects(cu) {
		w.add(obj.Type(), "")
	}
}

// walkTypeStructs walks t and every type it reaches.
func walkTypeStructs(t types.Type) *referencedStructWalk {
	walk := &referencedStructWalk{seen: map[types.Type]bool{}}
	walk.add(t, "")
	return walk
}

// referencedStructWalk closes a set of types over their element, field and signature types.
type referencedStructWalk struct {
	seen       map[types.Type]bool
	structs    []referencedStruct
	named      []*types.TypeName  // the named types reached, in first-reached order
	holdable   []types.Type       // the named types and struct literals reached: the types a value can have at run time
	interfaces []*types.Interface // the interfaces reached, a type parameter's by its constraint: their values' types vary
}

// add records t and every type it reaches; name is the named type whose underlying type t is ("" for none).
func (w *referencedStructWalk) add(t types.Type, name string) {
	if t == nil || w.seen[t] {
		return
	}
	w.seen[t] = true
	switch t := t.(type) {
	case *types.Named:
		w.named = append(w.named, t.Obj())
		w.holdable = append(w.holdable, t)
		w.add(t.Underlying(), types.TypeString(t, nil))
		return
	case *types.Struct:
		w.structs = append(w.structs, referencedStruct{st: t, name: cmp.Or(name, types.TypeString(t, nil))})
		if name == "" {
			w.holdable = append(w.holdable, t)
		}
	case *types.Interface:
		w.interfaces = append(w.interfaces, t)
	case *types.TypeParam:
		constraint, _ := t.Underlying().(*types.Interface) // always an interface; nil reads as any type
		w.interfaces = append(w.interfaces, constraint)
	}
	for _, inner := range innerTypes(t) {
		w.add(inner, "")
	}
}

// nameIDs returns the ids of the names the walk's values show: with fields, every field of every struct reached and
// an embedded field's named type (its name is the field's); with typeNames, every named type reached.
func (c *checkedSide) nameIDs(walk *referencedStructWalk, fields, typeNames bool) []string {
	var ids []string
	if fields {
		for _, rs := range walk.structs {
			for f := range rs.st.Fields() {
				ids = append(ids, c.objectID(f))
				if named, ok := types.Unalias(derefType(f.Type())).(*types.Named); ok && f.Embedded() {
					ids = append(ids, c.objectID(named.Obj()))
				}
			}
		}
	}
	for _, tn := range walk.named {
		if typeNames {
			ids = append(ids, c.objectID(tn))
		}
	}
	return ids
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

// sortedExprs returns the unit's typed expressions in source order (position, then end): the walk is deterministic.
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

// reflectiveImportRefusals applies §2.11's other-imports row: each listed import in a non-test file of the unit,
// outside the consumer files §2.11's table names (repo-relative), refuses each entry whose object the unit refers to.
func (c *checkedSide) reflectiveImportRefusals(cu checkedUnit, m *renameMap, targets []target) []reflectiveRefusal {
	handled := []string{"internal/model/canonical.go", "internal/validate/validate.go", "internal/validate/expects.go",
		"tools/archcheck/main.go", "tools/shape/main.go"}
	var imports []*ast.ImportSpec
	for _, name := range cu.unit.files {
		for _, spec := range c.files[name].Imports {
			p, _ := strconv.Unquote(spec.Path.Value)
			if slices.Contains([]string{"reflect", "encoding/gob", "encoding/xml", "text/template", "html/template"}, p) &&
				!slices.Contains(handled, name) {
				imports = append(imports, spec)
			}
		}
	}
	if len(imports) == 0 {
		return nil // no objectID over the unit's identifiers
	}
	referred := map[string]bool{}
	for _, obj := range sortedObjects(cu) {
		referred[c.objectID(obj)] = true
	}
	var found []reflectiveRefusal
	for _, spec := range imports {
		p, _ := strconv.Unquote(spec.Path.Value)
		pos := c.fset.Position(spec.Pos())
		for _, tg := range targets {
			if referred[tg.id] {
				found = append(found, readByNameRefusal(m, tg, p, fmt.Sprintf("%s:%d", pos.Filename, pos.Line)))
			}
		}
	}
	return found
}

// canonicalEncoderRefusals refuses a field of a type reachable from <module>/internal/model.App (§2.11,
// walkTypeStructs).
func (c *checkedSide) canonicalEncoderRefusals(production []checkedUnit, module string, m *renameMap,
	byID map[string][]target) []reflectiveRefusal {
	app, ok := productionScope(production, module+"/internal/model").Lookup("App").(*types.TypeName)
	if !ok {
		return nil
	}
	var found []reflectiveRefusal
	for _, id := range c.nameIDs(walkTypeStructs(app.Type()), true, false) {
		for _, tg := range byID[id] {
			found = append(found, readByNameRefusal(m, tg, "the canonical encoder", "internal/model/canonical.go"))
		}
	}
	return found
}

// participleRefusals applies §2.11's participle row to the grammar types (the types of <module>/internal/parser with
// a struct field carrying a parser tag): a field rename onto or off Pos, EndPos or Tokens is refused.
func (c *checkedSide) participleRefusals(production []checkedUnit, module string, m *renameMap,
	targets []target) []reflectiveRefusal {
	grammarFields := map[string]string{} // a grammar type's field id → its name
	scope := productionScope(production, module+"/internal/parser")
	for _, name := range scope.Names() {
		st, ok := scope.Lookup(name).Type().Underlying().(*types.Struct)
		if _, isType := scope.Lookup(name).(*types.TypeName); !ok || !isType || !hasParserTag(st) {
			continue
		}
		for f := range st.Fields() {
			grammarFields[c.objectID(f)] = f.Name()
		}
	}
	filled := []string{"Pos", "EndPos", "Tokens"} // the fields participle fills by name
	var found []reflectiveRefusal
	for _, tg := range targets {
		field, ok := grammarFields[tg.id]
		if ok && (slices.Contains(filled, field) || slices.Contains(filled, m.goNames[tg.entry].to)) {
			found = append(found, readByNameRefusal(m, tg, "participle", ""))
		}
	}
	return found
}

// hasParserTag reports whether a field of st carries a parser tag.
func hasParserTag(st *types.Struct) bool {
	for i := range st.NumFields() {
		if _, ok := lookupStructTag(st.Tag(i), "parser"); ok {
			return true
		}
	}
	return false
}

// grammarTypeNamesLeft is §2.11's participle type-name row over the before side: for each renamed type of
// <module>/internal/parser, the difference (exit 1, whatever a kept entry says) for each string naming it that no
// literals entry edits: a key of a package-level map variable keyed by strings (productionWords), an argument of an
// expects call. A type no such string names (participle never prints an embedded production) gives none.
func grammarTypeNamesLeft(before *checkedSide, module string, m *renameMap, targets []target) []string {
	old := map[string]bool{}
	for _, tg := range targets {
		if _, isType := tg.obj.(*types.TypeName); isType && tg.obj.Pkg().Path() == module+"/internal/parser" {
			old[tg.obj.Name()] = true
		}
	}
	if len(old) == 0 {
		return nil
	}
	var keys, expected []string
	for named := range before.parserGrammarNames(module) {
		typeName, _ := constantString(named.info, named.expr)
		if !old[typeName] || before.literalsEdit(named.expr, m) {
			continue
		}
		line := "participle type " + typeName + " renamed; " + fmt.Sprintf(named.text, typeName) + " unchanged"
		if named.isKey {
			keys = append(keys, line)
		} else {
			expected = append(expected, line)
		}
	}
	return append(keys, expected...)
}

// parserGrammarNames are the expressions of <module>/internal/parser's production files that can name a grammar type,
// in file then source order.
func (c *checkedSide) parserGrammarNames(module string) iter.Seq[grammarName] {
	return func(yield func(grammarName) bool) {
		i := slices.IndexFunc(c.units, func(cu checkedUnit) bool { return cu.unit.variant == module+"/internal/parser" })
		if i < 0 {
			return
		}
		cu := c.units[i]
		for _, name := range cu.unit.files {
			for n := range ast.Preorder(c.files[name]) {
				for _, named := range grammarNamesAt(cu, n) {
					if !yield(named) {
						return
					}
				}
			}
		}
	}
}

// grammarName is one expression that can name a grammar type: a string-keyed map's key or an expects argument, with
// the words the difference prints for it and the type facts of its unit.
type grammarName struct {
	info  *types.Info
	expr  ast.Expr
	text  string
	isKey bool
}

// grammarNamesAt returns the expressions at n that can name a grammar type (grammarTypeNamesLeft's two kinds).
func grammarNamesAt(cu checkedUnit, n ast.Node) []grammarName {
	switch n := n.(type) {
	case *ast.ValueSpec:
		var found []grammarName
		for i, value := range n.Values {
			if i < len(n.Names) && cu.pkg.Scope().Lookup(n.Names[i].Name) == cu.info.Defs[n.Names[i]] {
				found = append(found, mapKeyNames(cu.info, n.Names[i].Name, value)...)
			}
		}
		return found
	case *ast.CallExpr:
		if callee, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok && callee.Sel.Name == "expects" {
			var found []grammarName
			for _, arg := range n.Args {
				found = append(found, grammarName{info: cu.info, expr: arg, text: "expects(%q)"})
			}
			return found
		}
	}
	return nil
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

// constantString is expr's constant string value; ok is false for any other expression.
func constantString(info *types.Info, expr ast.Expr) (value string, ok bool) {
	known := info.Types[expr].Value
	if known == nil || known.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(known), true
}

// literalsEdit reports whether a literals entry edits the string literal expr: the entry names expr's file and, when
// it has a line, expr's, and the literal holds its from, which locateLiteral finds once there.
func (c *checkedSide) literalsEdit(expr ast.Expr, m *renameMap) bool {
	lit, isLit := ast.Unparen(expr).(*ast.BasicLit)
	pos := c.fset.Position(expr.Pos())
	return isLit && slices.ContainsFunc(m.literals, func(edit literalEdit) bool {
		return edit.file == pos.Filename && (edit.line == 0 || edit.line == pos.Line) &&
			strings.Contains(lit.Value, edit.from)
	})
}
