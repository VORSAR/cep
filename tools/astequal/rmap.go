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

// renameMap is one commit's rename map, docs/sprints/s1-1c-12-renames/<lane>-<n>.json (design note §1.2), loaded
// and validated by loadMap (§1.3). An absent list is nil.
type renameMap struct {
	schema   int
	commit   string
	goNames  []goRename
	pyNames  []pyRename
	files    []pathMove
	packages []pathMove
	literals []literalEdit
	edits    []lawEdit
	kept     []keptString
	scan     []string
	text     []textFile
	checked  []string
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

// literalEdit is one literals[] entry; line is 0 when absent.
type literalEdit struct {
	file     string
	line     int
	from, to string
}

// lawEdit is one edits[] entry; line is 0 when absent.
type lawEdit struct {
	file, net, field, pointer    string
	hasNet, hasField, hasPointer bool
	line                         int
	from, to                     string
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

// mapLists are the map's list keys in the order of §1.2; checked and scan are lists of strings.
var mapLists = []string{"go", "py", "files", "packages", "literals", "edits", "kept", "scan", "text", "checked"}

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

// loadMap parses and validates a rename map; every error is "map <name>: <message>" (§1.3).
func loadMap(name string, data []byte) (*renameMap, error) {
	m, msg := parseMap(data)
	if msg != "" {
		return nil, fmt.Errorf("map %s: %s", name, msg)
	}
	return m, nil
}

// parseMap applies §1.3's rules in order; the first failing rule's message is returned.
func parseMap(data []byte) (*renameMap, string) {
	top, msg := decodeMap(data)
	if msg != "" {
		return nil, msg
	}
	for _, rule := range []func(*jsonObject) string{topKeysRefusal, commitRefusal, listsRefusal} {
		if msg := rule(top); msg != "" {
			return nil, msg
		}
	}
	m := convertMap(top)
	rules := []func(*renameMap) string{nothingToRenameRefusal, languageRefusal, identifiersRefusal, noOpRefusal,
		oneToOneRefusal, exportednessRefusal, pathsRefusal, literalsRefusal, editsRefusal, textRefusal}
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

// topKeysRefusal is rule 2.
func topKeysRefusal(top *jsonObject) string {
	for _, k := range top.keys {
		if k != "schema" && k != "commit" && !slices.Contains(mapLists, k) {
			return fmt.Sprintf("unknown key %q", k)
		}
	}
	if n, ok := top.vals["schema"].(jsonNumber); !ok || n != "1" {
		return "schema must be 1"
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
			if msg := entryRefusal(list, e); msg != "" {
				return fmt.Sprintf("%s[%d]: %s", list, i, msg)
			}
		}
	}
	return ""
}

func entryRefusal(list string, v any) string {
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
	required, optional := entrySchema(list, e)
	if list == "kept" && required[1] == "net" && e.has("line") {
		return "a nets.json kept names net, field and index, not a line"
	}
	return entryKeysRefusal(e, required, optional)
}

// entryKeysRefusal refuses, in turn, an entry's unknown key (in source order), its missing required key (in §1.2's
// order), then its value of the wrong type (in source order).
func entryKeysRefusal(e *jsonObject, required, optional []string) string {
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
		if msg := valueTypeRefusal(k, e.vals[k]); msg != "" {
			return msg
		}
	}
	return ""
}

// entrySchema returns a list entry's required and optional keys (§1.2); kept has a source and a nets.json form.
func entrySchema(list string, e *jsonObject) (required, optional []string) {
	switch list {
	case "go":
		return []string{"pkg", "object", "to"}, []string{"unexport"}
	case "py":
		return []string{"module", "object", "to"}, nil
	case "files", "packages":
		return []string{"from", "to"}, nil
	case "literals":
		return []string{"file", "from", "to"}, []string{"line"}
	case "edits":
		return []string{"file", "from", "to"}, []string{"net", "field", "pointer", "line"}
	case "text":
		return []string{"file", "test", "why"}, []string{"flag"}
	}
	if e.stringAt("file") == netsFile {
		return []string{"file", "net", "field", "index", "context"}, nil
	}
	return []string{"file", "line", "index", "text"}, nil
}

// valueTypeRefusal refuses one entry value of the wrong JSON type; line and index are refused by rules 11 and 12.
func valueTypeRefusal(k string, v any) string {
	switch k {
	case "unexport":
		if v != true {
			return "unexport must be true when present"
		}
	case "line", "index":
	default:
		if _, ok := v.(string); !ok {
			return k + " must be a string"
		}
	}
	return ""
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
		schema: 1, commit: top.stringAt("commit"), scan: top.stringListAt("scan"),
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
		})
	}
	for _, v := range top.listAt("edits") {
		e := v.(*jsonObject)
		m.edits = append(m.edits, lawEdit{file: e.stringAt("file"), net: e.stringAt("net"), field: e.stringAt("field"),
			pointer: e.stringAt("pointer"), hasNet: e.has("net"), hasField: e.has("field"), hasPointer: e.has("pointer"),
			line: e.intAt("line", 1), from: e.stringAt("from"), to: e.stringAt("to")})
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
