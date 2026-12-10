package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// qualifierUse is one referenced package's qualifiers in a move's code at one side: the package and the set of
// spellings that name its objects there ("" for unqualified).
type qualifierUse struct {
	pkg     *types.Package
	written map[string]bool
}

// qualifierRefusals judge move i's qualifiers: each package whose qualifier set differs between the moved and copied
// code's two sides is listed under its name with the after qualifier, and each listed name changes a qualifier of
// exactly one package.
func (mp *moveProof) qualifierRefusals(i int, mv testMove) []string {
	before, after := mp.qualifiersOf(i)
	changed := map[string][]string{} // a changed package's name → its paths
	var refused []string
	for _, path := range slices.Sorted(maps.Keys(before)) {
		b, a := before[path], after[path]
		if a == nil || maps.Equal(b.written, a.written) {
			continue
		}
		name := b.pkg.Name()
		changed[name] = append(changed[name], path)
		if q, listed := mv.qualifiers[name]; !listed || q != firstQualifier(a.written) {
			refused = append(refused, fmt.Sprintf("moves[%d]: qualifiers: %s is written %s before and %s after; "+
				"list it", i, name, spelledQualifier(firstQualifier(b.written)), spelledQualifier(firstQualifier(a.written))))
		}
	}
	return append(refused, listedQualifierRefusals(i, mv, changed)...)
}

// qualifiersOf are move i's qualifier uses at each side, by package path.
func (mp *moveProof) qualifiersOf(i int) (before, after map[string]*qualifierUse) {
	before, after = map[string]*qualifierUse{}, map[string]*qualifierUse{}
	for _, p := range mp.pairs {
		if strings.HasPrefix(p.at, fmt.Sprintf("moves[%d]:", i)) && p.before != nil && p.after != nil {
			collectQualifiers(mp.bc, declNodeOf(mp.bc, p.before), before)
			collectQualifiers(mp.ac, declNodeOf(mp.ac, p.after), after)
		}
	}
	return before, after
}

// listedQualifierRefusals refuse a listed name that changes no package's qualifier or names several changed ones.
func listedQualifierRefusals(i int, mv testMove, changed map[string][]string) []string {
	var refused []string
	for _, name := range slices.Sorted(maps.Keys(mv.qualifiers)) {
		switch n := len(changed[name]); {
		case n == 0:
			refused = append(refused, fmt.Sprintf("moves[%d]: qualifiers: %q changes no qualifier", i, name))
		case n > 1:
			refused = append(refused, fmt.Sprintf("moves[%d]: qualifiers: %q names %d packages", i, name, n))
		}
	}
	return refused
}

// firstQualifier is the first of a qualifier set in sorted order ("" for unqualified).
func firstQualifier(written map[string]bool) string { return slices.Sorted(maps.Keys(written))[0] }

// spelledQualifier is a qualifier as a refusal prints it, "unqualified" for "".
func spelledQualifier(q string) string {
	if q == "" {
		return "unqualified"
	}
	return q
}

// collectQualifiers records, by package path, how node names each package-level object of a production or
// non-module package: through an imported package name, or unqualified.
func collectQualifiers(c *typeCheckedSide, node ast.Node, uses map[string]*qualifierUse) {
	if node == nil {
		return
	}
	info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
	qualified := qualifiedIdents(info, node)
	ast.Inspect(node, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := info.Uses[id]
		if obj == nil || obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() ||
			strings.HasSuffix(c.fset.Position(obj.Pos()).Filename, "_test.go") {
			return true
		}
		use := uses[obj.Pkg().Path()]
		if use == nil {
			use = &qualifierUse{pkg: obj.Pkg(), written: map[string]bool{}}
			uses[obj.Pkg().Path()] = use
		}
		use.written[qualified[id]] = true
		return true
	})
}

// qualifiedIdents maps each selector's object identifier whose operand is an imported package name to that name.
func qualifiedIdents(info *types.Info, node ast.Node) map[*ast.Ident]string {
	qualified := map[*ast.Ident]string{}
	ast.Inspect(node, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, isIdent := sel.X.(*ast.Ident); isIdent {
			if pn, isPkg := info.Uses[x].(*types.PkgName); isPkg {
				qualified[sel.Sel] = pn.Name()
			}
		}
		return true
	})
	return qualified
}
