package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"maps"
	"path"
	"slices"
	"strings"
)

// go test runs a fuzz target on every file of testdata/fuzz/<Target>/ in the target's package directory, its seed
// corpus. The target finds the corpus by its own name and directory, so one that moves or takes another name without
// its corpus runs fewer inputs, though its declaration is equal. The proof pairs the two: each target the map moves,
// copies or renames has after the commit, at its new place, the seeds it had before, file by file and byte by byte.

// corpusPlace is where go test looks for the seed corpus of a fuzz target: its package directory and its name.
type corpusPlace struct{ dir, target string }

// path is the directory of the place's seeds.
func (p corpusPlace) path() string { return path.Join(p.dir, "testdata/fuzz", p.target) }

// String names the target in a message.
func (p corpusPlace) String() string { return "fuzz target " + p.target + " of " + p.dir }

// corpusMove is a fuzz target of the before side and a place it has after the commit: its own when the map leaves it.
type corpusMove struct{ from, to corpusPlace }

// pairCorpora judges the seed corpora of the fuzz targets the map gives another place, and returns the two sides with
// those corpora's files out of their changed paths: they are judged here and by no other rule. Every target at a place
// one of them leaves or comes to must keep its seeds, and no seed may stay where no target reads it.
func pairCorpora(before, after side, m *renameMap) (b, a side, refused []string) {
	moves := corpusMoves(before, m)
	touched, held := map[corpusPlace]bool{}, map[corpusPlace]bool{}
	for _, cm := range moves {
		held[cm.to] = true
		if cm.from != cm.to {
			touched[cm.from], touched[cm.to] = true, true
		}
	}
	for _, cm := range moves {
		if touched[cm.to] {
			refused = append(refused, cm.refusals(before, after)...)
		}
	}
	places := slices.SortedFunc(maps.Keys(touched), func(p, q corpusPlace) int {
		return cmp.Or(cmp.Compare(p.dir, q.dir), cmp.Compare(p.target, q.target))
	})
	for _, p := range places {
		refused = append(refused, p.linkRefusals(before, after)...)
		if !held[p] {
			for _, seed := range pathsBelow(after.tracked, p.path()) {
				refused = append(refused, seed+" is the seed corpus of no fuzz target after the commit")
			}
		}
	}
	refused = append(refused, corpusReadRefusals(before, after, places)...)
	judged := func(name string) bool {
		return slices.ContainsFunc(places, func(p corpusPlace) bool { return strings.HasPrefix(name, p.path()+"/") })
	}
	before.changed = slices.DeleteFunc(slices.Clone(before.changed), judged)
	after.changed = slices.DeleteFunc(slices.Clone(after.changed), judged)
	return before, after, refused
}

// corpusMoves are the fuzz targets of the before side's test files, each with every place it has after the commit, by
// file and source order. A file that does not parse is compiled by no unit and declares none.
func corpusMoves(before side, m *renameMap) []corpusMove {
	var moves []corpusMove
	for _, name := range slices.Sorted(maps.Keys(before.files)) {
		if !strings.HasSuffix(name, "_test.go") || !bytes.Contains(before.files[name], []byte("Fuzz")) {
			continue
		}
		f, _, err := parse(name, before.files[name])
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || testNamePrefix(fn.Name.Name) != "Fuzz" {
				continue
			}
			o := testObject{dir: path.Dir(name), pkg: f.Name.Name, name: fn.Name.Name}
			for _, to := range corpusPlacesAfter(o, name, before.module, m) {
				moves = append(moves, corpusMove{from: corpusPlace{o.dir, o.name}, to: to})
			}
		}
	}
	return moves
}

// corpusPlacesAfter are the places the fuzz target o, declared in file, has after the commit: the one the map's files,
// packages, go and moves entries give it, then its copies'.
func corpusPlacesAfter(o testObject, file, module string, m *renameMap) []corpusPlace {
	isTarget := func(p string) bool {
		named, ok := parseTestObject(p)
		return ok && named == o
	}
	to, copies := corpusPlace{path.Dir(movedPath(file, m)), o.name}, []corpusPlace(nil)
	for _, g := range m.goNames {
		if g.object == o.name && g.pkg == o.importPath(module) {
			to.target = g.to
		}
	}
	for _, mv := range m.moves {
		if slices.ContainsFunc(mv.decls, isTarget) {
			to.dir = mv.to
		}
		for _, cp := range mv.copies {
			if isTarget(cp.from) {
				c := mustTestObject(cp.to)
				copies = append(copies, corpusPlace{c.dir, c.name})
			}
		}
	}
	return append([]corpusPlace{to}, copies...)
}

// importPath is the import path of the object's package as go list names it.
func (o testObject) importPath(module string) string {
	importPath := path.Join(module, o.dir)
	if strings.HasSuffix(o.pkg, "_test") {
		importPath += "_test"
	}
	return importPath
}

// refusals refuse each file by which the target's seeds after the commit are not those it had before.
func (cm corpusMove) refusals(before, after side) []string {
	from, to := cm.from.path(), cm.to.path()
	seeds := map[string]bool{} // by their paths in the corpus directory, each with its leading slash
	for dir, tracked := range map[string]map[string]bool{from: before.tracked, to: after.tracked} {
		for _, name := range pathsBelow(tracked, dir) {
			seeds[strings.TrimPrefix(name, dir)] = true
		}
	}
	var refused []string
	for _, seed := range slices.Sorted(maps.Keys(seeds)) {
		was, is := from+seed, to+seed
		switch {
		case !after.tracked[is]:
			refused = append(refused, fmt.Sprintf("%s goes without its seed %s: %s is not there after the commit", cm.from,
				was, is))
		case !before.tracked[was]:
			refused = append(refused, fmt.Sprintf("%s is no seed of %s before the commit", is, cm.from))
		case !sameSeed(before, after, was, is):
			refused = append(refused, fmt.Sprintf("%s is not the bytes of %s, a seed of %s", is, was, cm.from))
		}
	}
	return refused
}

// sameSeed reports that the seed was holds at the before side the bytes is holds at the after side. A path the commit
// leaves alone does; a link, whose bytes are not loaded, is the same nowhere else.
func sameSeed(before, after side, was, is string) bool {
	if was == is && !slices.Contains(before.changed, was) && !slices.Contains(after.changed, is) {
		return true
	}
	b, inBefore := before.files[was]
	a, inAfter := after.files[is]
	return inBefore && inAfter && bytes.Equal(b, a)
}

// linkRefusals refuse a place whose directory, or one above it in the package, is itself a tracked path at a side: a
// link, whose seeds lie elsewhere and are not read here.
func (p corpusPlace) linkRefusals(before, after side) []string {
	var refused []string
	for dir := p.path(); dir != p.dir && dir != "."; dir = path.Dir(dir) {
		if before.tracked[dir] || after.tracked[dir] {
			refused = append(refused, fmt.Sprintf("%s is no directory; the seed corpus of %s cannot be read there", dir, p))
		}
	}
	return refused
}
