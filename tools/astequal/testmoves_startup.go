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
// test-file declaration its roots reach, by package-relative key.
type entryHelperSet struct {
	texts, sources map[string]string
}

// entryHelpers are check 1's helpers of dir at the rewritten side r, moved being the symbolic keys of that side's
// moved and copied declarations. The roots are TestMain, the test-file functions a blank or flag variable's initialiser
// calls, and each named variable the moved code reaches, with the test-file functions its initialiser calls. A named
// variable that no moved code reaches is left out: its start-up has no effect (startupRefusals), so the moved tests
// cannot observe whether the binary they leave or join builds it. A flag variable is a root as harnessRoots makes it
// one; check 2 judges its flag.
func entryHelpers(r *rewrittenSide, dir string, moved []string) entryHelperSet {
	c := r.side
	k := newSymbolicKeyer(c, map[string]string{})
	reach := newReferenceGraph(c, map[string]bool{dir: true}).reached(moved...)
	var keys []string
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if !strings.HasSuffix(name, "_test.go") || path.Dir(name) != dir {
			continue
		}
		info := c.typeInfoOfFile(name)
		for _, decl := range c.files[name].Decls {
			for _, root := range entryRoots(c, k, info, decl, reach) {
				keys = append(keys, root.key)
			}
		}
	}
	var set entryHelperSet
	set.texts, set.sources = helpersReached(r, dir, keys)
	return set
}

// entryRoots are one top-level declaration's check 1 roots: declHarnessRoots' without those of the variables no moved
// code reaches.
func entryRoots(c *typeCheckedSide, k *symbolicKeyer, info *types.Info, decl ast.Decl,
	reach map[string]bool) []harnessRoot {
	gd, isGen := decl.(*ast.GenDecl)
	if !isGen || gd.Tok != token.VAR {
		return declHarnessRoots(c, k, info, decl)
	}
	var roots []harnessRoot
	for _, spec := range gd.Specs {
		if vs, ok := spec.(*ast.ValueSpec); ok && !isUnreadBuilder(vs, info, k, reach) {
			roots = append(roots, specHarnessRoots(c, k, info, vs)...)
		}
	}
	return roots
}

// isUnreadBuilder reports a value spec that only computes values no moved code reaches: it has one, none of its names
// is blank and none of its values a flag call (the harness checks judge those).
func isUnreadBuilder(vs *ast.ValueSpec, info *types.Info, k *symbolicKeyer, reach map[string]bool) bool {
	return len(vs.Values) > 0 &&
		!slices.ContainsFunc(vs.Values, func(v ast.Expr) bool { return isFlagCall(v, info) }) &&
		!slices.ContainsFunc(vs.Names, func(n *ast.Ident) bool {
			obj := info.Defs[n]
			return n.Name == "_" || obj != nil && reach[k.key(obj)]
		})
}
