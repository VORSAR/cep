package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// entryHelperSet is check 1's helpers of one directory at one side: the canonical text and the source of each
// test-file declaration its roots reach, and the first start-up effect of each variable compared for one, by
// package-relative key.
type entryHelperSet struct {
	texts, sources, effects map[string]string
}

// entryHelpers are check 1's helpers of dir at the rewritten side r, moved being the symbolic keys of that side's
// moved and copied declarations. The roots are TestMain, the init functions, the test-file functions a blank or flag
// variable's initialiser calls, and each named variable that the moved code reaches or whose start-up has an effect
// (startupJudge), with the test-file functions its initialiser calls. A named variable that no moved code reaches and
// whose start-up has no effect is left out: the moved tests cannot observe it, so the binary they leave or join may
// build it or not. A flag variable is a root as harnessRoots makes it one; check 2 judges its flag.
func entryHelpers(r *rewrittenSide, dir string, moved []string) entryHelperSet {
	c, only := r.side, map[string]bool{dir: true}
	k := newSymbolicKeyer(c, map[string]string{})
	reach := newReferenceGraph(c, only).reached(moved...)
	set := entryHelperSet{effects: map[string]string{}}
	rr := rootReader{c: c, k: k, j: newStartupJudge(c), reach: reach, effects: set.effects}
	var keys []string
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if !strings.HasSuffix(name, "_test.go") || path.Dir(name) != dir {
			continue
		}
		info := c.typeInfoOfFile(name)
		pkgPath := strings.TrimSuffix(unitPathOf(c, name), "_test")
		for _, decl := range c.files[name].Decls {
			gd, isGen := decl.(*ast.GenDecl)
			if !isGen || gd.Tok != token.VAR {
				for _, root := range declHarnessRoots(c, k, info, decl) {
					keys = append(keys, root.key)
				}
				continue
			}
			for _, spec := range gd.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					keys = append(keys, rr.specRoots(info, vs, pkgPath)...)
				}
			}
		}
	}
	set.texts, set.sources = helpersReached(r, dir, keys)
	return set
}

// rootReader reads check 1's roots of one directory at one side: the side, its keyer and start-up judge, what the
// moved code reaches, and the first effect of each variable compared for one, by package-relative key.
type rootReader struct {
	c       *typeCheckedSide
	k       *symbolicKeyer
	j       *startupJudge
	reach   map[string]bool
	effects map[string]string
}

// specRoots are one value spec's check 1 roots (entryHelpers).
func (rr rootReader) specRoots(info *types.Info, vs *ast.ValueSpec, pkgPath string) []string {
	c, k, j, reach := rr.c, rr.k, rr.j, rr.reach
	var keys []string
	for _, root := range specHarnessRoots(c, k, info, vs) {
		keys = append(keys, root.key)
	}
	if !isNamedBuilder(vs, info) {
		return keys
	}
	var names []string
	for _, n := range vs.Names {
		if obj := info.Defs[n]; obj != nil {
			names = append(names, k.key(obj))
		}
	}
	st := j.exprs(info, vs.Values...)
	switch reached := slices.ContainsFunc(names, func(key string) bool { return reach[key] }); {
	case !st.effectFree():
		for _, key := range names {
			rr.effects[packageRelative(key, pkgPath)] = st.effects[0]
		}
		return slices.Concat(keys, names)
	case !reached:
		return nil
	}
	return keys
}

// isNamedBuilder reports a value spec check 1 judges by its start-up: initialised, every name named, and no value a
// flag call (a blank variable is harness, and a flag variable check 2's).
func isNamedBuilder(vs *ast.ValueSpec, info *types.Info) bool {
	return len(vs.Values) > 0 && !slices.ContainsFunc(vs.Names, func(n *ast.Ident) bool { return n.Name == "_" }) &&
		!slices.ContainsFunc(vs.Values, func(v ast.Expr) bool { return isFlagCall(v, info) })
}
