package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"slices"
	"strings"
)

// compareTestMoves is K5 for every Go moves entry: the declarations resolved at both sides, the closure map, the moved
// and copied declarations compared pairwise under it, the qualifiers, the harness, the row kinds and the path literals.
// A move the resolution refuses, or whose after side lacks a moved declaration, stops there; any other is proven
// whole (proveTestMoves).
func compareTestMoves(bc, ac *typeCheckedSide, before, after side, m *renameMap) (
	ex exemptions, printed, differ, refused []string) {
	for i, mv := range m.moves {
		refused = append(refused, moveResolutionRefusals(bc, i, mv)...)
	}
	if len(refused) > 0 {
		return exemptions{}, nil, nil, refused
	}
	for i, mv := range m.moves {
		d, r := moveAfterSideLines(ac, i, mv)
		differ, refused = append(differ, d...), slices.Concat(refused, r, moveBuildRefusals(bc, ac, after, i, mv))
	}
	if len(refused) == 0 && len(differ) == 0 {
		refused = slices.Concat(typeMethodRefusals(bc, ac, before, after, m),
			unexportedNameRefusals(bc, ac, before, after, m))
	}
	if len(refused) == 0 && len(differ) == 0 {
		ex, printed, differ, refused = proveTestMoves(bc, ac, before, after, m)
	}
	return ex, printed, differ, refused
}

// moveResolutionRefusals resolves a move's decls and its copies' from at the before side c: each names a top-level
// object of a test file of the move's from, or a method of one, never TestMain or an init function (harness), a type
// listed with every method declared on it, and a var or const spec's names listed together.
func moveResolutionRefusals(c *typeCheckedSide, i int, mv testMove) []string {
	var refused []string
	resolve := func(paths []string, at func(j int) string) {
		listed := map[testObject]bool{}
		for _, p := range paths {
			if o, ok := parseTestObject(p); ok {
				listed[o] = true
			}
		}
		for j, p := range paths {
			if msg := resolveTestObjectRefusal(c, mv.from, p, listed); msg != "" {
				refused = append(refused, at(j)+" "+msg)
			}
		}
	}
	resolve(mv.decls, func(j int) string { return fmt.Sprintf("moves[%d]: decls[%d]:", i, j) })
	froms := make([]string, len(mv.copies))
	for j, cp := range mv.copies {
		froms[j] = cp.from
	}
	resolve(froms, func(j int) string { return fmt.Sprintf("moves[%d]: copies[%d]: from", i, j) })
	return refused
}

// resolveTestObjectRefusal is one path's resolution (moveResolutionRefusals); "" when it resolves. A path the loader
// would refuse is left to it.
func resolveTestObjectRefusal(c *typeCheckedSide, from, p string, listed map[testObject]bool) string {
	o, ok := parseTestObject(p)
	if !ok {
		return ""
	}
	if o.member == "" && (o.name == "TestMain" || o.name == "init") {
		return o.name + " is harness; a move does not move it"
	}
	obj := lookupTestObject(c, o)
	if obj == nil {
		return fmt.Sprintf("%s has no object %s", from, p)
	}
	if file := c.fset.Position(obj.Pos()).Filename; !strings.HasSuffix(file, "_test.go") {
		return fmt.Sprintf("%s is declared in %s, not a test file", p, file)
	}
	return unlistedPartRefusal(c, obj, o, listed)
}

// unlistedPartRefusal refuses an object listed without a part that moves with it: a method declared on a type, or
// another name of its var or const spec; "" when every part is listed.
func unlistedPartRefusal(c *typeCheckedSide, obj types.Object, o testObject, listed map[testObject]bool) string {
	if tn, isType := obj.(*types.TypeName); isType && o.member == "" {
		if missing := unlistedMethods(tn, o, listed); len(missing) > 0 {
			return fmt.Sprintf("%s moves without its method %s", o.name, missing[0])
		}
	}
	if other := unlistedSpecName(c, obj, o, listed); other != "" {
		return fmt.Sprintf("%s shares its declaration with %s; move both", o.name, other)
	}
	return ""
}

// lookupTestObject is the object o names in a unit of its directory whose package name is o's: a package-level
// object, or the method member of one; nil when no unit declares it.
func lookupTestObject(c *typeCheckedSide, o testObject) types.Object {
	for _, cu := range c.units {
		if len(cu.unit.files) == 0 || path.Dir(cu.unit.files[0]) != o.dir || cu.pkg.Name() != o.pkg {
			continue
		}
		obj := cu.pkg.Scope().Lookup(o.name)
		if obj == nil {
			continue
		}
		if o.member == "" {
			return obj
		}
		if method, _, _ := types.LookupFieldOrMethod(obj.Type(), true, cu.pkg, o.member); method != nil {
			if _, isFunc := method.(*types.Func); isFunc {
				return method
			}
		}
	}
	return nil
}

// unlistedMethods are the methods declared on the type tn that listed does not hold, sorted.
func unlistedMethods(tn *types.TypeName, o testObject, listed map[testObject]bool) []string {
	named, ok := tn.Type().(*types.Named)
	if !ok {
		return nil
	}
	var missing []string
	for k := range named.NumMethods() {
		name := named.Method(k).Name()
		if !listed[testObject{dir: o.dir, pkg: o.pkg, name: o.name, member: name}] {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	return missing
}

// unlistedSpecName is the first other name of the var or const spec declaring obj that listed does not hold; "" for
// any other object.
func unlistedSpecName(c *typeCheckedSide, obj types.Object, o testObject, listed map[testObject]bool) string {
	vs := valueSpecDeclaring(c, obj)
	if vs == nil {
		return ""
	}
	for _, n := range vs.Names {
		if n.Pos() != obj.Pos() && n.Name != "_" && !listed[testObject{dir: o.dir, pkg: o.pkg, name: n.Name}] {
			return n.Name
		}
	}
	return ""
}

// valueSpecDeclaring is the package-level var or const spec of c that declares obj; nil for any other object.
func valueSpecDeclaring(c *typeCheckedSide, obj types.Object) *ast.ValueSpec {
	file := c.files[c.fset.Position(obj.Pos()).Filename]
	if file == nil {
		return nil
	}
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			if vs, isValue := spec.(*ast.ValueSpec); isValue &&
				slices.ContainsFunc(vs.Names, func(n *ast.Ident) bool { return n.Pos() == obj.Pos() }) {
				return vs
			}
		}
	}
	return nil
}

// moveAfterSideLines resolves move i at the after side c: each moved declaration declared in exactly one package of
// the move's to and no longer at its before place, and each copy's to declared in a test file of to.
func moveAfterSideLines(c *typeCheckedSide, i int, mv testMove) (differ, refused []string) {
	for j, d := range mv.decls {
		o, ok := parseTestObject(d)
		if !ok {
			continue
		}
		switch pkgs := packagesDeclaring(c, mv.to, o); {
		case len(pkgs) == 0:
			differ = append(differ, fmt.Sprintf("moves[%d]: %s is not declared in %s after the move", i, d, mv.to))
		case len(pkgs) > 1:
			refused = append(refused, fmt.Sprintf("moves[%d]: decls[%d]: %s is declared in both %s and %s of %s", i, j,
				o.name, pkgs[0], pkgs[1], mv.to))
		}
		if lookupTestObject(c, o) != nil {
			differ = append(differ, fmt.Sprintf("moves[%d]: %s is still declared at %s after the move (a duplicate of "+
				"the test or helper)", i, d, mv.from))
		}
	}
	for j, cp := range mv.copies {
		o, ok := parseTestObject(cp.to)
		if obj := lookupTestObject(c, o); ok && (obj == nil ||
			!strings.HasSuffix(c.fset.Position(obj.Pos()).Filename, "_test.go")) {
			differ = append(differ, fmt.Sprintf("moves[%d]: copies[%d]: %s is not declared after the move", i, j, cp.to))
		}
	}
	return differ, refused
}

// packagesDeclaring are the package names of directory dir's units at the side c whose scope declares o's name (and
// member) under any package name, sorted.
func packagesDeclaring(c *typeCheckedSide, dir string, o testObject) []string {
	var pkgs []string
	for _, cu := range c.units {
		if len(cu.unit.files) == 0 || path.Dir(cu.unit.files[0]) != dir || slices.Contains(pkgs, cu.pkg.Name()) {
			continue
		}
		if lookupTestObject(c, testObject{dir: dir, pkg: cu.pkg.Name(), name: o.name, member: o.member}) != nil {
			pkgs = append(pkgs, cu.pkg.Name())
		}
	}
	slices.Sort(pkgs)
	return pkgs
}
