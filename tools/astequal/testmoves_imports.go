package main

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// importRefusals judge the packages the test binaries of each move's directories link. A package a move adds to a
// binary or removes from it runs its start-up there or no longer does, and one it reorders runs it on the other side
// of another package's, which the binary's tests may observe: a binary that exists at both sides is refused when a
// package it links at one side only has start-up work (importChangeRefusals), or one of another order does
// (initOrderRefusals). A binary the move creates or empties has no staying test to observe it. A moved test leaves
// its source's binary for its destination's, so the same holds between those two (movedBinaryRefusals), also when the
// destination's binary is new or the source's disappears.
func (mp *moveProof) importRefusals() []string {
	dirs := map[string]bool{}
	for _, mv := range mp.m.moves {
		dirs[mv.from], dirs[mv.to] = true, true
	}
	var refused []string
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		before, after := binaryImports(mp.before, mp.bc, dir), binaryImports(mp.after, mp.ac, dir)
		if before != nil && after != nil {
			refused = append(refused, mp.importChangeRefusals(dir, before, after)...)
			refused = append(refused, mp.initOrderRefusals("order "+dir+":", dir, dir, func(pkg string) bool {
				return before[pkg]
			})...)
		}
	}
	for i, mv := range mp.m.moves {
		if mv.from != mv.to {
			refused = append(refused, mp.movedBinaryRefusals(i, mv)...)
		}
	}
	return refused
}

// movedBinaryRefusals refuse each library package (one outside the module) with start-up work that the test binary
// of move mv's source at the before side and that of its destination at the after side do not both link: the moved
// tests ran beside its start-up before and do not after, or the reverse. Module packages are left to the start-up
// judging of module code. A side where the directory has no test binary links nothing.
func (mp *moveProof) movedBinaryRefusals(i int, mv testMove) []string {
	before, after := binaryImports(mp.before, mp.bc, mv.from), binaryImports(mp.after, mp.ac, mv.to)
	library := func(pkg string) bool {
		return !isInModule(pkg, mp.before.module) && !isInModule(pkg, mp.after.module)
	}
	linked := map[string]bool{}
	maps.Copy(linked, before)
	maps.Copy(linked, after)
	var refused []string
	for _, pkg := range slices.Sorted(maps.Keys(linked)) {
		if before[pkg] == after[pkg] || !library(pkg) {
			continue
		}
		c, verb := mp.ac, "now links"
		if before[pkg] {
			c, verb = mp.bc, "no longer links"
		}
		if work := startupWork(sideOf(c, mp), c, pkg); work != "" {
			refused = append(refused, fmt.Sprintf("moves[%d]: the moved tests' test binary %s %s (%s's binary before, "+
				"%s's after), whose start-up %s; a moved test's binary must link the same packages with start-up work "+
				"before and after", i, verb, pkg, mv.from, mv.to, work))
		}
	}
	at := fmt.Sprintf("moves[%d]: the moved tests leave %s's binary for %s's:", i, mv.from, mv.to)
	return append(refused, mp.initOrderRefusals(at, mv.from, mv.to, library)...)
}

// initOrderRefusals refuse each package judged names that has start-up work and that the test binary of fromDir at
// the before side and the one of toDir at the after side initialise on different sides of a package both hold: that
// package's start-up, or its own, then sees what the other's has or has not done yet. Two packages keep their order
// unless what one of them imports changes, which a move does only to a package its in-package test files compile
// into and to those that import it. In one directory's binary a package is compared with every other, the packages
// under test among them; in two directories' only with those judged names, as a module package's place there depends
// on whether the binary tests it.
func (mp *moveProof) initOrderRefusals(at, fromDir, toDir string, judged func(pkg string) bool) []string {
	before, errBefore := binaryInitOrder(mp.before, fromDir)
	after, errAfter := binaryInitOrder(mp.after, toDir)
	if err := errors.Join(errBefore, errAfter); err != nil {
		return []string{fmt.Sprintf("%s the order its packages initialise in is not read: %v", at, err)}
	}
	compared := func(pkg string) bool { return fromDir == toDir || judged(pkg) }
	before = slices.DeleteFunc(before, func(pkg string) bool { return !slices.Contains(after, pkg) || !compared(pkg) })
	after = slices.DeleteFunc(after, func(pkg string) bool { return !slices.Contains(before, pkg) })
	var refused []string
	for _, pkg := range after {
		other, now, was := crossed(before, after, pkg)
		if other == "" || !judged(pkg) {
			continue
		}
		if work := cmp.Or(startupWork(mp.before, mp.bc, pkg), startupWork(mp.after, mp.ac, pkg)); work != "" {
			refused = append(refused, fmt.Sprintf("%s the test binary now initialises %s, whose start-up %s, %s %s, not "+
				"%s it; a move may change the order a test binary initialises its packages in only when none it "+
				"reorders has start-up work", at, pkg, work, now, other, was))
		}
	}
	return refused
}

// crossed is the first package of after, a reordering of before, that pkg initialises on the other side of, with the
// side pkg is now on and the one it was on; "" when pkg keeps its place beside every other.
func crossed(before, after []string, pkg string) (other, now, was string) {
	wasAt, nowAt := slices.Index(before, pkg), slices.Index(after, pkg)
	for i, other := range after {
		switch wasBefore := wasAt < slices.Index(before, other); {
		case i > nowAt && !wasBefore:
			return other, "before", "after"
		case i < nowAt && wasBefore:
			return other, "after", "before"
		}
	}
	return "", "", ""
}

// binaryInitOrder is the order in which dir's test binary at the side s initialises its packages
// (listedImporter.initOrder); nil for a side built without go list, which has no archives to read it from, and for a
// directory with no test binary.
func binaryInitOrder(s side, dir string) ([]string, error) {
	listed, ok := s.external.(*listedImporter)
	if !ok || s.binaryDeps[dir] == nil {
		return nil, nil
	}
	return listed.initOrder(packagePath(s, dir))
}

// packagePath is the import path of the module directory dir's package.
func packagePath(s side, dir string) string {
	if dir == "." {
		return s.module
	}
	return s.module + "/" + dir
}

// importChangeRefusals refuse each package dir's test binary imports at one side only, before or after, whose
// start-up has work at that side.
func (mp *moveProof) importChangeRefusals(dir string, before, after map[string]bool) []string {
	var refused []string
	changed := slices.Concat(slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after)))
	for _, pkg := range slices.Compact(slices.Sorted(slices.Values(changed))) {
		c, verb := mp.ac, "now imports"
		switch {
		case before[pkg] && after[pkg]:
			continue
		case before[pkg]:
			c, verb = mp.bc, "no longer imports"
		}
		if work := startupWork(sideOf(c, mp), c, pkg); work != "" {
			refused = append(refused, fmt.Sprintf("imports %s: the test binary %s %s, whose start-up %s; a move may "+
				"change the packages a test binary imports only when none it adds or removes has start-up work", dir,
				verb, pkg, work))
		}
	}
	return refused
}

// binaryImports are the import paths of the packages dir's test binary at the side s links, its own packages left
// out; nil when dir has no test file at s. They are the go command's list (side.binaryDeps), which holds what the
// test main links (testing and every package it imports); a side built without go list falls back to the packages
// the type-checked units c of dir import, directly or not (typedImports).
func binaryImports(s side, c *typeCheckedSide, dir string) map[string]bool {
	if s.binaryDeps == nil {
		return typedImports(c, dir)
	}
	deps, ok := s.binaryDeps[dir]
	if !ok {
		return nil
	}
	pkg := packagePath(s, dir)
	out := maps.Clone(deps)
	delete(out, pkg)
	delete(out, pkg+"_test")
	return out
}

// typedImports are the import paths of the packages the type-checked units c of dir import, directly or not, its own
// packages left out; nil when dir has no test file at c. A package loaded from export data lists only some of what
// it imports, so the go command's list is the exact one.
func typedImports(c *typeCheckedSide, dir string) map[string]bool {
	own, hasTest := map[string]bool{}, false
	seen := map[string]bool{}
	var visit func(p *types.Package)
	visit = func(p *types.Package) {
		for _, im := range p.Imports() {
			if !seen[im.Path()] {
				seen[im.Path()] = true
				visit(im)
			}
		}
	}
	for _, cu := range binaryUnits(c) {
		if path.Dir(cu.unit.files[0]) == dir {
			own[cu.unit.path] = true
			hasTest = hasTest || slices.ContainsFunc(cu.unit.files, func(f string) bool {
				return strings.HasSuffix(f, "_test.go")
			})
			visit(cu.pkg)
		}
	}
	if !hasTest {
		return nil
	}
	maps.DeleteFunc(seen, func(p string, _ bool) bool { return own[p] })
	return seen
}

// sideOf is the side of the move proof mp that c type-checks.
func sideOf(c *typeCheckedSide, mp *moveProof) side {
	if c == mp.bc {
		return mp.before
	}
	return mp.after
}

// startupWork names what the package pkgPath does when a binary starts beyond computing its variables
// (packageWork), read from its source: a module package's from the side c, another's from the files go list names
// (side.sources). A package whose source cannot be read or type-checked has start-up work the tool cannot read, as
// has one with files only a build with cgo compiles, which the side does not hold.
func startupWork(s side, c *typeCheckedSide, pkgPath string) string {
	if listed, ok := s.external.(*listedImporter); ok {
		if files := listed.cgoFiles(pkgPath); len(files) > 0 {
			return "is not read: cgo (" + strings.Join(files, ", ") + ")"
		}
	}
	if units := c.unitsOf(pkgPath); len(units) > 0 {
		return packageWork(c, units[0])
	}
	if pc := sourceSide(s, c.fset, pkgPath); pc != nil {
		return packageWork(pc, pc.units[0])
	}
	return "is not read: the tool cannot read the package's source"
}

// packageWork names the start-up work of the unit cu of c: an init function, or a variable whose start-up has an
// effect (startupJudge, following every function c declares); "" for none.
func packageWork(c *typeCheckedSide, cu typeCheckedUnit) string {
	for _, name := range cu.unit.files {
		for _, decl := range c.files[name].Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "init" {
				return "runs an init function"
			}
		}
	}
	j := newStartupJudge(c)
	j.sourced = true
	for _, in := range cu.info.InitOrder {
		if s := j.exprs(cu.info, in.Rhs); !s.effectFree() {
			return fmt.Sprintf("sets %s with an effect (%s)", in.Lhs[0].Name(), s.effects[0])
		}
	}
	return ""
}

// sourceSide type-checks the package pkgPath from the files go list names for it (side.sources) into fset, its
// imports through s's export data, as a side of that one package; nil when it has none or a file does not parse or
// type-check.
func sourceSide(s side, fset *token.FileSet, pkgPath string) *typeCheckedSide {
	names := s.sources[pkgPath]
	if len(names) == 0 || s.external == nil {
		return nil
	}
	pc := &typeCheckedSide{fset: fset, files: map[string]*ast.File{}, clauses: map[types.Object]token.Pos{}}
	files := make([]*ast.File, 0, len(names))
	for _, name := range names {
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		pc.files[name] = f
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}, Scopes: map[ast.Node]*types.Scope{}}
	pkg, err := (&types.Config{Importer: s.external}).Check(pkgPath, fset, files, info)
	if err != nil {
		return nil
	}
	pc.units = []typeCheckedUnit{{unit: unit{path: pkgPath, variant: pkgPath, files: names}, pkg: pkg, info: info}}
	pc.recordClauses(info)
	return pc
}
