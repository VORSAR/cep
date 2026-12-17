package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The harness texts of two directories leave out the package each key belongs to (packageRelative), so that a test
// helper each declares reads alike; the helpers are compared one by one. A production object has no such compare: p's
// Setup is not q's, though both read Setup. So what a TestMain or its helpers use of production code keeps its full
// name in the texts.

// productionMark stands before the key of a production object in a harness text. Its last character keeps
// packageRelative from the key, and none is special in a pattern.
const productionMark = "production~"

// productionKey finds each marked key in a text.
var productionKey = regexp.MustCompile(productionMark + `([^"\\ ]+)`)

// markProduction marks each key of a production object in the test files of r, but those of a package-level spec of
// blank variables alone: an assertion such as var _ Reader = T{} is no part of a run. restoreSpellings takes the marks
// away with the keys.
func markProduction(r *rewrittenSide) {
	for _, name := range r.names {
		if !strings.HasSuffix(name, "_test.go") {
			continue
		}
		info := r.side.typeInfoOfFile(name)
		for _, decl := range r.side.files[name].Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				r.markProductionIn(decl, info)
				continue
			}
			for _, spec := range gd.Specs {
				if vs, isValue := spec.(*ast.ValueSpec); !isValue || slices.ContainsFunc(vs.Names, isNamed) {
					r.markProductionIn(spec, info)
				}
			}
		}
	}
}

// isNamed reports an identifier that is not the blank one.
func isNamed(id *ast.Ident) bool { return id.Name != "_" }

// markProductionIn is markProduction for one declaration or spec of a test file. The name of an embedded production
// type is also the field it declares, by whose key the rewrite spells it: the type's marked key follows that.
func (r *rewrittenSide) markProductionIn(node ast.Node, info *types.Info) {
	ast.Inspect(node, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || info.Uses[id] == nil {
			return true
		}
		used, isField := info.Uses[id], info.Defs[id] != nil
		file := r.side.fset.Position(used.Pos()).Filename
		_, isKeyed := r.oldSpellings[id]
		switch {
		case !isKeyed || r.side.files[file] == nil || strings.HasSuffix(file, "_test.go"):
		case isField:
			id.Name += " " + productionMark + r.keyer.key(used)
		default:
			id.Name = productionMark + id.Name
		}
		return true
	})
}

// otherProduction is how two harness texts differ when their sources may read alike: the first production object of
// one that is another in the other, as " (<before> is <after>)"; "" when they use the same.
func otherProduction(bText, aText string) string {
	b, a := productionKey.FindAllStringSubmatch(bText, -1), productionKey.FindAllStringSubmatch(aText, -1)
	for i := range min(len(b), len(a)) {
		if b[i][1] != a[i][1] {
			return fmt.Sprintf(" (%s is %s)", b[i][1], a[i][1])
		}
	}
	return ""
}

// mainReads is what the TestMain of a directory, with every test declaration it reaches, takes from where it runs: the
// repo paths its code reads or embeds, the build constraints it is compiled under, how it asks for its directory, and
// the value of each constant, which iota takes from its place in its group; each sorted.
type mainReads struct{ paths, builds, uses, constants []string }

// mainReadsOf is mainReads of dir at the side c; a directory without a TestMain reads nothing.
func mainReadsOf(c *typeCheckedSide, dir string, tracked map[string]bool) mainReads {
	var nodes []ast.Node
	var reads mainReads
	for _, obj := range mainDeclarations(c, dir) {
		nodes, reads.builds = append(nodes, declNodeOf(c, obj)), append(reads.builds, buildOf(c, obj))
		if constant, ok := obj.(*types.Const); ok {
			reads.constants = append(reads.constants, constant.Name()+" = "+constant.Val().ExactString())
		}
	}
	if len(nodes) == 0 {
		return reads
	}
	run := newRunReader(c)
	form, places := &pathForm{dir: dir, tracked: tracked, uses: newTextReader(run, nodes)}, newPlaceReader(run, nodes)
	for _, node := range nodes {
		file := c.files[c.fset.Position(node.Pos()).Filename]
		info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
		paths := opened(info, node)
		ast.Inspect(node, func(n ast.Node) bool {
			if p, ok := form.pathOf(info, n, paths); ok {
				reads.paths = append(reads.paths, p)
			}
			return true
		})
		if _, isVar := node.(*ast.ValueSpec); isVar {
			for _, pattern := range embedPatterns(file) {
				reads.paths = append(reads.paths, path.Join(dir, pattern.path))
			}
		}
		reads.uses = slices.Concat(reads.uses, directoryUses(c, info, node), places.usesOf(node))
	}
	for _, list := range []*[]string{&reads.paths, &reads.builds, &reads.uses, &reads.constants} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
	return reads
}

// mainDeclarations are the TestMain of dir's test files at the side c and every test declaration it reaches.
func mainDeclarations(c *typeCheckedSide, dir string) []types.Object {
	k := newSymbolicKeyer(c, map[string]string{})
	graph := newReferenceGraph(c, map[string]bool{dir: true})
	var declared []types.Object
	var mains []string
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if path.Dir(name) != dir || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		info := c.typeInfoOfFile(name)
		for _, decl := range c.files[name].Decls {
			for _, obj := range declaredObjects(decl, info) {
				declared = append(declared, obj)
				if _, isFunc := obj.(*types.Func); isFunc && obj.Name() == "TestMain" && receiverTypeName(obj) == nil {
					mains = append(mains, k.key(obj))
				}
			}
		}
	}
	reached := graph.reached(mains...)
	return slices.DeleteFunc(declared, func(obj types.Object) bool { return !reached[k.key(obj)] })
}

// mainReadLines are the lines of a move between two directories that each have a TestMain, when what the two take from
// where they run differs, or when they ask for what their package decides: its directory, its name or its test
// binary's, and its unexported names. A directory's own TestMain, added or missing at one side, is check 1's.
func (mp *moveProof) mainReadLines(mv testMove) []string {
	b, a := mainReadsOf(mp.bc, mv.from, mp.before.tracked), mainReadsOf(mp.ac, mv.to, mp.after.tracked)
	if len(b.builds) == 0 || len(a.builds) == 0 {
		return nil
	}
	at := fmt.Sprintf("harness %s -> %s: testmain ", mv.from, mv.to)
	var differ []string
	for _, read := range []struct {
		how  string
		b, a []string
	}{{"reads", b.paths, a.paths}, {"is built under", b.builds, a.builds},
		{"uses the constants", b.constants, a.constants}} {
		if !slices.Equal(read.b, read.a) {
			differ = append(differ, fmt.Sprintf("%s%s %s before and %s after", at, read.how, listSource(read.b),
				listSource(read.a)))
		}
	}
	for _, use := range b.uses {
		differ = append(differ, at+use+", whose result depends on the package's directory")
	}
	return append(differ, mp.mainNameLines(mv)...)
}

// mainNameLines are the reads of names in from's TestMain and in what it reaches: of the test binary's or the package's
// (nameRefusals), which the TestMain of to reads as another, and of unexported ones, which are others in to's package.
// The harness compare proves the two TestMains equal, so to's reads are the same. An interface of either package may
// ask for an unexported method of a type that its own TestMain reaches.
func (mp *moveProof) mainNameLines(mv testMove) []string {
	at := fmt.Sprintf("harness %s -> %s:", mv.from, mv.to)
	var lines []string
	for _, obj := range mainDeclarations(mp.bc, mv.from) {
		node := declNodeOf(mp.bc, obj)
		info := mp.bc.typeInfoOfFile(mp.bc.fset.Position(node.Pos()).Filename)
		lines = slices.Concat(lines, nameRefusals(mp.bc, movedPair{at: at, path: "testmain"}, node, info),
			labelled(at+" testmain ", unexportedNameUses(mp.bc, node)))
	}
	for _, end := range []struct {
		c   *typeCheckedSide
		s   side
		dir string
	}{{mp.bc, mp.before, mv.from}, {mp.ac, mp.after, mv.to}} {
		for _, obj := range mainDeclarations(end.c, end.dir) {
			if isTypeName(obj) {
				place := testObject{dir: end.dir, pkg: obj.Pkg().Name(), name: obj.Name()}
				lines = append(lines, labelled(at+" testmain's "+obj.Name()+" ", askedMethods(end.c, obj, place, end.s))...)
			}
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}
