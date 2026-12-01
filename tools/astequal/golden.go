package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"slices"
	"strings"
)

// goldenEntryTexts splits an api/exports.golden into its entries, each entry's full text: a line at column 0 starts
// one, a tab-indented line or a closing brace continues it (tools/apipartition's parseGolden), joined by "\n".
func goldenEntryTexts(golden []byte) []string {
	var entries []string
	for line := range strings.SplitSeq(strings.TrimSuffix(string(golden), "\n"), "\n") {
		if strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "}") {
			if len(entries) > 0 {
				entries[len(entries)-1] += "\n" + line
			}
			continue
		}
		if line != "" {
			entries = append(entries, line)
		}
	}
	return entries
}

// goldenPackageName is an entry's package column.
func goldenPackageName(entry string) string {
	name, _, _ := strings.Cut(entry, " ")
	return name
}

// projectGolden is design note §2.9 rule G check 2: the before golden's entries projected per object. Each entry is
// found as the before side's declaration that prints it (package name, ident, kind and signature, in apipartition's
// form); its projection is that declaration printed again from a copy whose identifiers are respelled by object —
// every identifier whose type-checked object's id is in spellings, and no other: the declared name, a type the
// signature references, a receiver or parameter (only inside the function that declares it). A declaration whose
// name the map unexports prints no entry, so its entry is dropped; a field the map unexports leaves its struct's
// entry. The package column is the package name, which no packages move changes. The targets are the map's resolved
// objects, whose new spellings spellings carries. An entry no declaration prints is the error.
func projectGolden(before *typeCheckedSide, golden []byte, _ []target, spellings map[string]string) ([]string, error) {
	entries := goldenEntryTexts(golden)
	names := map[string]bool{}
	for _, e := range entries {
		names[goldenPackageName(e)] = true
	}
	// a before entry's text → the projections of the declarations printing it
	projections := map[string][]goldenProjection{}
	for _, cu := range before.units {
		if cu.unit.variant != cu.unit.path || !names[cu.pkg.Name()] {
			continue
		}
		if err := before.projectUnit(cu, spellings, projections); err != nil {
			return nil, err
		}
	}
	var projected []string
	for _, e := range entries {
		queue := projections[e]
		if len(queue) == 0 {
			return nil, fmt.Errorf("golden: no declaration of the before side prints the entry %s", e)
		}
		projections[e] = queue[1:]
		if !queue[0].dropped {
			projected = append(projected, queue[0].text)
		}
	}
	return projected, nil
}

// goldenProjection is one declaration's projected entry, or its drop.
type goldenProjection struct {
	text    string
	dropped bool
}

// projectUnit adds the unit's declarations to projections: each file printed twice, as it is and respelled, the
// entries of one declaration place paired.
func (c *typeCheckedSide) projectUnit(cu typeCheckedUnit, spellings map[string]string,
	projections map[string][]goldenProjection) error {
	var asIs, respelled []*ast.File
	for _, name := range cu.unit.files {
		copied, err := c.goldenFileCopy(name, nil)
		if err != nil {
			return err
		}
		renamed, err := c.goldenFileCopy(name, spellings)
		if err != nil {
			return err
		}
		asIs, respelled = append(asIs, copied), append(respelled, renamed)
	}
	hiddenAsIs, hiddenRespelled := goldenHiddenTypes(asIs), goldenHiddenTypes(respelled)
	for i := range asIs {
		beforeSlots, err := goldenFileSurface(cu.pkg.Name(), asIs[i], cu.unit.files[i], hiddenAsIs)
		if err != nil {
			return err
		}
		afterSlots, err := goldenFileSurface(cu.pkg.Name(), respelled[i], cu.unit.files[i], hiddenRespelled)
		if err != nil {
			return err
		}
		byPlace := map[string]string{}
		for _, s := range afterSlots {
			byPlace[s.place] = s.text
		}
		for _, s := range beforeSlots {
			text, ok := byPlace[s.place]
			projections[s.text] = append(projections[s.text], goldenProjection{text: text, dropped: !ok})
		}
	}
	return nil
}

// goldenFileCopy is a private copy of the side's file: printed and parsed again, so its positions can be cleared and
// its identifiers respelled without touching the side's tree. With spellings, every identifier of the copy whose
// original's object has its id in spellings takes the new spelling.
func (c *typeCheckedSide) goldenFileCopy(name string, spellings map[string]string) (*ast.File, error) {
	original := c.files[name]
	var b bytes.Buffer
	if err := printer.Fprint(&b, c.fset, original); err != nil {
		return nil, fmt.Errorf("golden: print %s: %w", name, err)
	}
	copied, err := parser.ParseFile(token.NewFileSet(), name, b.Bytes(), parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("golden: parse the copy of %s: %w", name, err)
	}
	if len(spellings) == 0 {
		return copied, nil
	}
	from, to := goldenIdents(original), goldenIdents(copied)
	if len(from) != len(to) {
		return nil, fmt.Errorf("golden: the copy of %s has %d identifiers, the file %d", name, len(to), len(from))
	}
	info := c.typeInfoOfFile(name)
	for i, id := range from {
		obj := info.Defs[id]
		if obj == nil {
			obj = info.Uses[id]
		}
		if obj == nil {
			continue
		}
		if spelling, ok := spellings[c.objectID(obj)]; ok {
			to[i].Name = spelling
		}
	}
	return copied, nil
}

// goldenIdents is every identifier of the file in walk order.
func goldenIdents(f *ast.File) []*ast.Ident {
	var idents []*ast.Ident
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			idents = append(idents, id)
		}
		return true
	})
	return idents
}

// goldenHiddenTypes is the package's unexported types by name: an exported alias of one prints its fields.
func goldenHiddenTypes(files []*ast.File) map[string]*ast.TypeSpec {
	hidden := map[string]*ast.TypeSpec{}
	for _, f := range files {
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.TYPE {
				for _, spec := range gd.Specs {
					if ts := spec.(*ast.TypeSpec); !ast.IsExported(ts.Name.Name) {
						hidden[ts.Name.Name] = ts
					}
				}
			}
		}
	}
	return hidden
}

// goldenSlot is one printed entry and its declaration place in the file: "<decl>.<spec>.<name>".
type goldenSlot struct{ place, text string }

// goldenFileSurface is tools/apipartition's fileSurface: the file's exported declarations as golden entries, in
// its exact form, each with its place.
func goldenFileSurface(pkg string, f *ast.File, fname string, hidden map[string]*ast.TypeSpec) ([]goldenSlot,
	error) {
	var slots []goldenSlot
	for di, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if !ast.IsExported(d.Name.Name) {
				continue
			}
			fd := *d
			fd.Doc, fd.Body = nil, nil
			goldenClearPositions(&fd)
			slots = append(slots, goldenSlot{fmt.Sprintf("%d", di),
				goldenLine(pkg, goldenFuncIdent(d), "func", goldenPrint(&fd))})
		case *ast.GenDecl:
			specSlots, err := goldenGenSurface(pkg, d, di, fname, hidden)
			if err != nil {
				return nil, err
			}
			slots = append(slots, specSlots...)
		}
	}
	return slots, nil
}

// goldenGenSurface is apipartition's GenDecl case: an exported type with its exported fields; each exported var and
// const by itself, a const repeating the last explicit type and values.
func goldenGenSurface(pkg string, d *ast.GenDecl, di int, fname string, hidden map[string]*ast.TypeSpec) (
	[]goldenSlot, error) {
	var slots []goldenSlot
	var lastType ast.Expr
	var lastValues []ast.Expr
	for si, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if !ast.IsExported(s.Name.Name) {
				continue
			}
			text, err := goldenTypeEntry(pkg, s, fname, hidden)
			if err != nil {
				return nil, err
			}
			slots = append(slots, goldenSlot{fmt.Sprintf("%d.%d", di, si), text})
		case *ast.ValueSpec:
			typ, values := s.Type, s.Values
			if d.Tok == token.CONST {
				if typ == nil && len(values) == 0 {
					typ, values = lastType, lastValues
				} else {
					lastType, lastValues = typ, values
				}
			}
			repeated := *s
			repeated.Type, repeated.Values = typ, values
			slots = append(slots, goldenValueEntries(pkg, d.Tok, &repeated, [2]int{di, si})...)
		}
	}
	return slots, nil
}

// goldenTypeEntry is an exported type's entry: an alias of an unexported type of the package printing the type it
// stands for, a struct its exported fields only.
func goldenTypeEntry(pkg string, s *ast.TypeSpec, fname string, hidden map[string]*ast.TypeSpec) (string, error) {
	ts := *s
	ts.Doc, ts.Comment = nil, nil
	if id, ok := ts.Type.(*ast.Ident); ok && ts.Assign.IsValid() && hidden[id.Name] != nil {
		ts.Type = hidden[id.Name].Type
	}
	if err := goldenExportedOnly(&ts, pkg, fname); err != nil {
		return "", err
	}
	gd := &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ts}}
	goldenClearPositions(gd)
	return goldenLine(pkg, s.Name.Name, "type", goldenPrint(gd)), nil
}

// goldenValueEntries is one entry per exported name of a var or const spec, the spec carrying the type and values a
// const repeats; an iota const is marked with its spec's index in the block. place is the declaration's index in
// the file and the spec's in the declaration.
func goldenValueEntries(pkg string, tok token.Token, s *ast.ValueSpec, place [2]int) []goldenSlot {
	var slots []goldenSlot
	typ, values := s.Type, s.Values
	for i, n := range s.Names {
		if !ast.IsExported(n.Name) {
			continue
		}
		vs := &ast.ValueSpec{Names: []*ast.Ident{n}, Type: typ}
		if i < len(values) {
			vs.Values = []ast.Expr{values[i]}
		}
		gd := &ast.GenDecl{Tok: tok, Specs: []ast.Spec{vs}}
		goldenClearPositions(gd)
		sig := goldenPrint(gd)
		if tok == token.CONST && goldenUsesIota(vs.Values) {
			sig += fmt.Sprintf(" // iota %d", place[1])
		}
		slots = append(slots, goldenSlot{fmt.Sprintf("%d.%d.%d", place[0], place[1], i),
			goldenLine(pkg, n.Name, tok.String(), sig)})
	}
	return slots
}

// goldenLine is one entry: `<package> <ident> <kind> <signature>`.
func goldenLine(pkg, ident, kind, sig string) string {
	return pkg + " " + ident + " " + kind + " " + sig
}

// goldenFuncIdent is apipartition's funcIdent: a function's name, or a method's `<Type>.<Method>`.
func goldenFuncIdent(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return d.Name.Name
	}
	if base := baseTypeIdent(d.Recv.List[0].Type); base != nil {
		return base.Name + "." + d.Name.Name
	}
	return d.Name.Name
}

// goldenUsesIota says an expression list refers to iota.
func goldenUsesIota(values []ast.Expr) bool {
	found := false
	for _, v := range values {
		ast.Inspect(v, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "iota" {
				found = true
			}
			return !found
		})
	}
	return found
}

// goldenExportedOnly is apipartition's trimToSurface: a struct keeps its exported fields; an embedded field in a
// struct or an interface is refused.
func goldenExportedOnly(ts *ast.TypeSpec, pkg, fname string) error {
	switch t := ts.Type.(type) {
	case *ast.StructType:
		st, fields := *t, *t.Fields
		var keep []*ast.Field
		for _, fd := range fields.List {
			if len(fd.Names) == 0 {
				return fmt.Errorf("golden: %s: type %s (%s) has an embedded field", pkg, ts.Name.Name, fname)
			}
			names := slices.DeleteFunc(slices.Clone(fd.Names), func(n *ast.Ident) bool { return !ast.IsExported(n.Name) })
			if len(names) == 0 {
				continue
			}
			nf := *fd
			nf.Names, nf.Doc, nf.Comment = names, nil, nil
			keep = append(keep, &nf)
		}
		fields.List = keep
		st.Fields = &fields
		ts.Type = &st
	case *ast.InterfaceType:
		it, methods := *t, *t.Methods
		var keep []*ast.Field
		for _, m := range methods.List {
			if len(m.Names) == 0 {
				return fmt.Errorf("golden: %s: type %s (%s) embeds an interface", pkg, ts.Name.Name, fname)
			}
			nm := *m
			nm.Doc, nm.Comment = nil, nil
			keep = append(keep, &nm)
		}
		methods.List = keep
		it.Methods = &methods
		ts.Type = &it
	}
	return nil
}

// goldenPrint is apipartition's print: spaces, tab indent, tab width 8.
func goldenPrint(n ast.Node) string {
	var b bytes.Buffer
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	if err := cfg.Fprint(&b, token.NewFileSet(), n); err != nil {
		return "<unprintable: " + err.Error() + ">"
	}
	return b.String()
}

// goldenClearPositions is apipartition's canon, on a private copy: every position cleared so a reflow prints the
// same text; an alias keeps its "=".
func goldenClearPositions(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		if !goldenClearTypePositions(n) {
			goldenClearOtherPositions(n)
		}
		return true
	})
}

// goldenClearTypePositions clears a type expression's positions (an instantiation with several type arguments
// among them); false when n is not one.
func goldenClearTypePositions(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncType:
		n.Func = token.NoPos
	case *ast.StructType:
		n.Struct = token.NoPos
	case *ast.InterfaceType:
		n.Interface = token.NoPos
	case *ast.StarExpr:
		n.Star = token.NoPos
	case *ast.ArrayType:
		n.Lbrack = token.NoPos
	case *ast.MapType:
		n.Map = token.NoPos
	case *ast.ChanType:
		n.Begin, n.Arrow = token.NoPos, token.NoPos
	case *ast.Ellipsis:
		n.Ellipsis = token.NoPos
	case *ast.IndexListExpr:
		n.Lbrack, n.Rbrack = token.NoPos, token.NoPos
	default:
		return false
	}
	return true
}

// goldenClearOtherPositions clears the positions of every other node canon clears.
func goldenClearOtherPositions(n ast.Node) {
	switch n := n.(type) {
	case *ast.Ident:
		n.NamePos = token.NoPos
	case *ast.FieldList:
		n.Opening, n.Closing = token.NoPos, token.NoPos
	case *ast.BasicLit:
		n.ValuePos = token.NoPos
	case *ast.IndexExpr:
		n.Lbrack, n.Rbrack = token.NoPos, token.NoPos
	case *ast.TypeSpec:
		if n.Assign.IsValid() {
			n.Assign = 1
		}
	case *ast.GenDecl:
		n.TokPos, n.Lparen, n.Rparen = token.NoPos, token.NoPos, token.NoPos
	case *ast.CompositeLit:
		n.Lbrace, n.Rbrace = token.NoPos, token.NoPos
	case *ast.CallExpr:
		n.Lparen, n.Rparen = token.NoPos, token.NoPos
	}
}

// compareGoldenEntries compares the projected and the after golden's entries as sorted multisets: one line per
// entry the after golden lacks, then one per entry it adds, each group sorted.
func compareGoldenEntries(projected, after []string) []string {
	want := map[string]int{}
	for _, e := range projected {
		want[e]++
	}
	var missing, extra []string
	for _, e := range after {
		if want[e] > 0 {
			want[e]--
			continue
		}
		extra = append(extra, "golden: entry extra "+e)
	}
	for _, e := range slices.Sorted(slices.Values(projected)) {
		if want[e] > 0 {
			want[e]--
			missing = append(missing, "golden: entry missing "+e)
		}
	}
	slices.SortFunc(extra, cmp.Compare)
	return append(missing, extra...)
}
