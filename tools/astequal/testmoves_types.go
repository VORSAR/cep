package main

import (
	"fmt"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// A method is a declaration of its own, so two types can be equal word for word and have different methods. Moved code
// that hands a value to an interface, to fmt or to errors.Is then computes something else, though it names no method.

// typeMethodRefusals refuse each moved or copied type of m whose methods differ between the sides, however the type
// comes by them, on its value or its pointer: a copy's destination may have held the type all along. Such a type also
// keeps the methods it had there (heldTypeLines). The pairwise compare proves the bodies, since a type is listed
// with the methods declared on it, and so is each type it embeds.
func typeMethodRefusals(bc, ac *typeCheckedSide, before, after side, m *renameMap) []string {
	var pairs []movedPair
	for i, mv := range m.moves {
		pairs = append(pairs, resolvedMovePairs(bc, ac, i, mv)...)
	}
	kb, ka := newSymbolicKeyer(bc, map[string]string{}), newSymbolicKeyer(ac, map[string]string{})
	kappa := closureMap{}
	for _, p := range pairs {
		if p.before != nil && p.after != nil {
			kappa[kb.key(p.before)] = ka.key(p.after)
		}
	}
	var refused []string
	for _, p := range pairs {
		if !isTypeName(p.before) || !isTypeName(p.after) {
			continue
		}
		b, a := methodsByKey(kb, p.before, kappa.apply), methodsByKey(ka, p.after, closureMap{}.apply)
		lines := slices.Concat(methodsMissing(b, a, p.path, p.afterPath), methodsMissing(a, b, p.afterPath, p.path),
			otherBuildMethods(before, bc, p.path), otherBuildMethods(after, ac, p.afterPath))
		if p.copied {
			lines = append(lines, heldTypeLines(lookupTestObject(bc, mustTestObject(p.afterPath)), kb, a, p.afterPath)...)
		}
		refused = append(refused, labelled(p.at+" ", lines)...)
	}
	return refused
}

// heldTypeLines name each method that the copy of a type to the place path gives or takes from held, the type the place
// had before the move, nil for none: after are the methods it has now. The tests of the destination use the type too,
// and one that prints it or asks for the method then does something else.
func heldTypeLines(held types.Object, kb *symbolicKeyer, after map[string]bool, path string) []string {
	if !isTypeName(held) {
		return nil
	}
	before := methodsByKey(kb, held, closureMap{}.apply)
	return slices.Concat(methodsMissing(before, after, path+" before the move", path+" after it"),
		methodsMissing(after, before, path+" after the move", path+" before it"))
}

// methodsByKey are the methods of the type obj and of its pointer, promoted ones included, by key read through read:
// true for one the type's value has too.
func methodsByKey(k *symbolicKeyer, obj types.Object, read func(string) string) map[string]bool {
	onValue := types.NewMethodSet(obj.Type())
	all := onValue
	if !types.IsInterface(obj.Type()) {
		all = types.NewMethodSet(types.NewPointer(obj.Type()))
	}
	methods := map[string]bool{}
	for selection := range all.Methods() {
		method := selection.Obj()
		methods[read(k.key(method))] = onValue.Lookup(method.Pkg(), method.Name()) != nil
	}
	return methods
}

// methodsMissing name each method of the type has that the type lacks has not, or has on its pointer alone or on its
// value too where the other does not.
func methodsMissing(of, other map[string]bool, has, lacks string) []string {
	var lines []string
	for _, key := range slices.Sorted(maps.Keys(of)) {
		if onValue, held := other[key]; !held || onValue != of[key] {
			lines = append(lines, fmt.Sprintf("%s is a method of %s, and %s has none like it", key, has, lacks))
		}
	}
	return lines
}

// otherBuildMethods name each method that a file the side c does not compile, one for another build, gives the type
// typePath names: the proof sees one build alone.
func otherBuildMethods(s side, c *typeCheckedSide, typePath string) []string {
	typ := mustTestObject(typePath)
	var lines []string
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		if path.Dir(name) != typ.dir || !strings.HasSuffix(name, ".go") || c.files[name] != nil {
			continue
		}
		f, fset, err := parse(name, s.files[name])
		if err != nil || f.Name.Name != typ.pkg {
			continue
		}
		for _, method := range methodsOf(f, fset) {
			if method.typ == typ.name {
				lines = append(lines, fmt.Sprintf("%s gives %s the method %s in another build", method.at, typePath,
					method.name))
			}
		}
	}
	return lines
}
