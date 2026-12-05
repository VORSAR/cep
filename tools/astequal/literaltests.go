package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

// literalTestChecks is the literals[].test check of a schema-2 map over the Go literals located at the before side c
// (its bytes in before): for each entry in a _test.go file, the tests that run the literal are printed — the test
// function holding it, or every test function of its directory (one test binary) from which the declaration holding
// it is reachable — and a test key naming any other set is refused.
func literalTestChecks(c *typeCheckedSide, before side, located []goLiteral) (printed, refused []string) {
	keyer := newSymbolicKeyer(c, map[string]string{})
	graphs := map[string]*referenceGraph{}
	for _, l := range slices.SortedFunc(slices.Values(located), func(a, b goLiteral) int { return a.index - b.index }) {
		if !strings.HasSuffix(l.edit.file, "_test.go") {
			continue
		}
		dir := path.Dir(l.edit.file)
		if graphs[dir] == nil {
			graphs[dir] = newReferenceGraph(c, map[string]bool{dir: true})
		}
		ids := literalRunners(c, keyer, graphs[dir], l)
		at := fmt.Sprintf("%s:%d", l.edit.file, bytes.Count(before.files[l.edit.file][:l.offset], []byte("\n"))+1)
		printed = append(printed, fmt.Sprintf("subtest %s -> %s run by %s", decodedLiteral(l, false),
			decodedLiteral(l, true), cmpOrNoTest(strings.Join(ids, ", "))))
		switch {
		case len(l.edit.tests) == 0:
		case len(ids) == 0:
			refused = append(refused, fmt.Sprintf("literals[%d]: no test reaches the literal at %s; drop its test key",
				l.index, at))
		case !slices.Equal(slices.Sorted(slices.Values(l.edit.tests)), ids):
			refused = append(refused, fmt.Sprintf("literals[%d]: test names %s; the literal at %s is run by %s",
				l.index, strings.Join(l.edit.tests, ", "), at, strings.Join(ids, ", ")))
		}
	}
	return printed, refused
}

// literalRunners are the test ids that run the literal l, sorted: the test function whose body holds it, else every
// test function of the reference graph that reaches a name whose own part of the top-level declaration holds it (one
// spec's name of a grouped var block, not its neighbours).
func literalRunners(c *typeCheckedSide, keyer *symbolicKeyer, g *referenceGraph, l goLiteral) []string {
	info := c.typeInfoOfFile(l.edit.file)
	i := slices.IndexFunc(c.files[l.edit.file].Decls, func(d ast.Decl) bool {
		return d.Pos() <= l.lit.Pos() && l.lit.End() <= d.End()
	})
	if i < 0 {
		return nil
	}
	decl := c.files[l.edit.file].Decls[i]
	var ids []string
	for _, part := range declParts(decl) {
		obj := info.Defs[part.name]
		if obj == nil || !part.holds(l.lit) {
			continue
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && isRunTestName(obj.Name()) {
			return []string{testIDOfKey(keyer.key(obj))}
		}
		for _, test := range g.reachers(keyer.key(obj)) {
			ids = append(ids, testIDOfKey(test))
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(ids)))
}

// testIDOfKey is the test id of a test function's symbolic key "<unit path>.<Name>": go:<import path>.<Name>, the
// external test package folded into its directory's import path as go test -list prints it.
func testIDOfKey(key string) string {
	i := strings.LastIndex(key, ".")
	return "go:" + strings.TrimSuffix(key[:i], "_test") + key[i:]
}

// decodedLiteral is the value of l's string literal before the entry, or after it when edited.
func decodedLiteral(l goLiteral, edited bool) string {
	text := l.lit.Value
	if edited {
		text = text[:l.within] + l.edit.to + text[l.within+len(l.edit.from):]
	}
	value, err := strconv.Unquote(text)
	if err != nil {
		return text
	}
	return value
}

// cmpOrNoTest is ids, or "no test" when it is empty.
func cmpOrNoTest(ids string) string {
	if ids == "" {
		return "no test"
	}
	return ids
}

// withRenameV2Checks adds a schema-2 rename map's own checks to the rename path's verdict v when it refuses nothing:
// both sides type-checked afresh, since the rename path has applied the literals to its before trees, then
// renameV2Checks' lines joining the outcome. A schema-1 map's verdict is v unchanged.
func withRenameV2Checks(v verdict, before, after side, m *renameMap, fset *token.FileSet) (renameOutcome, error) {
	o := renameOutcome{verdict: v}
	if m.schema != 2 || len(v.refused) > 0 {
		return o, nil
	}
	before, m = movedSide(before, m), movedMap(before, m)
	bc, err := checkSide(before, fset)
	if err != nil {
		return renameOutcome{}, err
	}
	ac, err := checkSide(after, fset)
	if err != nil {
		return renameOutcome{}, err
	}
	printed, differ, refused := renameV2Checks(bc, ac, before, after, m)
	o.printed, o.differ, o.refused = printed, append(o.differ, differ...), refused
	return o, nil
}

// renameV2Checks are the schema-2 checks of a rename map: the literals' test keys (literalTestChecks), the run
// patterns (runPatternChecks) and the directive lists of the changed Go files; it returns printed lines (exit 0 too),
// differing lines and refusals.
func renameV2Checks(bc, ac *typeCheckedSide, before, after side, m *renameMap) (printed, differ, refused []string) {
	located, _ := locateGoLiterals(bc, before, after, m) // the rename path has refused an entry it cannot locate
	printed, refused = literalTestChecks(bc, before, located)
	patternsPrinted, differ, patternsRefused := runPatternChecks(bc, ac, m, located)
	changed := slices.Concat(before.changed, after.changed)
	differ = append(differ, directiveListDiffers(changedGoFiles(bc, changed), changedGoFiles(ac, changed))...)
	return slices.Concat(printed, patternsPrinted), differ, slices.Concat(refused, patternsRefused)
}

// changedGoFiles are the side's parsed .go files among changed.
func changedGoFiles(c *typeCheckedSide, changed []string) map[string]*ast.File {
	files := map[string]*ast.File{}
	for _, p := range changed {
		if f := c.files[p]; f != nil && strings.HasSuffix(p, ".go") {
			files[p] = f
		}
	}
	return files
}
