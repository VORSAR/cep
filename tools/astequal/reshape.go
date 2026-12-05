package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// testReshape is one reshapes[] entry of a rename map: declarations moved between the _test.go files of one package
// directory, test ids unchanged. A name in both from and to is a file that keeps part of its declarations. The loader
// leaves from or to nil when it is not a non-empty array of strings, which rule 21 refuses.
type testReshape struct {
	dir      string   // "." for the root, else a clean repo-relative directory
	from, to []string // _test.go base names
}

// reshapedDecl is where one named top-level declaration of an entry's files is at one side.
type reshapedDecl struct {
	name    string       // its kind and symbolic key: "func <key>", "method <key>", "type <key>", "var <key>" or "const …"
	file    string       // the base name of the file declaring it
	context string       // that file's context (fileContext)
	obj     types.Object // the declared object
}

// reshapedFiles is one side of an entry, read from the files the side compiles, so a file go ignores is never one of
// them: the named declarations of the entry's files by symbolic key, the entry's files present, and the harness.
type reshapedFiles struct {
	decls    map[string]reshapedDecl
	compiled map[string]bool // the entry's base names the side compiles
	// harnessAt maps each named harness declaration of the directory's _test.go files (TestMain, a flag variable), by
	// its spelling at this side, to the base name of its file.
	harnessAt map[string]string
	// inits and blanks count the init functions and the package-level var _ specs of each of the entry's files: they
	// have no name to follow, so a file whose count changes has had one moved.
	inits, blanks map[string]int
}

// proveReshapes proves a rename map's reshapes entries over both type-checked sides (the rename map's rule 21), before
// the rename path rewrites them; spellings are the before side's new spellings (objectID → spelling) of the objects the
// map renames, so a declaration is followed across both a rename and a move. Per entry: the named declarations of its
// files, per package, are the same at both sides; a moved declaration's file keeps its context; the harness stays in
// its file. It returns the deleted from files and added to files the rename path must not refuse as unpaired, and the
// moved Test, Benchmark, Fuzz and Example functions by their after-side symbolic keys, which its order check skips.
func proveReshapes(bc, ac *typeCheckedSide, entries []testReshape, spellings map[string]string) (
	accounted, orderSkip map[string]bool, printed, differ, refused []string) {
	accounted, orderSkip = map[string]bool{}, map[string]bool{}
	if len(entries) == 0 {
		return accounted, orderSkip, nil, nil, nil
	}
	bk, ak := newSymbolicKeyer(bc, spellings), newSymbolicKeyer(ac, map[string]string{})
	for i, e := range entries {
		label := fmt.Sprintf("reshapes[%d]: ", i)
		names := slices.Compact(slices.Sorted(slices.Values(slices.Concat(e.from, e.to))))
		b, a := readReshapedFiles(bk, e.dir, names), readReshapedFiles(ak, e.dir, names)
		refused = append(refused, labelled(label, harnessMoves(b, a, names))...)
		differ = append(differ, labelled(label, declarationMoves(b, a))...)
		addAccounted(accounted, e, b, a)
		for _, key := range movedTests(b, a) {
			orderSkip[key] = true
			printed = append(printed, fmt.Sprintf("%s%s moved %s -> %s; the run order skips it", label, key,
				b.decls[key].file, a.decls[key].file))
		}
	}
	return accounted, orderSkip, printed, differ, refused
}

// compareReshapes proves rule 21's entries of a rename map: each entry's declarations stay in its files with their
// build context and harness in place; it returns the deleted and added files the rename path must not refuse as
// unpaired, and the moved test functions its order check must skip. The declarations the map renames are followed by
// their new spellings.
func compareReshapes(bc, ac *typeCheckedSide, m *renameMap) (
	accounted, orderSkip map[string]bool, printed, differ, refused []string) {
	targets, _ := bc.resolveTargets(m) // the rename path refuses an entry that resolves to no object
	return proveReshapes(bc, ac, m.reshapes, newSpellings(targets, m))
}

// addAccounted adds the entry's from files the after side no longer compiles and its to files the before side did not:
// the deleted and added files the entry explains.
func addAccounted(accounted map[string]bool, e testReshape, b, a reshapedFiles) {
	for _, f := range e.from {
		if b.compiled[f] && !a.compiled[f] {
			accounted[path.Join(e.dir, f)] = true
		}
	}
	for _, f := range e.to {
		if a.compiled[f] && !b.compiled[f] {
			accounted[path.Join(e.dir, f)] = true
		}
	}
}

// labelled prefixes each line with label.
func labelled(label string, lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, label+line)
	}
	return out
}

// readReshapedFiles reads one side of an entry of directory dir whose files are names, keyed by k.
func readReshapedFiles(k *symbolicKeyer, dir string, names []string) reshapedFiles {
	r := reshapedFiles{
		decls: map[string]reshapedDecl{}, compiled: map[string]bool{}, harnessAt: map[string]string{},
		inits: map[string]int{}, blanks: map[string]int{},
	}
	c := k.side
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		base := path.Base(name)
		if path.Dir(name) != dir || !strings.HasSuffix(base, "_test.go") {
			continue
		}
		file, info := c.files[name], c.typeInfoOfFile(name)
		inEntry := slices.Contains(names, base)
		if inEntry {
			r.compiled[base] = true
		}
		build, _ := fileDirectives(file)
		ctx := fileContext(name, file.Name.Name, build)
		for _, decl := range file.Decls {
			r.addHarness(k, decl, info, base, inEntry)
			if inEntry {
				for _, d := range namedDecls(k, decl, info) {
					d.file, d.context = base, ctx
					r.decls[k.key(d.obj)] = d
				}
			}
		}
	}
	return r
}

// namedDecls are the named objects one top-level declaration declares, each with its printed name; an import, an init
// function, a function named _ and a blank variable are not among them.
func namedDecls(k *symbolicKeyer, decl ast.Decl, info *types.Info) []reshapedDecl {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		fn := info.Defs[d.Name]
		switch {
		case d.Recv != nil:
			return []reshapedDecl{{name: "method " + k.key(fn), obj: fn}}
		case d.Name.Name != "init" && d.Name.Name != "_":
			return []reshapedDecl{{name: "func " + k.key(fn), obj: fn}}
		}
	case *ast.GenDecl:
		return namedSpecs(k, d, info)
	}
	return nil
}

// namedSpecs are the named objects a type, var or const declaration declares, each printed with its token.
func namedSpecs(k *symbolicKeyer, d *ast.GenDecl, info *types.Info) []reshapedDecl {
	var out []reshapedDecl
	if d.Tok == token.IMPORT {
		return nil
	}
	for _, spec := range d.Specs {
		for _, id := range specNames(spec) {
			if obj := info.Defs[id]; id.Name != "_" && obj != nil {
				out = append(out, reshapedDecl{name: d.Tok.String() + " " + k.key(obj), obj: obj})
			}
		}
	}
	return out
}

// specNames are the names a type, var or const spec declares.
func specNames(spec ast.Spec) []*ast.Ident {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		return []*ast.Ident{s.Name}
	case *ast.ValueSpec:
		return s.Names
	}
	return nil
}

// addHarness takes one top-level declaration of the file base into the harness: TestMain and each flag variable by
// its spelling, wherever in the directory it is; an init function and a var _ spec counted for a file of the entry.
func (r *reshapedFiles) addHarness(k *symbolicKeyer, decl ast.Decl, info *types.Info, base string, inEntry bool) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		switch {
		case d.Recv != nil:
		case d.Name.Name == "TestMain":
			r.harnessAt[k.spellingOf(info.Defs[d.Name])] = base
		case d.Name.Name == "init" && inEntry:
			r.inits[base]++
		}
	case *ast.GenDecl:
		if d.Tok == token.VAR {
			r.addVarHarness(k, d, info, base, inEntry)
		}
	}
}

// addVarHarness takes a var declaration's flag variables, and for a file of the entry its var _ specs, into the
// harness.
func (r *reshapedFiles) addVarHarness(k *symbolicKeyer, d *ast.GenDecl, info *types.Info, base string, inEntry bool) {
	for _, spec := range d.Specs {
		s := spec.(*ast.ValueSpec)
		if inEntry && slices.ContainsFunc(s.Names, func(n *ast.Ident) bool { return n.Name == "_" }) {
			r.blanks[base]++
		}
		for _, n := range flagVariables(s, info) {
			r.harnessAt[k.spellingOf(info.Defs[n])] = base
		}
	}
}

// flagVariables are the names of a var spec whose initialiser calls a function or method of package flag: each name
// with its own value, or every name of a spec whose one value initialises them all.
func flagVariables(s *ast.ValueSpec, info *types.Info) []*ast.Ident {
	var out []*ast.Ident
	for i, n := range s.Names {
		switch {
		case n.Name == "_":
		case len(s.Values) == len(s.Names) && callsFlag(s.Values[i], info):
			out = append(out, n)
		case len(s.Values) == 1 && len(s.Names) > 1 && callsFlag(s.Values[0], info):
			out = append(out, n)
		}
	}
	return out
}

// callsFlag reports whether e calls, anywhere inside it, a function or method package flag declares.
func callsFlag(e ast.Expr, info *types.Info) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		if sel, isSel := call.Fun.(*ast.SelectorExpr); isSel {
			fn, isFunc := info.Uses[sel.Sel].(*types.Func)
			found = isFunc && fn.Pkg() != nil && fn.Pkg().Path() == "flag"
		}
		return !found
	})
	return found
}

// harnessMoves are the harness declarations that changed file between the sides: a named one at both sides in two
// files, one of them the entry's; an init or var _ count that changed in a file of the entry.
func harnessMoves(b, a reshapedFiles, names []string) []string {
	var moved []string
	for _, name := range slices.Sorted(maps.Keys(b.harnessAt)) {
		fb := b.harnessAt[name]
		fa, inA := a.harnessAt[name]
		if inA && fa != fb && (slices.Contains(names, fb) || slices.Contains(names, fa)) {
			moved = append(moved, name)
		}
	}
	for _, f := range names {
		if b.inits[f] != a.inits[f] {
			moved = append(moved, "init")
		}
		if b.blanks[f] != a.blanks[f] {
			moved = append(moved, "var _")
		}
	}
	slices.Sort(moved)
	lines := make([]string, 0, len(moved))
	for _, name := range slices.Compact(moved) {
		lines = append(lines, name+" is harness; a reshape does not move it")
	}
	return lines
}

// declarationMoves are the named declarations of the entry's files at one side only, and each moved declaration whose
// file's context changed, in key order.
func declarationMoves(b, a reshapedFiles) []string {
	var lines []string
	for _, key := range slices.Sorted(maps.Keys(b.decls)) {
		d := b.decls[key]
		moved, held := a.decls[key]
		switch {
		case !held:
			lines = append(lines, fmt.Sprintf("%s is in %s before and in no file of the entry after", d.name, d.file))
		case moved.file != d.file && moved.context != d.context:
			lines = append(lines, fmt.Sprintf("%s: build %s before; %s after", d.name, d.context, moved.context))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(a.decls)) {
		if d, held := b.decls[key]; !held {
			d = a.decls[key]
			lines = append(lines, fmt.Sprintf("%s is in %s after and in no file of the entry before", d.name, d.file))
		}
	}
	return lines
}

// movedTests are the symbolic keys, sorted, of the Test, Benchmark, Fuzz and Example functions of the entry's files
// that changed file between the sides.
func movedTests(b, a reshapedFiles) []string {
	var keys []string
	for _, key := range slices.Sorted(maps.Keys(a.decls)) {
		d := a.decls[key]
		if before, held := b.decls[key]; held && before.file != d.file && goTestKind(d.obj) > 0 {
			keys = append(keys, key)
		}
	}
	return keys
}
