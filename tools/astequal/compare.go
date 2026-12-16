package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// typedSides is the two sides a compare reads: each as loaded and as type-checked.
type typedSides struct {
	before, after                       side
	beforeTypeChecked, afterTypeChecked *typeCheckedSide
}

// compareRewritten is the core's compare: the compared packages' identifiers rewritten to their symbolic keys,
// the before side's under spellings, the two canonical forms compared, a differing key followed by its identifier
// lines, and the counts of the exit-0 line. When nothing differs, a differing order (orderRefusals) is the refusal.
func compareRewritten(sides typedSides, targets []target, spellings map[string]string) verdict {
	return compareRewrittenSkipping(sides, targets, spellings, nil)
}

// compareRewrittenSkipping is compareRewritten with the test functions of orderSkip (symbolic keys) left out of both
// sides' run orders, as a rename map's reshapes ask; a nil orderSkip judges every order as orderRefusals does.
func compareRewrittenSkipping(sides typedSides, targets []target, spellings map[string]string,
	orderSkip map[string]bool) verdict {
	bc, ac := sides.beforeTypeChecked, sides.afterTypeChecked
	dirs := comparedPackageDirs(bc, slices.Concat(sides.before.changed, sides.after.changed), targets)
	b := rewriteToSymbolicKeys(bc, newSymbolicKeyer(bc, spellings), dirs)
	a := rewriteToSymbolicKeys(ac, newSymbolicKeyer(ac, map[string]string{}), dirs)
	orders := orderRefusals(b, a, dirs)
	if orderSkip != nil {
		orders = kindOrderRefusals(b, a, dirs, orderSkip)
	}
	differ, decls := compareCanon(b.canonicalForm(sides.before), a.canonicalForm(sides.after))
	if len(differ) == 0 && len(orders) > 0 {
		return verdict{refused: orders}
	}
	v := verdict{decls: decls, idents: len(a.oldSpellings), renamed: len(targets)}
	v.files = len(slices.Compact(slices.Sorted(slices.Values(slices.Concat(b.names, a.names)))))
	for _, key := range differ {
		v.differ = append(v.differ, key+" differs")
		v.differ = append(v.differ, renamedIdentifierLines(bc.fset, b, a, key)...)
	}
	return v
}

// goFileDiffers reports whether a .go path the sides' changed lists name is on one side only or differs in bytes.
func goFileDiffers(before, after side) bool {
	for _, p := range slices.Concat(before.changed, after.changed) {
		b, inBefore := before.files[p]
		a, inAfter := after.files[p]
		if strings.HasSuffix(p, ".go") && (inBefore != inAfter || !bytes.Equal(b, a)) {
			return true
		}
	}
	return false
}

// comparedPackageDirs is the set of package directories the core compares: each directory holding a changed .go file
// or a unit that declares a renamed object or imports, through any units, a package that does (an importer's binding
// can change).
func comparedPackageDirs(bc *typeCheckedSide, changed []string, targets []target) map[string]bool {
	dirs := map[string]bool{}
	for _, p := range changed {
		if strings.HasSuffix(p, ".go") {
			dirs[path.Dir(p)] = true
		}
	}
	declaring := map[string]bool{}
	for _, tg := range targets {
		declaring[tg.obj.Pkg().Path()] = true
	}
	reaches := map[*types.Package]bool{} // a unit's package → declares a renamed object or imports one that reaches it
	for _, cu := range bc.units {        // imports first: checkSide's order
		reached := declaring[cu.unit.path] || slices.ContainsFunc(cu.pkg.Imports(), func(imported *types.Package) bool {
			return reaches[imported]
		})
		reaches[cu.pkg] = reached
		for _, f := range cu.unit.files {
			dirs[path.Dir(f)] = dirs[path.Dir(f)] || reached
		}
	}
	return dirs
}

// rewrittenSide is one side's compared files after every identifier was set to its object's symbolic key.
type rewrittenSide struct {
	side         *typeCheckedSide
	keyer        *symbolicKeyer
	names        []string              // the compared files, sorted
	oldSpellings map[*ast.Ident]string // each rewritten identifier → its spelling before the rewrite
	decls        map[string]ast.Node   // a canonical declaration key → its declaration or spec
}

// keySeparator joins the keys of an identifier that names several objects: an embedded field and its type, the clause
// objects of a type switch's symbol. No key holds it.
const keySeparator = "|"

// rewriteToSymbolicKeys sets each identifier of the files in dirs to the key of the object it names (namedObjects, by
// the first unit compiling the file), or their keys joined by keySeparator, and a type switch's symbol to
// typeSwitchSymbolKey; one with no object (the package clause, _) and the predeclared iota (decls.go's usesIota reads
// it) keep their spelling. Keys are computed before any change.
func rewriteToSymbolicKeys(c *typeCheckedSide, k *symbolicKeyer, dirs map[string]bool) *rewrittenSide {
	r := &rewrittenSide{side: c, keyer: k, oldSpellings: map[*ast.Ident]string{}, decls: map[string]ast.Node{}}
	iota := types.Universe.Lookup("iota")
	keyed := map[*ast.Ident]string{}
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if !dirs[path.Dir(name)] {
			continue
		}
		r.names = append(r.names, name)
		info := c.typeInfoOfFile(name)
		ast.Inspect(c.files[name], func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			var keys []string
			for _, obj := range namedObjects(info, id) {
				if obj == iota {
					return true
				}
				keys = append(keys, k.key(obj))
			}
			if key := cmp.Or(strings.Join(keys, keySeparator), k.typeSwitchSymbolKey(id)); key != "" {
				keyed[id] = key
			}
			return true
		})
	}
	for id, key := range keyed {
		r.oldSpellings[id], id.Name = id.Name, key
	}
	r.indexDecls()
	return r
}

// indexDecls maps each canonical declaration key of the compared files to its node, keyed as sideState.parsed does.
func (r *rewrittenSide) indexDecls() {
	states := map[string]*contextCounters{}
	isIndexed := func(key string) bool { return r.decls[key] != nil }
	for _, name := range r.names {
		file := r.side.files[name]
		build, _ := fileDirectives(file)
		ctx := fileContext(name, file.Name.Name, build)
		if states[ctx] == nil {
			states[ctx] = &contextCounters{}
		}
		for _, decl := range file.Decls {
			for _, it := range keyDecl(decl, states[ctx]) {
				r.decls[uniqueDeclKey(ctx, it.key, isIndexed)] = declNodeAt(decl, it.pos)
			}
		}
	}
}

// declNodeAt is the node the keyedDecl at pos keys: a spec (the first one's keyedDecl is at the GenDecl's
// position), else decl.
func declNodeAt(decl ast.Decl, pos token.Pos) ast.Node {
	if d, ok := decl.(*ast.GenDecl); ok {
		for i, s := range d.Specs {
			if s.Pos() == pos || (i == 0 && d.Pos() == pos) {
				return s
			}
		}
	}
	return decl
}

// canonicalForm feeds the rewritten files to a fresh sideState and finishes it as canonical does.
func (r *rewrittenSide) canonicalForm(s side) map[string]string {
	st := newSideState()
	for _, name := range r.names {
		st.parsed(name, r.side.fset, r.side.files[name], len(s.files[name]))
	}
	return st.finishedForm()
}

// renamedIdentifierLines walks a differing declaration's two rewritten trees in step: "<file:line:col>: <spelling>
// resolves to <after key>, before <before key>" per differing identifier; a missing key or other shape gives none.
func renamedIdentifierLines(fset *token.FileSet, b, a *rewrittenSide, key string) []string {
	bNodes, aNodes := preorderNodes(b.decls[key]), preorderNodes(a.decls[key])
	if len(bNodes) == 0 || len(bNodes) != len(aNodes) {
		return nil
	}
	for i := range bNodes {
		if fmt.Sprintf("%T", bNodes[i]) != fmt.Sprintf("%T", aNodes[i]) {
			return nil
		}
	}
	var lines []string
	for i := range bNodes {
		bID, isIdent := bNodes[i].(*ast.Ident)
		if aID, _ := aNodes[i].(*ast.Ident); isIdent && bID.Name != aID.Name {
			lines = append(lines, fmt.Sprintf("%s: %s resolves to %s, before %s",
				fset.Position(aID.Pos()), cmp.Or(a.oldSpellings[aID], aID.Name), aID.Name, bID.Name))
		}
	}
	return lines
}

// preorderNodes lists n's nodes in ast.Inspect's order; nil gives none.
func preorderNodes(n ast.Node) []ast.Node {
	if n == nil {
		return nil
	}
	var nodes []ast.Node
	ast.Inspect(n, func(c ast.Node) bool {
		if c != nil {
			nodes = append(nodes, c)
		}
		return true
	})
	return nodes
}

// goLiteral is one literals entry located in a type-checked Go file of the before side: the string literal holding
// it, where the entry's from starts within the literal's source text, and the entry with its index in literals.
type goLiteral struct {
	lit    *ast.BasicLit
	offset int // the from's start in the file
	within int // the from's start in lit.Value
	index  int
	edit   literalEdit
}

// locateGoLiterals locates each literals entry whose file is a type-checked Go file of the before side: the occurrence
// by its line or found once, inside one STRING token, the token still one STRING token after the entry, and the decoded
// values passing the token rule; two entries on overlapping bytes are refused with rule T's line. An entry of a file
// neither side's changed list names, whatever its kind, is refused, and so is an entry of a compared .go file no unit
// compiles at the before side; entries of other files are rule T's.
func locateGoLiterals(bc *typeCheckedSide, before, after side, m *renameMap) ([]goLiteral, []string) {
	var located []goLiteral
	var refused []string
	pairs := renamePairs(m)
	for i, edit := range m.literals {
		file := bc.files[edit.file]
		switch {
		case !slices.Contains(before.changed, edit.file) && !slices.Contains(after.changed, edit.file):
			refused = append(refused, fmt.Sprintf("literals[%d]: %s is not changed by this commit", i, edit.file))
			continue
		case isLiteralFileUnlocatable(file, before, edit.file, m):
			refused = append(refused, fmt.Sprintf("literals[%d]: %s is not compiled at the before side; "+
				"the proof cannot locate it", i, edit.file))
			continue
		case file == nil:
			continue
		}
		src := before.files[edit.file]
		offset, refusal := locateLiteral(i, edit, src)
		if refusal == "" {
			var l goLiteral
			source := goLiteralSource{bc.fset, file, src, m.isLiteralsOnly()}
			if l, refusal = source.locate(i, offset, edit, pairs); refusal == "" {
				located = append(located, l)
			}
		}
		if refusal != "" {
			refused = append(refused, refusal)
		}
	}
	return located, append(refused, overlappingGoLiterals(located)...)
}

// isLiteralFileUnlocatable reports a compared .go file no unit compiles under its own path at the before side: one
// the commit adds, a moved file's after-side path included.
func isLiteralFileUnlocatable(file *ast.File, before side, name string, m *renameMap) bool {
	return (file == nil || before.movedFiles[name] != "") && changedFileRule(name, m, "") == changedFileGoCompare
}

// overlappingGoLiterals is rule T's overlap refusal over the located entries: in file and offset order, an entry
// that starts inside the bytes of the one before it in its file, "literals[<j>]: "<from>" overlaps literals[<i>]".
func overlappingGoLiterals(located []goLiteral) []string {
	inOrder := slices.SortedFunc(slices.Values(located), func(a, b goLiteral) int {
		return cmp.Or(strings.Compare(a.edit.file, b.edit.file), a.offset-b.offset, a.index-b.index)
	})
	var refused []string
	for k := 1; k < len(inOrder); k++ {
		previous, l := inOrder[k-1], inOrder[k]
		if l.edit.file == previous.edit.file && l.offset < previous.offset+len(previous.edit.from) {
			refused = append(refused, fmt.Sprintf(`literals[%d]: "%s" overlaps literals[%d]`, l.index, l.edit.from,
				previous.index))
		}
	}
	return refused
}

// goLiteralSource is one type-checked Go file of the before side: its syntax tree, in fset, and its bytes; editAllowed
// is set for a literals-only map, whose listed edit is itself the change the token check allows.
type goLiteralSource struct {
	fset        *token.FileSet
	file        *ast.File
	src         []byte
	editAllowed bool
}

// locate checks literals entry i, found at offset of the file's bytes, and returns its string literal.
func (g goLiteralSource) locate(i, offset int, edit literalEdit, pairs map[string][]string) (goLiteral, string) {
	line := bytes.Count(g.src[:offset], []byte("\n")) + 1
	start, text, ok := stringTokenHolding(g.src, offset, offset+len(edit.from))
	if !ok {
		return goLiteral{}, fmt.Sprintf(`literals[%d]: "%s" at %s:%d is not inside one string literal`, i, edit.from,
			edit.file, line)
	}
	lit, isTag := g.stringLiteralAt(start)
	if isTag {
		return goLiteral{}, fmt.Sprintf("literals[%d]: %s:%d is a struct tag; a rename never edits one", i, edit.file, line)
	}
	within := offset - start
	edited := text[:within] + edit.to + text[within+len(edit.from):]
	beforeValue, _ := strconv.Unquote(text)
	afterValue, err := strconv.Unquote(edited)
	if err != nil || !isOneStringToken(edited) {
		return goLiteral{}, fmt.Sprintf(`literals[%d]: "%s" does not keep one string literal`, i, edit.to)
	}
	if reason, ok := applyTokenRule(beforeValue, afterValue, pairs); !ok && !g.editAllowed {
		return goLiteral{}, fmt.Sprintf(`literals[%d]: "%s" → "%s" is not a rename under this map (%s)`, i, edit.from,
			edit.to, reason)
	}
	return goLiteral{lit: lit, offset: offset, within: within, index: i, edit: edit}, ""
}

// stringLiteralAt is the file's string literal starting at offset start, and whether it is a struct field's tag (a
// tag names a JSON, XML or grammar key, never an object, so a literals entry never edits one).
func (g goLiteralSource) stringLiteralAt(start int) (*ast.BasicLit, bool) {
	var lit *ast.BasicLit
	isTag := false
	ast.Inspect(g.file, func(n ast.Node) bool {
		field, isField := n.(*ast.Field)
		if isField && field.Tag != nil && g.fset.Position(field.Tag.Pos()).Offset == start {
			lit, isTag = field.Tag, true
		}
		if b, isLit := n.(*ast.BasicLit); isLit && g.fset.Position(b.Pos()).Offset == start {
			lit = b
		}
		return lit == nil
	})
	return lit, isTag
}

// stringTokenHolding scans src (go/scanner, comments skipped) for the STRING token whose span holds [start, end):
// its offset and source text.
func stringTokenHolding(src []byte, start, end int) (int, string, bool) {
	var s scanner.Scanner
	f := token.NewFileSet().AddFile("", -1, len(src))
	s.Init(f, src, nil, 0)
	for {
		pos, tok, text := s.Scan()
		if tok == token.EOF || f.Offset(pos) > start {
			return 0, "", false
		}
		if at := f.Offset(pos); tok == token.STRING && at <= start && end <= at+len(text) {
			return at, text, true
		}
	}
}

// isOneStringToken reports whether text scans, without an error, as exactly one STRING token.
func isOneStringToken(text string) bool {
	var s scanner.Scanner
	scanErrors := 0
	f := token.NewFileSet().AddFile("", -1, len(text))
	s.Init(f, []byte(text), func(token.Position, string) { scanErrors++ }, 0)
	_, tok, lit := s.Scan()
	_, next, _ := s.Scan()
	if next == token.SEMICOLON {
		_, next, _ = s.Scan()
	}
	return scanErrors == 0 && tok == token.STRING && lit == text && next == token.EOF
}

// applyGoLiterals replaces each located entry's from with its to in its string literal, the last in a file first,
// so a listed literal compares equal and an unlisted change still differs.
func applyGoLiterals(located []goLiteral) {
	slices.SortFunc(located, func(a, b goLiteral) int {
		return cmp.Or(strings.Compare(a.edit.file, b.edit.file), b.offset-a.offset)
	})
	for _, l := range located {
		l.lit.Value = l.lit.Value[:l.within] + l.edit.to + l.lit.Value[l.within+len(l.edit.from):]
	}
}
