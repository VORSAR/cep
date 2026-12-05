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
	"unicode/utf8"
)

// renameMap is one commit's rename map, a file of a mapDirs directory (schema 1 under docs/sprints/s1-1c-12-renames/,
// 2 under docs/sprints/s1-1c-13-renames/), loaded and validated by loadMap. An absent list is nil; moves, merges,
// removed, changed and reshapes are schema 2's.
type renameMap struct {
	schema       int
	path, commit string // path: where the adapter loaded the map from ("" for a map a test builds)
	goNames      []goRename
	pyNames      []pyRename
	files        []pathMove
	packages     []pathMove
	literals     []literalEdit
	edits        []lawEdit
	kept         []keptString
	scan         []string
	text         []textFile
	checked      []string
	moves        []testMove
	merges       []testMerge
	removed      []removedTest
	changed      []changedTest
	reshapes     []testReshape
}

// objectPath is a parsed object, <scope>[#<local>[@<ordinal>][.<member>…]]: row.put#what has the scope [row put] and
// the local what; drain#n@2 the scope [drain], the local n and the ordinal 2; encode#field.name the scope [encode],
// the local field and the member [name].
type objectPath struct {
	scope       []string // the dotted elements before '#'
	hasLocal    bool     // the object has a #local part
	local       string   // the local's spelling, without its @ordinal
	ordinal     int      // the local's @k; 0 when absent, -1 when not a declaration ordinal
	ordinalText string   // the text after '@', for the message
	member      []string // the member path after the local; nil when the object has no local
}

// goRename is one go[] entry.
type goRename struct {
	pkg, object string
	path        objectPath
	to          string
	unexport    bool
}

// pyRename is one py[] entry.
type pyRename struct {
	module, object string
	path           objectPath
	to             string
}

// pathMove is one files[] or packages[] entry.
type pathMove struct{ from, to string }

// literalEdit is one literals[] entry; line is 0 when absent; tests (schema 2) are the test ids that run it, nil
// when absent.
type literalEdit struct {
	file     string
	line     int
	from, to string
	tests    []string
}

// lawEdit is one edits[] entry; line is 0 when absent. An integer edit (schema 2, a min_wants floor) has isInt set
// and its values in fromInt and toInt, from and to empty.
type lawEdit struct {
	file, net, field, pointer    string
	hasNet, hasField, hasPointer bool
	line                         int
	from, to                     string
	fromInt, toInt               int
	isInt                        bool
}

// keptString is one kept[] entry: a source form {file, line, index, text} or a gate/nets.json form {file, net,
// field, index, context}.
type keptString struct {
	file                string
	line, index         int
	text                string
	net, field, context string
}

// textFile is one text[] entry; flag defaults to -update.
type textFile struct{ file, test, flag, why string }

const netsFile = "gate/nets.json"

// mapLists are the map's list keys in schema order, schema 1's then schema 2's (v2Lists); checked and scan are lists
// of strings.
var mapLists = []string{"go", "py", "files", "packages", "literals", "edits", "kept", "scan", "text", "checked",
	"moves", "merges", "removed", "changed", "reshapes"}

// jsonObject is a decoded JSON object with its keys in source order.
type jsonObject struct {
	keys []string
	vals map[string]any
}

// jsonNumber is a JSON number's source text.
type jsonNumber string

// duplicateKey is the decode error for a repeated object key.
type duplicateKey string

func (d duplicateKey) Error() string { return fmt.Sprintf("duplicate key %q", string(d)) }

// loadMap parses and validates a rename map; every error is "map <name>: <message>".
func loadMap(name string, data []byte) (*renameMap, error) {
	m, msg := parseMap(name, data)
	if msg != "" {
		return nil, fmt.Errorf("map %s: %s", name, msg)
	}
	return m, nil
}

// parseMap applies the map's validation rules 1–13 in order, then a schema-2 map's rules 14–21; the first failing
// rule's message is returned. name places the map: under a mapDirs directory it must carry that directory's schema.
func parseMap(name string, data []byte) (*renameMap, string) {
	top, msg := decodeMap(data)
	if msg != "" {
		return nil, msg
	}
	placed := func(top *jsonObject) string { return mapDirRefusal(name, top) }
	for _, rule := range []func(*jsonObject) string{topKeysRefusal, placed, commitRefusal, listsRefusal} {
		if msg := rule(top); msg != "" {
			return nil, msg
		}
	}
	m := convertMap(top)
	rules := []func(*renameMap) string{nothingToRenameRefusal, languageRefusal, identifiersRefusal, noOpRefusal,
		oneToOneRefusal, exportednessRefusal, pathsRefusal, literalsRefusal, editsRefusal, textRefusal}
	if m.schema == 2 {
		rules = append(rules, testObjectsRefusal, goMovesRefusal, mergesRefusal, pyMovesRefusal, removedRefusal,
			changedRefusal, kindsRefusal, literalTestsRefusal, reshapesRefusal)
	}
	for _, rule := range rules {
		if msg := rule(m); msg != "" {
			return nil, msg
		}
	}
	return m, ""
}

// decodeMap is rule 1: UTF-8 JSON, one top-level object, no duplicate key at any depth.
func decodeMap(data []byte) (*jsonObject, string) {
	if !utf8.Valid(data) {
		return nil, "not JSON: invalid UTF-8"
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true))
	v, err := decodeValue(dec)
	if err == nil {
		if _, next := dec.ReadToken(); !errors.Is(next, io.EOF) {
			err = cmp.Or(next, errors.New("more than one top-level value"))
		}
	}
	if d, ok := errors.AsType[duplicateKey](err); ok {
		return nil, d.Error()
	}
	if err != nil {
		return nil, "not JSON: " + err.Error()
	}
	top, ok := v.(*jsonObject)
	if !ok {
		return nil, "the top level is not an object"
	}
	return top, ""
}

func decodeValue(dec *jsontext.Decoder) (any, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch tok.Kind() {
	case '{':
		return decodeObject(dec)
	case '[':
		return decodeArray(dec)
	case '"':
		return tok.String(), nil
	case '0':
		return jsonNumber(tok.String()), nil
	case 't', 'f':
		return tok.Bool(), nil
	}
	return nil, nil
}

func decodeObject(dec *jsontext.Decoder) (*jsonObject, error) {
	obj := &jsonObject{vals: map[string]any{}}
	for dec.PeekKind() != '}' {
		key, err := dec.ReadToken()
		if err != nil {
			return nil, err
		}
		k := key.String()
		if _, dup := obj.vals[k]; dup {
			return nil, duplicateKey(k)
		}
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		obj.keys = append(obj.keys, k)
		obj.vals[k] = v
	}
	_, err := dec.ReadToken()
	return obj, err
}

func decodeArray(dec *jsontext.Decoder) ([]any, error) {
	arr := []any{}
	for dec.PeekKind() != ']' {
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
	}
	_, err := dec.ReadToken()
	return arr, err
}

// topKeysRefusal is rule 2's keys and schema: no unknown key, the schema 1 or 2, and schema 2's lists only under
// schema 2.
func topKeysRefusal(top *jsonObject) string {
	for _, k := range top.keys {
		if k != "schema" && k != "commit" && !slices.Contains(mapLists, k) {
			return fmt.Sprintf("unknown key %q", k)
		}
	}
	schema := schemaOf(top)
	if schema == 0 {
		return "schema must be 1 or 2"
	}
	for _, k := range top.keys {
		if schema == 1 && slices.Contains(v2Lists, k) {
			return k + " needs schema 2"
		}
	}
	return ""
}

// commitRefusal is rule 3.
func commitRefusal(top *jsonObject) string {
	if s, ok := top.vals["commit"].(string); !ok || s == "" || strings.Contains(s, "\n") {
		return "commit must be one non-empty line"
	}
	return ""
}

// listsRefusal is rule 4: each list an array of objects (of strings for scan and checked) with exactly its keys.
func listsRefusal(top *jsonObject) string {
	schema := schemaOf(top)
	for _, list := range mapLists {
		v, ok := top.vals[list]
		if !ok {
			continue
		}
		arr, ok := v.([]any)
		if !ok {
			return list + " must be an array"
		}
		for i, e := range arr {
			if msg := entryRefusal(list, e, schema); msg != "" {
				return fmt.Sprintf("%s[%d]: %s", list, i, msg)
			}
		}
	}
	return ""
}

func entryRefusal(list string, v any, schema int) string {
	if list == "scan" || list == "checked" {
		if _, ok := v.(string); !ok {
			return "not a string"
		}
		return ""
	}
	e, ok := v.(*jsonObject)
	if !ok {
		return "not an object"
	}
	required, optional := entrySchema(list, e, schema)
	if list == "kept" && required[1] == "net" && e.has("line") {
		return "a nets.json kept names net, field and index, not a line"
	}
	return entryKeysRefusal(list, e, required, optional, schema)
}

// entryKeysRefusal refuses, in turn, an entry's unknown key (in source order), its missing required key (in schema
// order), then its value of the wrong type (in source order).
func entryKeysRefusal(list string, e *jsonObject, required, optional []string, schema int) string {
	for _, k := range e.keys {
		if !slices.Contains(required, k) && !slices.Contains(optional, k) {
			return fmt.Sprintf("unknown key %q", k)
		}
	}
	for _, k := range required {
		if !e.has(k) {
			return fmt.Sprintf("missing %q", k)
		}
	}
	for _, k := range e.keys {
		if msg := valueTypeRefusal(list, k, e, schema); msg != "" {
			return msg
		}
	}
	return ""
}

// entryKeys are each list entry's required and optional keys; kept's are entrySchema's.
var entryKeys = map[string][2][]string{
	"go":       {{"pkg", "object", "to"}, {"unexport"}},
	"py":       {{"module", "object", "to"}, nil},
	"files":    {{"from", "to"}, nil},
	"packages": {{"from", "to"}, nil},
	"literals": {{"file", "from", "to"}, {"line"}},
	"edits":    {{"file", "from", "to"}, {"net", "field", "pointer", "line"}},
	"text":     {{"file", "test", "why"}, {"flag"}},
	"moves":    {{"from", "to", "decls"}, {"qualifiers", "copies", "split"}},
	"copies":   {{"from", "to"}, nil},
	"merges":   {{"keep", "drop"}, nil},
	"removed":  {{"id", "what", "proof"}, nil},
	"changed":  {{"id", "finding", "proof"}, {"into"}},
	"reshapes": {{"dir", "from", "to"}, nil},
}

// entrySchema returns a list entry's required and optional keys; kept has a source and a nets.json form, and a
// schema-2 literals entry may name its tests.
func entrySchema(list string, e *jsonObject, schema int) (required, optional []string) {
	switch {
	case list == "literals" && schema == 2:
		return []string{"file", "from", "to"}, []string{"line", "test"}
	case list == "kept" && e.stringAt("file") == netsFile:
		return []string{"file", "net", "field", "index", "context"}, nil
	case list == "kept":
		return []string{"file", "line", "index", "text"}, nil
	}
	keys := entryKeys[list]
	return keys[0], keys[1]
}

func (o *jsonObject) has(k string) bool {
	_, ok := o.vals[k]
	return ok
}

func (o *jsonObject) stringAt(k string) string {
	s, _ := o.vals[k].(string)
	return s
}

// intAt returns an integer value of at least least, 0 when k is absent, -1 when it is not such an integer.
func (o *jsonObject) intAt(k string, least int) int {
	v, ok := o.vals[k]
	if !ok {
		return 0
	}
	s, _ := v.(jsonNumber)
	n, err := strconv.Atoi(string(s))
	if err != nil || n < least {
		return -1
	}
	return n
}

func (o *jsonObject) listAt(k string) []any {
	arr, _ := o.vals[k].([]any)
	return arr
}

func (o *jsonObject) stringListAt(k string) []string {
	var out []string
	for _, v := range o.listAt(k) {
		out = append(out, v.(string))
	}
	return out
}

// convertMap builds the typed map from a top level that passed rules 1 to 4.
func convertMap(top *jsonObject) *renameMap {
	m := &renameMap{
		schema: schemaOf(top), commit: top.stringAt("commit"), scan: top.stringListAt("scan"),
		checked: top.stringListAt("checked"),
	}
	for _, v := range top.listAt("go") {
		e := v.(*jsonObject)
		m.goNames = append(m.goNames, goRename{pkg: e.stringAt("pkg"), object: e.stringAt("object"),
			path: parseObjectPath(e.stringAt("object")), to: e.stringAt("to"), unexport: e.vals["unexport"] == true})
	}
	for _, v := range top.listAt("py") {
		e := v.(*jsonObject)
		m.pyNames = append(m.pyNames, pyRename{module: e.stringAt("module"), object: e.stringAt("object"),
			path: parseObjectPath(e.stringAt("object")), to: e.stringAt("to")})
	}
	m.files = convertMoves(top.listAt("files"))
	m.packages = convertMoves(top.listAt("packages"))
	convertEdits(m, top)
	convertV2Lists(m, top)
	return m
}

func convertMoves(list []any) []pathMove {
	var out []pathMove
	for _, v := range list {
		e := v.(*jsonObject)
		out = append(out, pathMove{from: e.stringAt("from"), to: e.stringAt("to")})
	}
	return out
}

func convertEdits(m *renameMap, top *jsonObject) {
	for _, v := range top.listAt("literals") {
		e := v.(*jsonObject)
		m.literals = append(m.literals, literalEdit{
			file: e.stringAt("file"), line: e.intAt("line", 1), from: e.stringAt("from"), to: e.stringAt("to"),
			tests: e.stringListAt("test"),
		})
	}
	for _, v := range top.listAt("edits") {
		e := v.(*jsonObject)
		edit := lawEdit{file: e.stringAt("file"), net: e.stringAt("net"), field: e.stringAt("field"),
			pointer: e.stringAt("pointer"), hasNet: e.has("net"), hasField: e.has("field"), hasPointer: e.has("pointer"),
			line: e.intAt("line", 1), from: e.stringAt("from"), to: e.stringAt("to")}
		if _, ok := e.vals["from"].(jsonNumber); ok {
			edit.isInt, edit.fromInt, edit.toInt = true, e.intAt("from", 0), e.intAt("to", 0)
		}
		m.edits = append(m.edits, edit)
	}
	for _, v := range top.listAt("kept") {
		e := v.(*jsonObject)
		m.kept = append(m.kept, keptString{file: e.stringAt("file"), line: e.intAt("line", 1), index: e.intAt("index", 0),
			text: e.stringAt("text"), net: e.stringAt("net"), field: e.stringAt("field"), context: e.stringAt("context")})
	}
	for _, v := range top.listAt("text") {
		e := v.(*jsonObject)
		flag := e.stringAt("flag")
		if !e.has("flag") {
			flag = "-update"
		}
		m.text = append(m.text, textFile{
			file: e.stringAt("file"), test: e.stringAt("test"), flag: flag, why: e.stringAt("why"),
		})
	}
}

// parseObjectPath splits an object on '#', the scope on '.', the local part on '.' and its first element on '@'.
func parseObjectPath(object string) objectPath {
	head, tail, hasLocal := strings.Cut(object, "#")
	p := objectPath{scope: strings.Split(head, ".")}
	if !hasLocal {
		return p
	}
	parts := strings.Split(tail, ".")
	local, ordinal, hasOrdinal := strings.Cut(parts[0], "@")
	p.hasLocal, p.local, p.member = true, local, parts[1:]
	if hasOrdinal {
		p.ordinalText, p.ordinal = ordinal, declarationOrdinal(ordinal)
	}
	return p
}

// declarationOrdinal parses k ≥ 1, decimal without leading zeros; -1 when s is not one.
func declarationOrdinal(s string) int {
	if s == "" || s[0] == '0' || strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
		return -1
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

// lastName is the object's last element, the one `to` renames.
func (p objectPath) lastName() string {
	switch {
	case len(p.member) > 0:
		return p.member[len(p.member)-1]
	case p.hasLocal:
		return p.local
	}
	return p.scope[len(p.scope)-1]
}
