package main

import (
	"go/types"
	"maps"
	"slices"
)

// A write changes one region of memory: what a pointer points to, a slice's elements, a map. Go gives each region a
// type for its whole life (the module uses no unsafe), so a write to a region of a type nothing reached from a
// variable has is no write of that variable, whatever else the written reference's owner holds beside it.

// typeReach is the memory a value of one type may reach, by the types of its regions and their parts, each by its
// underlying form, which is all a pointer's conversion keeps. A map's keys and values are no part of it a reference can
// name; what they refer to is.
type typeReach struct {
	parts    map[string]bool // the regions, and what lies in them: a struct's fields, an array's elements
	pointees map[string]bool // the regions a pointer names
	elements map[string]bool // the regions a slice names
	regions  []types.Type
	anything bool            // it holds an interface, whose value may be of any type
	walked   map[string]bool // the types whose references are followed
}

// reachOf is the memory a value of type t refers to.
func reachOf(t types.Type) *typeReach {
	r := &typeReach{parts: map[string]bool{}, pointees: map[string]bool{}, elements: map[string]bool{},
		walked: map[string]bool{}}
	r.walk(t)
	return r
}

// typeForm is a type's underlying form as text, the same for the copies of a package its test variants make.
func typeForm(t types.Type) string { return types.TypeString(t.Underlying(), nil) }

// region adds a region of type t that a pointer or a slice refers to.
func (r *typeReach) region(t types.Type, named map[string]bool) {
	named[typeForm(t)] = true
	r.regions = append(r.regions, t)
	r.part(t)
	r.walk(t)
}

// part adds t and the parts of a value of it.
func (r *typeReach) part(t types.Type) {
	r.parts[typeForm(t)] = true
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for f := range u.Fields() {
			r.part(f.Type())
		}
	case *types.Array:
		r.part(u.Elem())
	}
}

// walk adds the regions a value of type t refers to; a function's are what a call of it may return, and a
// reflect.Value's those of any value. An error or a handle refers to nothing a test writes (holdsMemory).
func (r *typeReach) walk(t types.Type) {
	form := typeForm(t)
	if r.walked[form] || isHandle(t) || isErrorType(t) {
		return
	}
	r.walked[form] = true
	if types.TypeString(types.Unalias(t), nil) == "reflect.Value" {
		r.anything = true
		return
	}
	switch u := t.Underlying().(type) {
	case *types.Signature:
		for v := range u.Results().Variables() {
			r.walk(v.Type())
		}
	case *types.Struct:
		for f := range u.Fields() {
			r.walk(f.Type())
		}
	default:
		r.refer(u)
	}
}

// refer adds what a value of the underlying type t refers to itself.
func (r *typeReach) refer(t types.Type) {
	switch u := t.(type) {
	case *types.Pointer:
		r.region(u.Elem(), r.pointees)
	case *types.Slice:
		r.region(u.Elem(), r.elements)
	case *types.Map:
		r.parts[typeForm(t)] = true
		r.regions = append(r.regions, t)
		r.walk(u.Key())
		r.walk(u.Elem())
	case *types.Interface:
		r.anything = true
	case interface{ Elem() types.Type }: // an array, a channel
		r.walk(u.Elem())
	}
}

// holdsRegion reports whether a region of type t may be, hold or lie in memory r reaches.
func (r *typeReach) holdsRegion(t types.Type) bool {
	_, isParam := types.Unalias(t).(*types.TypeParam)
	return isParam || r.anything || r.parts[typeForm(t)] || r.pointsInto(t)
}

// pointsInto reports whether a pointer or a slice of r may refer to a part of a value of type t.
func (r *typeReach) pointsInto(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for f := range u.Fields() {
			if r.pointees[typeForm(f.Type())] || r.pointsInto(f.Type()) {
				return true
			}
		}
	case *types.Array:
		form := typeForm(u.Elem())
		return r.pointees[form] || r.elements[form] || r.pointsInto(u.Elem())
	}
	return false
}

// regionsBehind are the regions a write behind a reference of type t may change when it goes no deeper: what it
// points to, its elements or the map; every region t reaches for another type.
func regionsBehind(t types.Type) []types.Type {
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return []types.Type{u.Elem()}
	case *types.Slice:
		return []types.Type{u.Elem()}
	case *types.Map:
		return []types.Type{t}
	}
	return reachOf(t).regions
}

// changed are those of vars whose memory may hold one of the regions: all of them for a type that may reach anything.
func (r *runReader) changed(vars map[string]bool, regions []types.Type, anything bool) map[string]bool {
	changed := maps.Clone(vars)
	maps.DeleteFunc(changed, func(v string, _ bool) bool {
		t := r.varTypes[v]
		if t == nil || anything {
			return false
		}
		if r.varReach[v] == nil {
			r.varReach[v] = reachOf(t)
			r.varReach[v].part(t) // its own memory, which lies in no other value
		}
		return !slices.ContainsFunc(regions, func(region types.Type) bool {
			return r.varReach[v].holdsRegion(region) || isErrorType(t) && isErrorRegion(region)
		})
	})
	return changed
}

// isErrorRegion reports memory an error variable may refer to: a value whose type, or the pointer to it, is an error.
func isErrorRegion(t types.Type) bool {
	return types.NewMethodSet(types.NewPointer(t)).Lookup(nil, "Error") != nil
}

// isErrorType reports the type error.
func isErrorType(t types.Type) bool { return types.Identical(t, types.Universe.Lookup("error").Type()) }
