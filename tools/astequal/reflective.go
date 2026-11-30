package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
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
// production units (_test.go files exempt: S1.1c-12's G1 decision 4), by entry, then row (json, fmt, other imports,
// the canonical encoder, participle), then unit. module is the module path ("github.com/vorsar/cep").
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
	for _, cu := range production {
		encoded = append(encoded, before.encodedFieldRefusals(cu, m, byID)...)
		printed = append(printed, before.fmtRefusals(cu, m, byID)...)
		imported = append(imported, before.reflectiveImportRefusals(cu, m, targets)...)
	}
	found := slices.Concat(encoded, printed, imported, before.canonicalEncoderRefusals(production, module, m, byID),
		before.participleRefusals(production, module, m, targets))
	slices.SortStableFunc(found, func(a, b reflectiveRefusal) int { return cmp.Compare(a.entry, b.entry) })
	lines := make([]string, 0, len(found))
	for _, r := range found {
		if !slices.Contains(lines, r.line) {
			lines = append(lines, r.line)
		}
	}
	return lines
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
	for _, expr := range sortedExprs(cu) {
		walk.add(cu.info.Types[expr].Type, "")
	}
	for _, obj := range sortedObjects(cu) {
		walk.add(obj.Type(), "")
	}
	return walk
}

// walkTypeStructs walks t and every type it reaches.
func walkTypeStructs(t types.Type) *referencedStructWalk {
	walk := &referencedStructWalk{seen: map[types.Type]bool{}}
	walk.add(t, "")
	return walk
}

// referencedStructWalk closes a set of types over their element, field and signature types.
type referencedStructWalk struct {
	seen             map[types.Type]bool
	structs          []referencedStruct
	named            []*types.TypeName // the named types reached, in first-reached order
	reachesInterface bool              // an interface or a type parameter was reached: its dynamic types are unknown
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
		w.add(t.Underlying(), types.TypeString(t, nil))
		return
	case *types.Struct:
		w.structs = append(w.structs, referencedStruct{st: t, name: cmp.Or(name, types.TypeString(t, nil))})
	case *types.Interface, *types.TypeParam:
		w.reachesInterface = true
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

// fmtRefusals applies §2.11's fmt row to a production unit's non-test files: %+v and %#v show the field names of every
// struct an argument's static type reaches, %T and %#v the type names. An argument whose type reaches an interface or
// a type parameter may hold any type: read, conservatively, as every type the unit references at all.
func (c *checkedSide) fmtRefusals(cu checkedUnit, m *renameMap, byID map[string][]target) []reflectiveRefusal {
	var found []reflectiveRefusal
	var unitWide *referencedStructWalk // built on first need
	for _, name := range cu.unit.files {
		for n := range ast.Preorder(c.files[name]) {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				continue
			}
			for _, pa := range fmtPrintedArgs(cu.info, call) {
				walk := walkTypeStructs(cu.info.Types[pa.expr].Type)
				if walk.reachesInterface {
					unitWide = cmp.Or(unitWide, walkUnitStructs(cu))
					walk = unitWide
				}
				pos := c.fset.Position(pa.expr.Pos())
				for _, id := range c.nameIDs(walk, pa.fields, pa.typeNames) {
					for _, tg := range byID[id] {
						found = append(found, readByNameRefusal(m, tg, "fmt", fmt.Sprintf("%s:%d", pos.Filename, pos.Line)))
					}
				}
			}
		}
	}
	return found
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
