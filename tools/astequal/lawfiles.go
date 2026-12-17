package main

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// pathFormsAnchor is what the path forms anchor to: the module path ("github.com/vorsar/cep") and
// the before side's tracked file paths.
type pathFormsAnchor struct {
	module        string
	trackedBefore map[string]bool
}

// ruleJFile is one rule-J file under a map: its three decoded values, the before side, its
// projection (the path forms, then the file's edits) and the after side; before and projected have
// one shape.
type ruleJFile struct {
	path                     string
	m                        *renameMap
	anchor                   pathFormsAnchor
	before, projected, after any
}

// compareRuleJ is rule J (gate/law.json, gate/registry.json,
// tools/importcheck/rules.json): after must equal before with the path forms applied to every
// string value (and to rules.json's object keys), then path's edits applied, each at its RFC 6901
// pointer, found once in that string value (or on its line within it) and passing the token rule.
// Numbers, booleans, nulls, array order and object keys with their order must be equal. differ
// holds one line per differing value; refused holds the exit-2 messages (then nothing is compared).
func compareRuleJ(path string, before, after []byte, m *renameMap, anchor pathFormsAnchor) (differ, refused []string) {
	file := &ruleJFile{path: path, m: m, anchor: anchor}
	var refusal string
	if file.before, refusal = decodeLawFile(path, before); refusal != "" {
		refused = append(refused, refusal)
	}
	if file.after, refusal = decodeLawFile(path, after); refusal != "" {
		refused = append(refused, refusal)
	}
	if len(refused) > 0 {
		return nil, refused
	}
	file.projected = file.projectPathForms(file.before)
	for i, edit := range m.edits {
		if edit.file != path {
			continue
		}
		if refusal := file.applyEdit(i, edit); refusal != "" {
			refused = append(refused, refusal)
		}
	}
	if len(refused) > 0 {
		return nil, refused
	}
	return file.compareValues("", file.before, file.projected, file.after), nil
}

// decodeLawFile decodes one side of a rule-J file; a duplicate key at any depth is refused.
func decodeLawFile(path string, data []byte) (any, string) {
	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true))
	v, err := decodeValue(dec)
	if err == nil {
		if _, next := dec.ReadToken(); !errors.Is(next, io.EOF) {
			err = cmp.Or(next, errors.New("more than one top-level value"))
		}
	}
	if d, ok := errors.AsType[duplicateKey](err); ok {
		return nil, path + ": " + d.Error()
	}
	if err != nil {
		return nil, path + ": not JSON: " + err.Error()
	}
	return v, ""
}

// pathForms applies the path forms to one whole string value of the file.
func (f *ruleJFile) pathForms(value string) string {
	return applyPathForms(f.path, value, f.m, f.anchor.module, f.anchor.trackedBefore)
}

// projectPathForms copies a decoded value with the path forms applied to every string value and,
// in tools/importcheck/rules.json only, to every object key.
func (f *ruleJFile) projectPathForms(v any) any {
	switch v := v.(type) {
	case string:
		return f.pathForms(v)
	case []any:
		projected := make([]any, len(v))
		for k, element := range v {
			projected[k] = f.projectPathForms(element)
		}
		return projected
	case *jsonObject:
		projected := &jsonObject{vals: map[string]any{}}
		for _, key := range v.keys {
			projectedKey := key
			if f.path == importRulesFile {
				projectedKey = f.pathForms(key)
			}
			projected.keys = append(projected.keys, projectedKey)
			projected.vals[projectedKey] = f.projectPathForms(v.vals[key])
		}
		return projected
	}
	return v
}

// applyEdit applies edits[i] to the projection: its pointer names a string value of the before
// side, from occurs there once (on its line when given), the after side changed that value, the
// path forms alone do not make the change, and the edited value passes the token rule or follows a
// test the map takes elsewhere (followsItsTest). It returns the refusal, or "" when the edit is
// applied.
func (f *ruleJFile) applyEdit(i int, edit lawEdit) string {
	if edit.isInt {
		return f.applyIntegerEdit(i, edit)
	}
	notFound := fmt.Sprintf(`edits[%d]: "%s" not found in %s %s`, i, edit.from, f.path, edit.pointer)
	steps, found := resolveLawPointer(f.before, edit.pointer)
	if !found {
		return notFound
	}
	original, isString := lawValueAt(f.before, steps).(string)
	if !isString {
		return notFound
	}
	start, count := locateInLawValue(original, edit.from, edit.line)
	switch afterValue, _ := lawValueAtIfAny(f.after, steps); {
	case count == 0:
		return notFound
	case afterValue == any(original):
		return fmt.Sprintf("edits[%d]: listed but %s %s is unchanged", i, f.path, edit.pointer)
	case count > 1:
		return fmt.Sprintf(`edits[%d]: "%s" occurs %d times in %s %s; give its line`, i, edit.from, count, f.path,
			edit.pointer)
	case f.pathForms(original) == replaceAt(original, start, edit.from, edit.to):
		return fmt.Sprintf("edits[%d]: the path forms already make this change", i)
	}
	current, _ := lawValueAt(f.projected, steps).(string)
	if start, count = locateInLawValue(current, edit.from, edit.line); count != 1 {
		return notFound
	}
	edited := replaceAt(current, start, edit.from, edit.to)
	if refusal := f.tokenRefusal(i, edit, current, edited); refusal != "" {
		return refusal
	}
	f.projected = setLawValue(f.projected, steps, edited)
	return ""
}

// tokenRefusal refuses edits[i], which makes edited of the value current, when the token rule does not pass it and it
// does not follow a test either.
func (f *ruleJFile) tokenRefusal(i int, edit lawEdit, current, edited string) string {
	reason, ok := applyTokenRule(current, edited, renamePairs(f.m))
	if ok || followsItsTest(f.m, f.before, edit) {
		return ""
	}
	return fmt.Sprintf(`edits[%d]: "%s" → "%s" is not a rename under this map (%s)`, i, edit.from, edit.to, reason)
}

// locateInLawValue returns the start of from's first occurrence in value (counting only those
// starting on the 1-based line within value when line > 0) and the number of such occurrences.
func locateInLawValue(value, from string, line int) (start, count int) {
	for offset := 0; offset <= len(value); {
		k := strings.Index(value[offset:], from)
		if k < 0 {
			break
		}
		if line == 0 || strings.Count(value[:offset+k], "\n")+1 == line {
			if count == 0 {
				start = offset + k
			}
			count++
		}
		offset += k + 1
	}
	return start, count
}

// replaceAt replaces the from at start in value with to.
func replaceAt(value string, start int, from, to string) string {
	return value[:start] + to + value[start+len(from):]
}

// resolveLawPointer resolves an RFC 6901 pointer in v to the positions it passes: an object key's
// index in source order or an array index. false when the pointer names no value.
func resolveLawPointer(v any, pointer string) ([]int, bool) {
	if pointer == "" {
		return nil, true
	}
	tokens, ok := strings.CutPrefix(pointer, "/")
	if !ok {
		return nil, false
	}
	var steps []int
	for token := range strings.SplitSeq(tokens, "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		position, ok := lawChildPosition(v, token)
		if !ok {
			return nil, false
		}
		steps = append(steps, position)
		v = lawValueAt(v, []int{position})
	}
	return steps, true
}

// lawChildPosition is the position of one pointer token in an object or an array.
func lawChildPosition(v any, token string) (int, bool) {
	switch v := v.(type) {
	case *jsonObject:
		position := slices.Index(v.keys, token)
		return position, position >= 0
	case []any:
		position, err := strconv.Atoi(token)
		isIndex := err == nil && strconv.Itoa(position) == token && position >= 0 && position < len(v)
		return position, isIndex
	}
	return 0, false
}

// lawValueAt follows positions resolved on a value of the same shape.
func lawValueAt(v any, steps []int) any {
	value, _ := lawValueAtIfAny(v, steps)
	return value
}

// lawValueAtIfAny follows positions in v; false when v has no value there.
func lawValueAtIfAny(v any, steps []int) (any, bool) {
	for _, position := range steps {
		switch container := v.(type) {
		case *jsonObject:
			if position >= len(container.keys) {
				return nil, false
			}
			v = container.vals[container.keys[position]]
		case []any:
			if position >= len(container) {
				return nil, false
			}
			v = container[position]
		default:
			return nil, false
		}
	}
	return v, true
}

// setLawValue sets the value at positions resolved on root's shape and returns the root.
func setLawValue(root any, steps []int, value any) any {
	if len(steps) == 0 {
		return value
	}
	position := steps[len(steps)-1]
	switch container := lawValueAt(root, steps[:len(steps)-1]).(type) {
	case *jsonObject:
		container.vals[container.keys[position]] = value
	case []any:
		container[position] = value
	}
	return root
}

// compareValues returns one differ line per value under pointer where after differs from the
// projection, descending while both are objects with the same keys in the same order or arrays of
// one length.
func (f *ruleJFile) compareValues(pointer string, before, projected, after any) (differ []string) {
	projectedJSON, afterJSON := appendLawJSON(nil, projected), appendLawJSON(nil, after)
	if bytes.Equal(projectedJSON, afterJSON) {
		return nil
	}
	projectedObject, isObject := projected.(*jsonObject)
	afterObject, bothObjects := after.(*jsonObject)
	if isObject && bothObjects && slices.Equal(projectedObject.keys, afterObject.keys) {
		beforeObject, _ := before.(*jsonObject)
		for k, key := range projectedObject.keys {
			token := strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
			differ = append(differ, f.compareValues(pointer+"/"+token, beforeObject.vals[beforeObject.keys[k]],
				projectedObject.vals[key], afterObject.vals[key])...)
		}
		return differ
	}
	projectedArray, isArray := projected.([]any)
	afterArray, bothArrays := after.([]any)
	if isArray && bothArrays && len(projectedArray) == len(afterArray) {
		beforeArray, _ := before.([]any)
		for k := range projectedArray {
			differ = append(differ, f.compareValues(pointer+"/"+strconv.Itoa(k), beforeArray[k], projectedArray[k],
				afterArray[k])...)
		}
		return differ
	}
	return []string{fmt.Sprintf("%s: %s: %s → %s, want %s", f.path, pointer, appendLawJSON(nil, before), afterJSON,
		projectedJSON)}
}

// appendLawJSON appends v as compact JSON: object keys in source order, numbers as written.
func appendLawJSON(dst []byte, v any) []byte {
	switch v := v.(type) {
	case nil:
		return append(dst, "null"...)
	case bool:
		return strconv.AppendBool(dst, v)
	case jsonNumber:
		return append(dst, v...)
	case string:
		quoted, _ := jsontext.AppendQuote(dst, v) // decoded JSON strings are valid UTF-8
		return quoted
	case []any:
		return appendLawJSONArray(dst, v)
	case *jsonObject:
		return appendLawJSONObject(dst, v)
	}
	return dst
}

func appendLawJSONArray(dst []byte, array []any) []byte {
	dst = append(dst, '[')
	for k, element := range array {
		if k > 0 {
			dst = append(dst, ',')
		}
		dst = appendLawJSON(dst, element)
	}
	return append(dst, ']')
}

func appendLawJSONObject(dst []byte, object *jsonObject) []byte {
	dst = append(dst, '{')
	for k, key := range object.keys {
		if k > 0 {
			dst = append(dst, ',')
		}
		dst = append(appendLawJSON(dst, key), ':')
		dst = appendLawJSON(dst, object.vals[key])
	}
	return append(dst, '}')
}

// applyIntegerEdit applies a schema-2 integer edit of a min_wants floor: the before value at the pointer is the number
// fromInt, which the projection sets to toInt. No token rule applies, there being no text.
func (f *ruleJFile) applyIntegerEdit(i int, edit lawEdit) string {
	held := "nothing"
	steps, found := resolveLawPointer(f.before, edit.pointer)
	if found {
		held = string(appendLawJSON(nil, lawValueAt(f.before, steps)))
	}
	if held != strconv.Itoa(edit.fromInt) {
		return fmt.Sprintf("edits[%d]: %s %s holds %s, not %d", i, f.path, edit.pointer, held, edit.fromInt)
	}
	f.projected = setLawValue(f.projected, steps, jsonNumber(strconv.Itoa(edit.toInt)))
	return ""
}

// lawFilePath is the law file, whose instruments' floors pair with the registry rows' (minWantsPairRefusals).
const lawFilePath = "gate/law.json"

// floorMove is one integer min_wants edit as the pairing reads it: the file, the registry row whose floor it moves,
// and the two values.
type floorMove struct {
	file, row string
	from, to  int
}

// minWantsPairRefusals pairs a map's integer edits: each min_wants edit of a gate/registry.json row moves with an equal
// edit of the min_wants of the gate/law.json instrument whose row is that row's id, and the reverse. The files are the
// before side's; an edit whose row cannot be read is left to rule J's own refusal.
func minWantsPairRefusals(beforeRegistry, beforeLaw []byte, edits []lawEdit) []string {
	rowKey := map[string]string{registryPath: "id", lawFilePath: "row"}
	docs := map[string]any{}
	docs[registryPath], _ = decodeLawFile(registryPath, beforeRegistry)
	docs[lawFilePath], _ = decodeLawFile(lawFilePath, beforeLaw)
	moves := make([]floorMove, len(edits))
	held := map[floorMove]bool{}
	for i, e := range edits {
		steps, found := resolveLawPointer(docs[e.file], e.pointer)
		if !e.isInt || rowKey[e.file] == "" || !found || len(steps) == 0 {
			continue
		}
		owner, _ := lawValueAt(docs[e.file], steps[:len(steps)-1]).(*jsonObject)
		if owner == nil {
			continue
		}
		row, _ := owner.vals[rowKey[e.file]].(string)
		moves[i] = floorMove{file: e.file, row: row, from: e.fromInt, to: e.toInt}
		held[moves[i]] = true
	}
	return unpairedFloorMoves(moves, held)
}

// unpairedFloorMoves refuses each move whose twin in the other floor file is not held.
func unpairedFloorMoves(moves []floorMove, held map[floorMove]bool) []string {
	other := map[string]string{registryPath: lawFilePath, lawFilePath: registryPath}
	var refused []string
	for i, mv := range moves {
		if mv.file == "" {
			continue
		}
		twin := floorMove{file: other[mv.file], row: mv.row, from: mv.from, to: mv.to}
		if !held[twin] {
			refused = append(refused, fmt.Sprintf("edits[%d]: min_wants of row %s moves %d → %d in %s and not in %s",
				i, mv.row, mv.from, mv.to, mv.file, twin.file))
		}
	}
	return refused
}
