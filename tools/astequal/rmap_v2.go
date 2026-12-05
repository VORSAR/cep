package main

import (
	"fmt"
	"strings"
)

// testMove is one moves[] entry: Go declarations moved between test packages (from and to are directories), or a
// Python copy, re-point or base split (from and to are dotted modules).
type testMove struct {
	from, to   string
	decls      []string
	qualifiers map[string]string // Go only; empty when absent
	copies     []pathMove        // each {from, to}: a test object path (Go) or <module>:<name> (Python)
	split      []string          // Python only: the copied classes that are base splits
}

// testMerge is one merges[] entry: the drop copies of a Go helper merged into keep.
type testMerge struct {
	keep string
	drop []string
}

// removedTest is one removed[] entry; its proof names plants or covered.
type removedTest struct {
	id, what   string
	proof      *jsonObject
	plants     []string         // the proof's plant files; nil for a covered proof
	covered    string           // the proof's covered word; "" for a plants proof
	exceptions []plantException // the proof's exceptions; nil when absent
}

// changedTest is one changed[] entry; into is nil when absent.
type changedTest struct {
	id, finding string
	into        []string
	proof       *jsonObject
	plants      []string
	exceptions  []plantException // the proof's exceptions; nil when absent
}

// plantException is one proof.exceptions[] entry: an assertion unit no repository mutation can reach
// (<file>:<line>), and why.
type plantException struct{ unit, reason string }

// reshapeEntry is one reshapes[] entry: Go declarations moved between the _test.go files of one package directory.
// from and to are nil when not a non-empty array of strings (rule 21 refuses them).
type reshapeEntry struct {
	dir      string
	from, to []string
}

// v2Lists are the list keys only a schema-2 map may hold.
var v2Lists = []string{"moves", "merges", "removed", "changed", "reshapes"}

// schemaOf is the map's schema, 1 or 2; 0 when the schema key is anything else.
func schemaOf(top *jsonObject) int {
	switch top.vals["schema"] {
	case jsonNumber("1"):
		return 1
	case jsonNumber("2"):
		return 2
	}
	return 0
}

// valueTypeRefusal refuses one value of list's entry e of the wrong JSON type; line and index are refused by rules
// 11 and 12, a plant list by rules 17 and 18.
func valueTypeRefusal(list, k string, e *jsonObject, schema int) string {
	v := e.vals[k]
	if msg, done := fixedKeyTypeRefusal(k, v); done {
		return msg
	}
	if list == "edits" && schema == 2 && (k == "from" || k == "to") {
		return integerEditTypeRefusal(e)
	}
	if msg, done := listKeyTypeRefusal(list, k, v); done {
		return msg
	}
	if rule, ok := valueRules[[2]string{list, k}]; ok {
		return refusedUnless(rule.ok(v), rule.msg)
	}
	if _, ok := v.(string); !ok {
		return k + " must be a string"
	}
	return ""
}

// listKeyTypeRefusal is valueTypeRefusal for a moves entry's copies, a reshapes entry's from and to (rule 21 types
// them) and an exception's unit and reason; done is false for another list's key.
func listKeyTypeRefusal(list, k string, v any) (msg string, done bool) {
	switch {
	case list == "moves" && k == "copies":
		return copiesTypeRefusal(v), true
	case list == "reshapes" && (k == "from" || k == "to"):
		return "", true
	case list == "exceptions" && k == "reason":
		s, _ := v.(string)
		return refusedUnless(s != "", "reason must be a non-empty string"), true
	case list == "exceptions" && k == "unit":
		return exceptionUnitRefusal(v), true
	}
	return "", false
}

// exceptionUnitRefusal refuses an exception's unit unless it is <file>:<line>: a clean repo-relative path, then a
// line number of at least 1 written without leading zeros.
func exceptionUnitRefusal(v any) string {
	s, ok := v.(string)
	if !ok {
		return "unit must be a string"
	}
	file, line, ok := strings.CutLast(s, ":")
	return refusedUnless(ok && isCleanPath(file) && declarationOrdinal(line) > 0, "unit must be <file>:<line>")
}

// fixedKeyTypeRefusal is valueTypeRefusal for the keys whose type is the same in every list; done is false for
// another key.
func fixedKeyTypeRefusal(k string, v any) (msg string, done bool) {
	switch k {
	case "unexport":
		return refusedUnless(v == true, "unexport must be true when present"), true
	case "line", "index":
		return "", true
	case "proof":
		_, ok := v.(*jsonObject)
		return refusedUnless(ok, "proof must be an object"), true
	}
	return "", false
}

// valueRules are schema 2's array and object values, by (list, key): the test a value must pass and the refusal when
// it does not. A literals entry holds test only under schema 2 (rule 4 refuses it as unknown under schema 1).
var valueRules = map[[2]string]struct {
	ok  func(any) bool
	msg string
}{
	{"moves", "decls"}:      {isStringArray, "decls must be an array of strings"},
	{"moves", "qualifiers"}: {isStringObject, "qualifiers must be an object of strings"},
	{"moves", "split"}:      {isNonEmptyStringArray, "split must be a non-empty array of strings"},
	{"merges", "drop"}:      {isNonEmptyStringArray, "drop must be a non-empty array of strings"},
	{"changed", "into"}:     {isNonEmptyStringArray, "into must be a non-empty array of test ids"},
	{"literals", "test"}:    {isNonEmptyStringArray, "test must be a non-empty array of test ids"},
}

func refusedUnless(ok bool, msg string) string {
	if ok {
		return ""
	}
	return msg
}

// copiesTypeRefusal refuses a moves entry's copies unless it is an array of objects with exactly from and to,
// strings.
func copiesTypeRefusal(v any) string {
	arr, ok := v.([]any)
	if !ok {
		return "copies must be an array"
	}
	for j, c := range arr {
		o, ok := c.(*jsonObject)
		if !ok {
			return fmt.Sprintf("copies[%d]: not an object", j)
		}
		if msg := entryKeysRefusal("copies", o, []string{"from", "to"}, nil, 2); msg != "" {
			return fmt.Sprintf("copies[%d]: %s", j, msg)
		}
	}
	return ""
}

// integerEditTypeRefusal is a schema-2 edit's from and to: both strings, or both non-negative integers.
func integerEditTypeRefusal(e *jsonObject) string {
	_, fromString := e.vals["from"].(string)
	_, toString := e.vals["to"].(string)
	if fromString && toString || e.intAt("from", 0) >= 0 && e.intAt("to", 0) >= 0 && !fromString && !toString {
		return ""
	}
	return "from and to must both be strings or both non-negative integers"
}

func isStringArray(v any) bool {
	arr, ok := v.([]any)
	if !ok {
		return false
	}
	for _, e := range arr {
		if _, ok := e.(string); !ok {
			return false
		}
	}
	return true
}

func isNonEmptyStringArray(v any) bool {
	arr, _ := v.([]any)
	return len(arr) > 0 && isStringArray(v)
}

func isStringObject(v any) bool {
	o, ok := v.(*jsonObject)
	if !ok {
		return false
	}
	for _, k := range o.keys {
		if _, ok := o.vals[k].(string); !ok {
			return false
		}
	}
	return true
}

// convertV2Lists builds schema 2's moves, merges, removed and changed.
func convertV2Lists(m *renameMap, top *jsonObject) {
	for _, v := range top.listAt("moves") {
		e := v.(*jsonObject)
		mv := testMove{from: e.stringAt("from"), to: e.stringAt("to"), decls: e.stringListAt("decls"),
			qualifiers: map[string]string{}, copies: convertMoves(e.listAt("copies")), split: e.stringListAt("split")}
		if q, ok := e.vals["qualifiers"].(*jsonObject); ok {
			for _, k := range q.keys {
				mv.qualifiers[k] = q.stringAt(k)
			}
		}
		m.moves = append(m.moves, mv)
	}
	for _, v := range top.listAt("merges") {
		e := v.(*jsonObject)
		m.merges = append(m.merges, testMerge{keep: e.stringAt("keep"), drop: e.stringListAt("drop")})
	}
	for _, v := range top.listAt("removed") {
		e := v.(*jsonObject)
		proof := e.vals["proof"].(*jsonObject)
		m.removed = append(m.removed, removedTest{id: e.stringAt("id"), what: e.stringAt("what"), proof: proof,
			plants: plantList(proof), covered: proof.stringAt("covered"), exceptions: exceptionList(proof)})
	}
	for _, v := range top.listAt("changed") {
		e := v.(*jsonObject)
		proof := e.vals["proof"].(*jsonObject)
		m.changed = append(m.changed, changedTest{id: e.stringAt("id"), finding: e.stringAt("finding"),
			into: e.stringListAt("into"), proof: proof, plants: plantList(proof), exceptions: exceptionList(proof)})
	}
	for _, v := range top.listAt("reshapes") {
		e := v.(*jsonObject)
		m.reshapes = append(m.reshapes, reshapeEntry{dir: e.stringAt("dir"), from: fileNames(e.vals["from"]),
			to: fileNames(e.vals["to"])})
	}
}

// exceptionList is a proof's exceptions, the object entries of its exceptions array; nil when absent (rules 17 and
// 18 judge the array as written).
func exceptionList(proof *jsonObject) []plantException {
	var out []plantException
	for _, v := range proof.listAt("exceptions") {
		if o, ok := v.(*jsonObject); ok {
			out = append(out, plantException{unit: o.stringAt("unit"), reason: o.stringAt("reason")})
		}
	}
	return out
}

// fileNames is a reshapes entry's from or to: its names when a non-empty array of strings, else nil.
func fileNames(v any) []string {
	if !isNonEmptyStringArray(v) {
		return nil
	}
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return out
}

// plantList is a proof's plants when they are an array of strings; nil otherwise (rules 17 and 18 refuse it).
func plantList(proof *jsonObject) []string {
	if !isStringArray(proof.vals["plants"]) {
		return nil
	}
	return proof.stringListAt("plants")
}
