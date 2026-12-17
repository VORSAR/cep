package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// binaries are the two sides of a commit of kind kind, whose test binaries' start-ups are compared.
type binaries struct {
	kind          mapKind
	before, after side
}

// importRefusals judge the packages the test binaries of the directories holding a changed Go file link. A package a
// commit adds to a binary or removes from it runs its start-up there or no longer does, and one it reorders runs it on
// the other side of another package's, which the binary's tests may observe: a binary that exists at both sides is
// refused when a package it links at one side only has start-up work (importChangeRefusals), or one of another order
// does (initOrderRefusals). A binary the commit creates or empties has no staying test to observe it. A rename and a
// reshape need no such check: their compare holds the imports of every test package.
func (b binaries) importRefusals() []string {
	dirs := map[string]bool{}
	for _, name := range slices.Concat(b.before.changed, b.after.changed) {
		if strings.HasSuffix(name, ".go") {
			dirs[path.Dir(name)] = true
		}
	}
	var refused []string
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		before, after := binaryImports(b.before, dir), binaryImports(b.after, dir)
		if before != nil && after != nil {
			refused = append(refused, b.importChangeRefusals(dir, before, after)...)
			refused = append(refused, b.initOrderRefusals("order "+dir+":", dir, dir, func(pkg string) bool {
				return before[pkg]
			})...)
		}
	}
	return refused
}

// movedImportRefusals are movedBinaryRefusals of each move between two directories: a moved test leaves its source's
// binary for its destination's, so what importRefusals asks of one binary holds between those two, also when the
// destination's is new or the source's disappears.
func (b binaries) movedImportRefusals(moves []testMove) []string {
	var refused []string
	for i, mv := range moves {
		if mv.from != mv.to {
			refused = append(refused, b.movedBinaryRefusals(i, mv)...)
		}
	}
	return refused
}

// movedBinaryRefusals refuse each library package (one outside the module) with start-up work that the test binary
// of move mv's source at the before side and that of its destination at the after side do not both link: the moved
// tests ran beside its start-up before and do not after, or the reverse. Module packages are left to the start-up
// judging of module code. A side where the directory has no test binary links nothing.
func (b binaries) movedBinaryRefusals(i int, mv testMove) []string {
	before, after := binaryImports(b.before, mv.from), binaryImports(b.after, mv.to)
	library := func(pkg string) bool {
		return !isInModule(pkg, b.before.module) && !isInModule(pkg, b.after.module)
	}
	linked := map[string]bool{}
	maps.Copy(linked, before)
	maps.Copy(linked, after)
	var refused []string
	for _, pkg := range slices.Sorted(maps.Keys(linked)) {
		if before[pkg] == after[pkg] || !library(pkg) {
			continue
		}
		s, verb := b.after, "now links"
		if before[pkg] {
			s, verb = b.before, "no longer links"
		}
		if work := startupWork(s, pkg); work != "" {
			refused = append(refused, fmt.Sprintf("moves[%d]: the moved tests' test binary %s %s (%s's binary before, "+
				"%s's after), whose start-up %s; a moved test's binary must link the same packages with start-up work "+
				"before and after", i, verb, pkg, mv.from, mv.to, work))
		}
	}
	at := fmt.Sprintf("moves[%d]: the moved tests leave %s's binary for %s's:", i, mv.from, mv.to)
	return append(refused, b.initOrderRefusals(at, mv.from, mv.to, library)...)
}

// initOrderRefusals refuse each package judged names that has start-up work and that the test binary of fromDir at
// the before side and the one of toDir at the after side initialise on different sides of a package both hold: that
// package's start-up, or its own, then sees what the other's has or has not done yet. Two packages keep their order
// unless what one of them imports changes, which a commit of tests does only to a package its in-package test files
// compile into and to those that import it. In one directory's binary a package is compared with every other, the
// packages under test among them; in two directories' only with those judged names, as a module package's place there
// depends on whether the binary tests it.
func (b binaries) initOrderRefusals(at, fromDir, toDir string, judged func(pkg string) bool) []string {
	before, errBefore := binaryInitOrder(b.before, fromDir)
	after, errAfter := binaryInitOrder(b.after, toDir)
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
		if work := cmp.Or(startupWork(b.before, pkg), startupWork(b.after, pkg)); work != "" {
			refused = append(refused, fmt.Sprintf("%s the test binary now initialises %s, whose start-up %s, %s %s, not "+
				"%s it; a %s may change the order a test binary initialises its packages in only when none it "+
				"reorders has start-up work", at, pkg, work, now, other, was, b.kind))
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
func (b binaries) importChangeRefusals(dir string, before, after map[string]bool) []string {
	var refused []string
	changed := slices.Concat(slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after)))
	for _, pkg := range slices.Compact(slices.Sorted(slices.Values(changed))) {
		s, verb := b.after, "now imports"
		switch {
		case before[pkg] && after[pkg]:
			continue
		case before[pkg]:
			s, verb = b.before, "no longer imports"
		}
		if work := startupWork(s, pkg); work != "" {
			refused = append(refused, fmt.Sprintf("imports %s: the test binary %s %s, whose start-up %s; a %s may "+
				"change the packages a test binary imports only when none it adds or removes has start-up work", dir,
				verb, pkg, work, b.kind))
		}
	}
	return refused
}

// binaryImports are the import paths of the packages dir's test binary at the side s links, its own packages left
// out, as the go command lists them (side.binaryDeps): testing and every package it imports, which the test main
// links, are among them; nil when dir has no test file at s.
func binaryImports(s side, dir string) map[string]bool {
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

// startupWork names what the package pkgPath does when a binary of the side s starts beyond computing its variables
// (startupfx.Tree.StartupWork); "" for nothing. A package with files that only a build with cgo or with the race
// detector compiles has work the tool cannot read: the loaded tree, built without either, does not hold them.
func startupWork(s side, pkgPath string) string {
	if listed, ok := s.external.(*listedImporter); ok {
		if unread := listed.unreadBuild(pkgPath); unread != "" {
			return "is not read: " + unread
		}
	}
	return s.startup.StartupWork(pkgPath)
}
