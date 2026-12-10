package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// atPath is a Go test object path of the map with the <at> rule 14 names it by.
type atPath struct{ at, p string }

// goObjectPaths are the test object paths of the map's Go moves and merges, in map order.
func goObjectPaths(m *renameMap) []atPath {
	var out []atPath
	for i, mv := range m.moves {
		if !mv.isGoMove() {
			continue
		}
		for j, d := range mv.decls {
			out = append(out, atPath{fmt.Sprintf("moves[%d]: decls[%d]", i, j), d})
		}
		for j, c := range mv.copies {
			at := fmt.Sprintf("moves[%d]: copies[%d]", i, j)
			out = append(out, atPath{at + ": from", c.from}, atPath{at + ": to", c.to})
		}
	}
	for i, mg := range m.merges {
		out = append(out, atPath{fmt.Sprintf("merges[%d]: keep", i), mg.keep})
		for j, d := range mg.drop {
			out = append(out, atPath{fmt.Sprintf("merges[%d]: drop[%d]", i, j), d})
		}
	}
	return out
}

// testObjectsRefusal is rule 14: every Go test object path parses (a clean dir, identifiers, at most a member).
func testObjectsRefusal(m *renameMap) string {
	for _, ap := range goObjectPaths(m) {
		if _, msg := splitTestObject(ap.p); msg != "" {
			return ap.at + ": " + msg
		}
	}
	return ""
}

// mustObject is a test object path rule 14 accepted.
func mustObject(p string) testObject {
	o, _ := splitTestObject(p)
	return o
}

// goMovesRefusal is rule 15, each Go move's checks in the written order.
func goMovesRefusal(m *renameMap) string {
	moved := map[string]bool{}
	for i, mv := range m.moves {
		if !mv.isGoMove() {
			continue
		}
		if msg := goMoveRefusal(mv, moved); msg != "" {
			return fmt.Sprintf("moves[%d]: %s", i, msg)
		}
		for _, d := range mv.decls {
			moved[d] = true
		}
	}
	return ""
}

func isMoveDir(d string) bool { return d == "." || isCleanPath(d) }

// goMoveRefusal is rule 15 on one Go move; moved holds the decls of the moves before it.
func goMoveRefusal(mv testMove, moved map[string]bool) string {
	for _, d := range []string{mv.from, mv.to} {
		if !isMoveDir(d) {
			return fmt.Sprintf("%q is not a clean repo-relative directory", d)
		}
	}
	if len(mv.decls) == 0 {
		return "decls must name what the move moves"
	}
	return cmp.Or(goMovePlacesRefusal(mv), goMoveListsRefusal(mv, moved), goMoveMethodsRefusal(mv),
		goMoveQualifiersRefusal(mv), goMoveSamePackageRefusal(mv), refusedUnless(mv.split == nil, "split is Python's"))
}

// goMovePlacesRefusal is rule 15.3: decls and copies' from lie in from, copies' to in to.
func goMovePlacesRefusal(mv testMove) string {
	for j, d := range mv.decls {
		if mustObject(d).dir != mv.from {
			return fmt.Sprintf("decls[%d]: %s is not in %s", j, d, mv.from)
		}
	}
	for j, c := range mv.copies {
		if mustObject(c.from).dir != mv.from {
			return fmt.Sprintf("copies[%d]: from %s is not in %s", j, c.from, mv.from)
		}
		if mustObject(c.to).dir != mv.to {
			return fmt.Sprintf("copies[%d]: to %s is not in %s", j, c.to, mv.to)
		}
	}
	return ""
}

// goMoveListsRefusal is rules 15.4 and 15.5: no decl twice in the move or in two moves; no copy of a moved decl, no
// copy twice, no two copies onto one to.
func goMoveListsRefusal(mv testMove, moved map[string]bool) string {
	seen := map[string]bool{}
	for j, d := range mv.decls {
		switch {
		case seen[d]:
			return fmt.Sprintf("decls[%d]: %s listed twice", j, d)
		case moved[d]:
			return fmt.Sprintf("decls[%d]: %s is moved twice", j, d)
		}
		seen[d] = true
	}
	copies := map[pathMove]bool{}
	onto := map[string]bool{}
	for j, c := range mv.copies {
		switch {
		case seen[c.from]:
			return fmt.Sprintf("copies[%d]: %s is both moved and copied", j, c.from)
		case copies[c]:
			return fmt.Sprintf("copies[%d]: listed twice", j)
		case onto[c.to]:
			return fmt.Sprintf("copies[%d]: two objects copy onto %s", j, c.to)
		}
		copies[c], onto[c.to] = true, true
	}
	return ""
}

// goMoveMethodsRefusal is rule 15.6: a method moves with its type or another method of the type.
func goMoveMethodsRefusal(mv testMove) string {
	for j, d := range mv.decls {
		o := mustObject(d)
		if o.member == "" {
			continue
		}
		withType := false
		for k, other := range mv.decls {
			withType = withType || k != j && mustObject(other).typeKey() == o.typeKey()
		}
		if !withType {
			return fmt.Sprintf("decls[%d]: %s moves a method without its type", j, d)
		}
	}
	return ""
}

// goMoveQualifiersRefusal is rule 15.7, in the qualifiers' source order: qualifiers map package names to "" or a
// package name.
func goMoveQualifiersRefusal(mv testMove) string {
	for _, k := range mv.qualifierKeys {
		if !isGoIdentifier(k) {
			return fmt.Sprintf("qualifiers: %q is not a package name", k)
		}
		if v := mv.qualifiers[k]; v != "" && !isGoIdentifier(v) {
			return fmt.Sprintf("qualifiers: %q is not a qualifier", v)
		}
	}
	return ""
}

// goMoveSamePackageRefusal is rule 15.8: a move within one directory moves one package's declarations.
func goMoveSamePackageRefusal(mv testMove) string {
	if mv.from != mv.to {
		return ""
	}
	first := mustObject(mv.decls[0]).pkg
	for j, d := range mv.decls {
		if mustObject(d).pkg != first {
			return fmt.Sprintf("decls[%d]: a move within %s moves one package's declarations", j, mv.from)
		}
	}
	return ""
}

// mergesRefusal is rule 15a: each drop in keep's package, keep not dropped, no drop merged twice, no method merged.
func mergesRefusal(m *renameMap) string {
	merged := map[string]bool{}
	for i, mg := range m.merges {
		if msg := mergeRefusal(mg, merged); msg != "" {
			return fmt.Sprintf("merges[%d]: %s", i, msg)
		}
	}
	return ""
}

func mergeRefusal(mg testMerge, merged map[string]bool) string {
	keep := mustObject(mg.keep)
	for j, d := range mg.drop {
		if o := mustObject(d); o.place() != keep.place() {
			return fmt.Sprintf("drop[%d]: %s is not in %s", j, d, keep.place())
		}
	}
	if slices.Contains(mg.drop, mg.keep) {
		return mg.keep + " is both kept and dropped"
	}
	for j, d := range mg.drop {
		if merged[d] {
			return fmt.Sprintf("drop[%d]: %s is merged twice", j, d)
		}
		merged[d] = true
	}
	for _, p := range slices.Concat([]string{mg.keep}, mg.drop) {
		if mustObject(p).member != "" {
			return p + " is a method; merge its type's callers by hand"
		}
	}
	return ""
}

// pyMovesRefusal is rule 16, each Python move's checks in the written order.
func pyMovesRefusal(m *renameMap) string {
	for i, mv := range m.moves {
		if !mv.isPyMove() {
			continue
		}
		if msg := pyMoveRefusal(mv); msg != "" {
			return fmt.Sprintf("moves[%d]: %s", i, msg)
		}
	}
	return ""
}

func pyMoveRefusal(mv testMove) string {
	switch {
	case mv.from == mv.to:
		return "from and to are the same module"
	case len(mv.decls) == 0 && len(mv.copies) == 0:
		return "decls and copies are both empty"
	}
	seen := map[string]bool{}
	for j, d := range mv.decls {
		switch {
		case !isPyIdentifier(d):
			return fmt.Sprintf("decls[%d]: %q is not an identifier", j, d)
		case seen[d]:
			return fmt.Sprintf("decls[%d]: %s listed twice", j, d)
		}
		seen[d] = true
	}
	return cmp.Or(pyCopiesRefusal(mv, seen), refusedUnless(len(mv.qualifiers) == 0, "qualifiers is Go's"),
		pySplitRefusal(mv), pyTestMoveRefusal(mv))
}

// pyTestMoveRefusal is rules 16.7 to 16.9: a move into a test module names what it moves, splits nothing and takes
// its tests from a test module.
func pyTestMoveRefusal(mv testMove) string {
	switch {
	case !isPyTestModule(mv.to):
		return ""
	case len(mv.decls) == 0:
		return "a move into a test module names what it moves"
	case len(mv.split) > 0:
		return "split is a support module's"
	case !isPyTestModule(mv.from):
		return "a test move takes tests from a test module"
	}
	return ""
}

// pyCopiesRefusal is rule 16.4: each copy <from>:<name> onto <to>:<name>, no moved name copied, no two copies onto
// one to.
func pyCopiesRefusal(mv testMove, decls map[string]bool) string {
	onto := map[string]bool{}
	for j, c := range mv.copies {
		name, ok := pyCopyName(c.from, mv.from)
		if !ok {
			return fmt.Sprintf("copies[%d]: from %q is not %s:<name>", j, c.from, mv.from)
		}
		if _, ok := pyCopyName(c.to, mv.to); !ok {
			return fmt.Sprintf("copies[%d]: to %q is not %s:<name>", j, c.to, mv.to)
		}
		switch {
		case decls[name]:
			return fmt.Sprintf("copies[%d]: %s is both moved and copied", j, name)
		case onto[c.to]:
			return fmt.Sprintf("copies[%d]: two objects copy onto %s", j, c.to)
		}
		onto[c.to] = true
	}
	return ""
}

// pyCopyName is the <name> of s = <module>:<name>; ok is false for another module or a name that is not a Python
// identifier.
func pyCopyName(s, module string) (string, bool) {
	name, ok := strings.CutPrefix(s, module+":")
	return name, ok && isPyIdentifier(name)
}

// pySplitRefusal is rule 16.6: each split class is copied, and listed once.
func pySplitRefusal(mv testMove) string {
	copied := map[string]bool{}
	for _, c := range mv.copies {
		name, _ := pyCopyName(c.from, mv.from)
		copied[name] = true
	}
	seen := map[string]bool{}
	for k, cls := range mv.split {
		switch {
		case !copied[cls]:
			return fmt.Sprintf("split[%d]: %s is not copied", k, cls)
		case seen[cls]:
			return fmt.Sprintf("split[%d]: %s listed twice", k, cls)
		}
		seen[cls] = true
	}
	return ""
}
