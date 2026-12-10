package main

import (
	"cmp"
	"fmt"
	"go/types"
	"slices"
	"strings"
)

// arrival is a package-level variable a move brings into a package: its object at each side.
type arrival struct{ before, after *types.Var }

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
		out = append(out, arrival{before: before, after: after})
	}
	return out
}

// skipArrivals adds each arriving variable's after key to skip, so the order check leaves it out of both sides, and
// returns the refusals of the arrivals' own order (arrivalOrderRefusals).
func (mp *moveProof) skipArrivals(skip map[string]bool) []string {
	arrivals := mp.arrivals()
	for _, a := range arrivals {
		skip[mp.ka.key(a.after)] = true
	}
	return mp.arrivalOrderRefusals(arrivals)
}

// initPlace is a variable's place in its unit's initialisation order: the unit's import path and the variable's index.
type initPlace struct {
	unit  string
	index int
}

// initPlaces maps each variable an initialiser of a unit of c sets to its place in that unit's types.Info.InitOrder.
func initPlaces(c *typeCheckedSide) map[*types.Var]initPlace {
	places := map[*types.Var]initPlace{}
	for _, cu := range c.units {
		index := 0
		for _, initializer := range cu.info.InitOrder {
			for _, v := range initializer.Lhs {
				places[v] = initPlace{unit: cu.unit.path, index: index}
				index++
			}
		}
	}
	return places
}

// arrivalOrderRefusals judge the start-up order of the arriving variables, which the order check leaves out of both
// sides: in each unit of the after side, those that came from one unit of the before side initialise in the order
// they did there; "package <to>: the arriving variables initialise in another order than in <from>: before [<names>];
// after [<names>]" per pair of units, sorted. A variable no initialiser sets has no place in either order.
func (mp *moveProof) arrivalOrderRefusals(arrivals []arrival) []string {
	beforePlaces, afterPlaces := initPlaces(mp.bc), initPlaces(mp.ac)
	type unitPair struct{ from, to string }
	groups := map[unitPair][]arrival{}
	for _, a := range arrivals {
		b, inBefore := beforePlaces[a.before]
		to, inAfter := afterPlaces[a.after]
		if inBefore && inAfter {
			pair := unitPair{from: b.unit, to: to.unit}
			groups[pair] = append(groups[pair], a)
		}
	}
	var refused []string
	for pair, group := range groups {
		before := slices.SortedFunc(slices.Values(group), func(x, y arrival) int {
			return cmp.Compare(beforePlaces[x.before].index, beforePlaces[y.before].index)
		})
		after := slices.SortedFunc(slices.Values(group), func(x, y arrival) int {
			return cmp.Compare(afterPlaces[x.after].index, afterPlaces[y.after].index)
		})
		if !slices.Equal(before, after) {
			refused = append(refused, fmt.Sprintf("package %s: the arriving variables initialise in another order "+
				"than in %s: before %s; after %s", pair.to, pair.from, arrivalNames(before), arrivalNames(after)))
		}
	}
	slices.Sort(refused)
	return refused
}

// arrivalNames prints the arrivals' names as [a b].
func arrivalNames(arrivals []arrival) string {
	names := make([]string, len(arrivals))
	for i, a := range arrivals {
		names[i] = a.after.Name()
	}
	return "[" + strings.Join(names, " ") + "]"
}
