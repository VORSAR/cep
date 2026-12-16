package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"slices"
	"strings"
)

// arrival is a package-level variable a move brings into a package: its object at each side, and whether it is a copy
// (whose from stays) rather than a moved variable (which departs from its source).
type arrival struct {
	before, after *types.Var
	copied        bool
}

// arrivals are the package-level variables the moves bring into a package: each moved one, and each copied one whose
// to the before side lacks (a copy an earlier move made is already in the package, so its order is judged as any of
// the package's own variables).
func (mp *moveProof) arrivals() []arrival {
	var out []arrival
	for _, p := range mp.pairs {
		before, isVar := p.before.(*types.Var)
		after, isVarAfter := p.after.(*types.Var)
		if !isVar || !isVarAfter || p.copied && lookupTestObject(mp.bc, mustTestObject(p.afterPath)) != nil {
			continue
		}
		out = append(out, arrival{before: before, after: after, copied: p.copied})
	}
	return out
}

// skipArrivals adds each arriving variable's after key to skip, so the order check leaves it out of both sides, and
// returns the refusals of the arrivals' own order (arrivalOrderRefusals) and of a start-up effect a test may observe
// move (observedEffectRefusals), sorted. An arrival may land anywhere among the variables that stay: no start-up writes
// a variable or reads the registered flags (startupRefusals), so neither's value depends on the other's place.
func (mp *moveProof) skipArrivals(skip map[string]bool) []string {
	arrivals := mp.arrivals()
	for _, a := range arrivals {
		skip[mp.ka.key(a.after)] = true
	}
	return slices.Sorted(slices.Values(slices.Concat(mp.arrivalOrderRefusals(arrivals),
		mp.observedEffectRefusals(arrivals))))
}

// initPlace is a variable's place in the start-up of its directory's test binary: the package under test (compiled
// with its in-package test files) initialises before the external test package, which imports it or sorts after it
// by import path; within a package, a variable's place is its index in types.Info.InitOrder.
type initPlace struct {
	dir      string // the module-relative directory
	external int    // 1 in the external test package, 0 in the package under test
	index    int
}

// compare orders two places of one directory's test binary.
func (p initPlace) compare(o initPlace) int {
	return cmp.Or(cmp.Compare(p.external, o.external), cmp.Compare(p.index, o.index))
}

// isExternalTestUnit reports whether u is a directory's external test package, go list's "<p>_test [<p>.test]".
func isExternalTestUnit(u unit) bool {
	under, ok := strings.CutSuffix(u.path, "_test")
	return ok && u.variant == u.path+" ["+under+".test]"
}

// binaryUnits are the units of c a test binary initialises: each directory's package under test, as its in-package
// test variant when it has one (the plain unit beside it is not the binary's), and its external test package.
func binaryUnits(c *typeCheckedSide) []typeCheckedUnit {
	variants := map[string]bool{}
	for _, cu := range c.units {
		if cu.unit.variant != cu.unit.path && !isExternalTestUnit(cu.unit) {
			variants[cu.unit.path] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(c.units), func(cu typeCheckedUnit) bool {
		return len(cu.unit.files) == 0 || cu.unit.variant == cu.unit.path && variants[cu.unit.path]
	})
}

// binaryVar is a variable an initialiser of a test binary sets: its place, and the initialiser's value with the syntax
// information of its unit, which the start-up judge reads.
type binaryVar struct {
	initPlace
	value ast.Expr
	info  *types.Info
}

// initPlaces maps each variable an initialiser of c sets to its place in its directory's test binary.
func initPlaces(c *typeCheckedSide) map[*types.Var]binaryVar {
	places := map[*types.Var]binaryVar{}
	for _, cu := range binaryUnits(c) {
		place := initPlace{dir: path.Dir(cu.unit.files[0])}
		if isExternalTestUnit(cu.unit) {
			place.external = 1
		}
		for _, initializer := range cu.info.InitOrder {
			for _, v := range initializer.Lhs {
				places[v] = binaryVar{initPlace: place, value: initializer.Rhs, info: cu.info}
				place.index++
			}
		}
	}
	return places
}

// qualifiedName is a package-level variable's name after its package's: p_test.t0.
func qualifiedName(v *types.Var) string { return v.Pkg().Name() + "." + v.Name() }

// arrivalOrderRefusals judge the start-up order of the arriving variables, which the order check leaves out of both
// sides: those that came from one directory's test binary initialise in the destination's binary in the order they
// did in the source's, across both test packages of each; "order <from> -> <to>: the arriving variables initialise
// in another order: before [<pkg>.<name> …]; after [<pkg>.<name> …]" per pair of directories, sorted. A variable no
// initialiser sets has no place in either order, and one whose place at both sides matters to nothing (placeFree) may
// land anywhere.
func (mp *moveProof) arrivalOrderRefusals(arrivals []arrival) []string {
	beforePlaces, afterPlaces := initPlaces(mp.bc), initPlaces(mp.ac)
	fromDirs, toDirs := map[string]bool{}, map[string]bool{}
	for _, mv := range mp.m.moves {
		fromDirs[mv.from], toDirs[mv.to] = true, true
	}
	freeBefore, freeAfter := placeFree(mp.bc, fromDirs), placeFree(mp.ac, toDirs)
	type dirPair struct{ from, to string }
	groups := map[dirPair][]arrival{}
	for _, a := range arrivals {
		b, inBefore := beforePlaces[a.before]
		to, inAfter := afterPlaces[a.after]
		if inBefore && inAfter && !(freeBefore(a.before, b) && freeAfter(a.after, to)) {
			pair := dirPair{from: b.dir, to: to.dir}
			groups[pair] = append(groups[pair], a)
		}
	}
	var refused []string
	for pair, group := range groups {
		before := slices.SortedFunc(slices.Values(group), func(x, y arrival) int {
			return beforePlaces[x.before].compare(beforePlaces[y.before].initPlace)
		})
		after := slices.SortedFunc(slices.Values(group), func(x, y arrival) int {
			return afterPlaces[x.after].compare(afterPlaces[y.after].initPlace)
		})
		if !slices.Equal(before, after) {
			refused = append(refused, fmt.Sprintf("order %s -> %s: the arriving variables initialise in another "+
				"order: before %s; after %s", pair.from, pair.to, varNames(before, beforeVar), varNames(after, afterVar)))
		}
	}
	slices.Sort(refused)
	return refused
}

// placeFree reports, for a test-file variable of dirs at the side c, an order-free value (initialiserReads.orderFree)
// that no method of their test files reads: a call through an interface, which the reads do not follow, would see
// whether the variable is set yet (initRoles).
func placeFree(c *typeCheckedSide, dirs map[string]bool) func(v *types.Var, at binaryVar) bool {
	reached, k := methodReached(c, dirs)
	return func(v *types.Var, at binaryVar) bool {
		return readsOf(c, at.info, v.Pkg(), at.value).orderFree() && !reached[k.key(v)]
	}
}

// beforeVar and afterVar are an arrival's variable at one side.
func beforeVar(a arrival) *types.Var { return a.before }
func afterVar(a arrival) *types.Var  { return a.after }

// varNames prints the variable side picks of each arrival as [<package>.<name> …].
func varNames(arrivals []arrival, side func(arrival) *types.Var) string {
	names := make([]string, len(arrivals))
	for i, a := range arrivals {
		names[i] = qualifiedName(side(a))
	}
	return "[" + strings.Join(names, " ") + "]"
}
