package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// compareMerges proves each merges entry: every dropped copy equal to the kept one, the dropped copies gone after, the
// kept copy unchanged, and every other compared declaration equal with each use of a dropped copy read as a use of the
// kept one.
func compareMerges(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	merges := make([]resolvedMerge, len(m.merges))
	for i, mg := range m.merges {
		var r []string
		merges[i], r = resolveMerge(bc, i, mg)
		refused = append(refused, r...)
	}
	if len(refused) > 0 {
		return exemptions{}, nil, nil, refused
	}
	rename := map[string]string{}
	for _, mg := range merges {
		refused = append(refused, mg.shadowRefusals(bc)...)
		for _, d := range mg.drops {
			rename[d.sym] = mg.keep.sym
		}
	}
	beforeKey := func(key string) string { return cmp.Or(rename[key], key) }
	dirs := comparedPackageDirs(bc, slices.Concat(before.changed, after.changed), nil)
	bi, br, ai, err := mergeIndexes(before, after, bc.fset, dirs, beforeKey)
	if err != nil {
		return exemptions{}, nil, nil, append(refused, err.Error())
	}
	ex = mergeExemptions(merges, bi, br, ai, beforeKey)
	keyer := newSymbolicKeyer(bc, map[string]string{})
	ex.accounted = deletedFilesOf(bc, before, after, func(obj types.Object) bool {
		_, dropped := rename[keyer.key(obj)]
		return dropped
	})
	return ex, nil, mergeDiffers(merges, bi, ai, bc, ac), refused
}

// mergeIndexes are a merge's three declaration indexes: the before side as it is and read through beforeKey, and the
// after side.
func mergeIndexes(before, after side, fset *token.FileSet, dirs map[string]bool, beforeKey func(string) string) (
	bi, br, ai *declIndex, err error) {
	if bi, err = newDeclIndex(before, fset, dirs, nil); err != nil {
		return nil, nil, nil, err
	}
	if br, err = newDeclIndex(before, fset, dirs, beforeKey); err != nil {
		return nil, nil, nil, err
	}
	ai, err = newDeclIndex(after, fset, dirs, nil)
	return bi, br, ai, err
}

// mergedObject is one keep or drop of a merges entry: its map path, its object at the before side and its symbolic
// key.
type mergedObject struct {
	path string
	obj  types.Object
	sym  string
}

// resolvedMerge is a merges entry resolved at the before side.
type resolvedMerge struct {
	index int
	keep  mergedObject
	drops []mergedObject
}

// resolveMerge resolves keep and each drop at the before side c: a package-level func, const or var of a _test.go
// file; a type or a method is merged in a rename commit.
func resolveMerge(c *typeCheckedSide, i int, mg testMerge) (resolvedMerge, []string) {
	k := newSymbolicKeyer(c, map[string]string{})
	rm := resolvedMerge{index: i}
	var refused []string
	resolve := func(p string) (mergedObject, bool) {
		o, ok := parseTestObject(p)
		var obj types.Object
		if ok {
			obj = lookupTestObject(c, o)
		}
		switch {
		case obj == nil:
			refused = append(refused, fmt.Sprintf("merges[%d]: %s is not declared at the before side", i, p))
		case !strings.HasSuffix(c.fset.Position(obj.Pos()).Filename, "_test.go"):
			refused = append(refused, fmt.Sprintf("merges[%d]: %s is declared in %s, not a test file", i, p,
				c.fset.Position(obj.Pos()).Filename))
		case isTypeName(obj):
			refused = append(refused, fmt.Sprintf("merges[%d]: %s is a type; merge it in a rename commit", i, p))
		case o.member != "":
			refused = append(refused, fmt.Sprintf("merges[%d]: %s is a method; merge it in a rename commit", i, p))
		default:
			return mergedObject{path: p, obj: obj, sym: k.key(obj)}, true
		}
		return mergedObject{}, false
	}
	rm.keep, _ = resolve(mg.keep)
	for _, d := range mg.drop {
		if obj, ok := resolve(d); ok {
			rm.drops = append(rm.drops, obj)
		}
	}
	return rm, refused
}

// isTypeName reports a type's object.
func isTypeName(obj types.Object) bool {
	_, ok := obj.(*types.TypeName)
	return ok
}

// shadowRefusals is the scope rule of a drop read as a rename onto keep's spelling: a scope enclosing a use of the
// drop, below its package scope, that declares keep's name would capture the re-pointed use. Sorted, each once.
func (mg resolvedMerge) shadowRefusals(c *typeCheckedSide) []string {
	var refused []string
	for _, d := range mg.drops {
		for _, cu := range c.units {
			for id, obj := range cu.info.Uses {
				if obj == d.obj {
					refused = append(refused, mg.shadowsAt(c, cu, id, d)...)
				}
			}
		}
	}
	slices.Sort(refused)
	return slices.Compact(refused)
}

// shadowsAt refuses each scope from the innermost one holding the use id up to the package scope (left out) that
// declares keep's name.
func (mg resolvedMerge) shadowsAt(c *typeCheckedSide, cu typeCheckedUnit, id *ast.Ident, d mergedObject) []string {
	var refused []string
	pkgScope := cu.pkg.Scope()
	for s := pkgScope.Innermost(id.Pos()); s != nil && s != pkgScope && s != types.Universe; s = s.Parent() {
		shadow := s.Lookup(mg.keep.obj.Name())
		if shadow == nil {
			continue
		}
		p := c.fset.Position(shadow.Pos())
		refused = append(refused, fmt.Sprintf("merges[%d]: %q is declared at %s:%d %s a use of %s", mg.index,
			mg.keep.obj.Name(), p.Filename, p.Line, scopeRelationEnclosing, d.path))
	}
	return refused
}

// mergeDiffers are steps 2 and 3 of a merge: each drop's text, its own key read as keep's, equal to keep's at the
// before side, and so is what stands beside it (besideText); each drop gone after; keep declared after with its before
// text and what stood beside it.
func mergeDiffers(merges []resolvedMerge, bi, ai *declIndex, bc, ac *typeCheckedSide) []string {
	var differ []string
	for _, mg := range merges {
		keepText, keepBeside := bi.textOf(mg.keep.sym), besideText(bc, declNodeOf(bc, mg.keep.obj))
		for _, d := range mg.drops {
			if dropText := replaceKey(bi.textOf(d.sym), d.sym, mg.keep.sym); dropText != keepText {
				differ = append(differ, fmt.Sprintf("merges[%d]: %s differs from %s", mg.index, d.path, mg.keep.path),
					fmt.Sprintf("merges[%d]: first differing line: %s", mg.index, firstDifferingTexts(dropText, keepText)))
			}
			if beside := besideText(bc, declNodeOf(bc, d.obj)); beside != keepBeside {
				differ = append(differ, fmt.Sprintf("merges[%d]: %s differs from %s in what stands beside it", mg.index, d.path,
					mg.keep.path), fmt.Sprintf("merges[%d]: first differing line: %s", mg.index,
					firstDifferingTexts(beside, keepBeside)))
			}
			if o, _ := parseTestObject(d.path); lookupTestObject(ac, o) != nil {
				differ = append(differ, fmt.Sprintf("merges[%d]: %s is still declared after the merge", mg.index,
					d.path))
			}
		}
		kept := besideText(ac, declNodeOf(ac, lookupTestObject(ac, mustTestObject(mg.keep.path))))
		if after := ai.textOf(mg.keep.sym); after == "" || after != keepText || kept != keepBeside {
			differ = append(differ, fmt.Sprintf("merges[%d]: %s changed in a merge commit", mg.index, mg.keep.path))
		}
	}
	return differ
}

// mergeExemptions are a merge's exemptions for the whole compare: the canonical keys of keep and of each drop at the
// before side read through beforeKey (a drop's declaration then spells keep's key, so the two are told apart by
// place), and keep's at the after side; steps 2 and 3 prove what they hold. beforeKey maps each drop to keep.
func mergeExemptions(merges []resolvedMerge, bi, br, ai *declIndex, beforeKey func(string) string) exemptions {
	ex := exemptions{absentAfter: map[string]bool{}, beforeKey: beforeKey}
	for _, mg := range merges {
		for _, o := range append([]mergedObject{mg.keep}, mg.drops...) {
			if key := br.canonAt(bi.posOf(o.sym)); key != "" {
				ex.absentAfter[key] = true
			}
		}
		if key := ai.canonAt(ai.posOf(mg.keep.sym)); key != "" {
			ex.absentAfter[key] = true
		}
	}
	return ex
}

// deletedFilesOf are the _test.go files of the before side the after side lacks, every top-level declaration of which
// (but its imports) declares objects that all pass isOwned: the deleted files a kind accounts for.
func deletedFilesOf(c *typeCheckedSide, before, after side, isOwned func(types.Object) bool) map[string]bool {
	accounted := map[string]bool{}
	for _, name := range before.changed {
		if _, held := after.files[name]; !held && strings.HasSuffix(name, "_test.go") && c.files[name] != nil &&
			fileOwnedBy(c, name, isOwned) {
			accounted[name] = true
		}
	}
	return accounted
}

// fileOwnedBy reports whether every top-level declaration of the file name but its imports declares at least one
// object and only objects that pass isOwned.
func fileOwnedBy(c *typeCheckedSide, name string, isOwned func(types.Object) bool) bool {
	info := c.typeInfoOfFile(name)
	for _, decl := range c.files[name].Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			continue
		}
		objs := declaredObjects(decl, info)
		if len(objs) == 0 || slices.ContainsFunc(objs, func(o types.Object) bool { return !isOwned(o) }) {
			return false
		}
	}
	return true
}

// replaceKey replaces each whole occurrence of the symbolic key from in text, and each key under it (from#… or
// from.…), with to.
func replaceKey(text, from, to string) string {
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_./~+-])` + regexp.QuoteMeta(from) + `([^A-Za-z0-9_]|$)`)
	return re.ReplaceAllString(text, "${1}"+strings.ReplaceAll(to, "$", "$$")+"${2}")
}

// firstDifferingTexts is the first line where a and b differ, each trimmed and quoted.
func firstDifferingTexts(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range max(len(al), len(bl)) {
		var x, y string
		if i < len(al) {
			x = al[i]
		}
		if i < len(bl) {
			y = bl[i]
		}
		if x != y {
			return fmt.Sprintf("%q, not %q", strings.TrimSpace(x), strings.TrimSpace(y))
		}
	}
	return "none"
}

// declIndex is one side type-checked afresh from source, its files rewritten to their symbolic keys (then through a
// kind's beforeKey, when one is given), so a kind's own steps read canonical keys and texts without touching the
// trees the whole compare rewrites.
type declIndex struct {
	r     *rewrittenSide
	pos   map[string]string // a declaration's symbolic key → its declaring name's place, file:line:col
	canon map[string]string // a declaring name's place → its declaration's canonical key
}

// newDeclIndex type-checks s into fset and indexes the top-level declarations of every file it compiles; dirs are
// indexed whether or not a unit compiles a file of them.
func newDeclIndex(s side, fset *token.FileSet, dirs map[string]bool, beforeKey func(string) string) (
	*declIndex, error) {
	c, err := checkSide(s, fset)
	if err != nil {
		return nil, err
	}
	all := maps.Clone(dirs)
	for name := range c.files {
		all[path.Dir(name)] = true
	}
	r := rewriteToSymbolicKeys(c, newSymbolicKeyer(c, map[string]string{}), all)
	ix := &declIndex{r: r, pos: map[string]string{}, canon: map[string]string{}}
	for _, name := range r.names {
		for _, decl := range c.files[name].Decls {
			for _, id := range declaredNames(decl) {
				ix.pos[id.Name] = c.fset.Position(id.Pos()).String()
			}
		}
	}
	if beforeKey != nil {
		remapKeys(r, beforeKey)
		r.decls = map[string]ast.Node{}
		r.indexDecls()
	}
	for key, node := range r.decls {
		for _, id := range declaredNamesOfNode(node) {
			ix.canon[c.fset.Position(id.Pos()).String()] = key
		}
	}
	return ix, nil
}

// declaredNames are the names a top-level declaration declares: a function's or method's, each name of a value spec,
// each type's.
func declaredNames(decl ast.Decl) []*ast.Ident {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return []*ast.Ident{d.Name}
	case *ast.GenDecl:
		var ids []*ast.Ident
		for _, spec := range d.Specs {
			ids = append(ids, declaredNamesOfNode(spec)...)
		}
		return ids
	}
	return nil
}

// declaredNamesOfNode is declaredNames of a declaration or of one spec.
func declaredNamesOfNode(n ast.Node) []*ast.Ident {
	switch s := n.(type) {
	case *ast.ValueSpec:
		return s.Names
	case *ast.TypeSpec:
		return []*ast.Ident{s.Name}
	case ast.Decl:
		return declaredNames(s)
	}
	return nil
}

// posOf is the declaring name's place of the declaration keyed sym; "" when the side declares none.
func (ix *declIndex) posOf(sym string) string { return ix.pos[sym] }

// canonAt is the canonical key of the declaration whose name is at pos; "" when none is.
func (ix *declIndex) canonAt(pos string) string {
	if pos == "" {
		return ""
	}
	return ix.canon[pos]
}

// textOf is the canonical text of the declaration keyed sym (a function without its doc comment, a value spec
// without its comments); "" when the side declares none.
func (ix *declIndex) textOf(sym string) string {
	switch n := ix.r.decls[ix.canonAt(ix.posOf(sym))].(type) {
	case *ast.FuncDecl:
		return funcText(n)
	case *ast.ValueSpec:
		return specText(n)
	case nil:
		return ""
	default:
		return nodeText(n)
	}
}
