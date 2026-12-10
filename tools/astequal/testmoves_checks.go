package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"strings"
)

// copyUseRefusal refuses a copy whose from has no use left at the after side in its directory's test files: such a
// declaration moves (decls) instead.
func copyUseRefusal(ac *typeCheckedSide, p movedPair) string {
	from := mustTestObject(p.path)
	obj := lookupTestObject(ac, from)
	if obj != nil && hasUseOutside(ac, from.dir, obj) {
		return ""
	}
	return fmt.Sprintf("%s %s has no use left in %s; move it (decls) instead of copying it", p.at, p.path, from.dir)
}

// hasUseOutside reports whether a test file of dir at the side c uses obj outside obj's own declaration.
func hasUseOutside(c *typeCheckedSide, dir string, obj types.Object) bool {
	own := declNodeOf(c, obj)
	for name, file := range c.files {
		if path.Dir(name) != dir || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		info := c.typeInfoOfFile(name)
		used := false
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			used = used || ok && info.Uses[id] == obj && (own == nil || !within(id.Pos(), []ast.Node{own}))
			return !used
		})
		if used {
			return true
		}
	}
	return false
}

// existingCopyDiffer judges each copy whose to the before side already declares (a copy an earlier move made): the
// commit leaves it unchanged, so a copy cannot re-sync a helper the destination's earlier tests already use.
func (mp *moveProof) existingCopyDiffer() []string {
	var differ []string
	for _, p := range mp.pairs {
		if !p.copied || p.after == nil {
			continue
		}
		held := lookupTestObject(mp.bc, mustTestObject(p.afterPath))
		if held == nil {
			continue
		}
		if unqualifiedText(mp.bc, declNodeOf(mp.bc, held), nil) != unqualifiedText(mp.ac, declNodeOf(mp.ac, p.after),
			nil) {
			differ = append(differ, fmt.Sprintf("%s %s changes in a move commit; a body change first", p.at,
				p.afterPath))
		}
	}
	return differ
}

// buildDiffer judges each moved declaration's and copy's build context: its file's //go:build constraint and the
// GOOS and GOARCH suffixes of its file name, equal at both sides, so no copy or move is type-checked under one build
// context only.
func (mp *moveProof) buildDiffer() []string {
	var differ []string
	for _, p := range mp.pairs {
		if p.before == nil || p.after == nil {
			continue
		}
		if b, a := buildOf(mp.bc, p.before), buildOf(mp.ac, p.after); b != a {
			differ = append(differ, fmt.Sprintf("harness %s: build: before %s; after %s", p.path, b, a))
		}
	}
	return differ
}

// buildOf is the build context of the file declaring obj at the side c: its //go:build constraint ("none" without
// one), then its file name's GOOS and GOARCH suffixes.
func buildOf(c *typeCheckedSide, obj types.Object) string {
	name := c.fset.Position(obj.Pos()).Filename
	build, _ := fileDirectives(c.files[name])
	stem := strings.TrimSuffix(strings.TrimSuffix(path.Base(name), ".go"), "_test")
	return strings.Join(append([]string{cmp.Or(build, "none")}, platform(stem)...), " ")
}

// embedRefusal refuses a moved or copied declaration whose file holds a //go:embed directive: the embedded files
// belong to the from directory, and a move cannot carry them.
func embedRefusal(c *typeCheckedSide, p movedPair) string {
	if p.before == nil {
		return ""
	}
	name := c.fset.Position(p.before.Pos()).Filename
	for _, group := range c.files[name].Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:embed ") {
				return fmt.Sprintf("%s %s embeds files; a move cannot carry them", p.at, name)
			}
		}
	}
	return ""
}
