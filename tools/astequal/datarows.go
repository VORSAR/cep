package main

import (
	"bytes"
	"encoding/json/jsontext"
	"regexp"
	"slices"
	"strings"
)

// A data file's row goes with the test it names: a move edits the row's package. A row that names a second test, which
// does not go to the same package, says the same of that one, so no edit of the package is right for both.

// addMovedTestPairs adds the differing elements of the two directories of each Go move when edit's literal is the
// first and its line, in the file's bytes before, names a test of the move: a data file's row goes with its test, and
// no other row changes. When the row (dataRow) names a test that does not go with the move, it adds none and returns
// that test and the move's to.
func addMovedTestPairs(edit literalEdit, m *renameMap, before []byte, offset int, pairs map[string][]string) (
	stranger, to string) {
	line := lineHolding(before, offset)
	for _, mv := range m.moves {
		named := slices.ContainsFunc(mv.decls, func(d string) bool {
			o, ok := parseTestObject(d)
			return ok && isRunTestName(o.name) && bytes.Contains(line, []byte(`"`+o.name+`"`))
		})
		if !named || betweenQuotes(edit.from) != mv.from {
			continue
		}
		if stranger := strangerInRow(dataRow(edit.file, before, offset), m, mv); stranger != "" {
			return stranger, mv.to
		}
		addDifferingElements(mv.from, mv.to, "/", func(old, to string) { pairs[old] = append(pairs[old], to) })
	}
	return "", ""
}

// dataRow is the text of the row that holds the byte at offset of a data file: in a JSON file the innermost object,
// array or object member (when a key holds the byte) that names a test, in any other the line.
func dataRow(file string, data []byte, offset int) []byte {
	if strings.HasSuffix(file, ".json") {
		for _, value := range enclosingJSON(data, offset) {
			if len(testsNamedIn(value)) > 0 {
				return value
			}
		}
	}
	return lineHolding(data, offset)
}

// lineHolding is the line of data that holds the byte at offset, its line ending left out.
func lineHolding(data []byte, offset int) []byte {
	line, _, _ := bytes.Cut(data[bytes.LastIndexByte(data[:offset], '\n')+1:], []byte("\n"))
	return line
}

// enclosingJSON are the objects and arrays of the JSON text data that hold the byte at offset, and the object member
// whose key holds it, innermost first; those read so far when data is no JSON.
func enclosingJSON(data []byte, offset int) [][]byte {
	r := jsonReader{dec: jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true)), data: data,
		offset: offset}
	r.value()
	return r.enclosing
}

// jsonReader reads a JSON text for what holds the byte at offset.
type jsonReader struct {
	dec       *jsontext.Decoder
	data      []byte
	offset    int
	enclosing [][]byte
}

// holds reports whether what the reader read since start holds the byte.
func (r *jsonReader) holds(start int) bool {
	return start <= r.offset && r.offset < int(r.dec.InputOffset())
}

// value reads one value whole; false when the text has none.
func (r *jsonReader) value() bool {
	token, err := r.dec.ReadToken()
	if err != nil {
		return false
	}
	switch token.Kind() {
	case '{':
		return r.elements('}', r.member)
	case '[':
		return r.elements(']', r.value)
	}
	return true
}

// elements reads the rest of an object or array just opened, each of its elements by read, up to its closing bracket.
func (r *jsonReader) elements(closing jsontext.Kind, read func() bool) bool {
	start := int(r.dec.InputOffset()) - 1
	for r.dec.PeekKind() != closing {
		if !read() {
			return false
		}
	}
	_, err := r.dec.ReadToken()
	if r.holds(start) {
		r.enclosing = append(r.enclosing, r.data[start:r.dec.InputOffset()])
	}
	return err == nil
}

// member reads an object's next name and its value; false when the text has none.
func (r *jsonReader) member() bool {
	start := int(r.dec.InputOffset())
	if _, err := r.dec.ReadToken(); err != nil {
		return false
	}
	byName := r.holds(start)
	whole := r.value()
	if byName {
		r.enclosing = append(r.enclosing, r.data[start:r.dec.InputOffset()])
	}
	return whole
}

// quotedText is a string of a JSON or a Python text, its quotes included.
var quotedText = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`)

// identifierText is a name as Go and Python spell one.
var identifierText = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// testsNamedIn are the Go tests the strings of text name, alone, in a run pattern or before a subtest's name, in
// order. A string with a space is prose: what it mentions is no test of the row.
func testsNamedIn(text []byte) []string {
	var names []string
	for _, quoted := range quotedText.FindAll(text, -1) {
		if bytes.ContainsAny(quoted, " \t\n") {
			continue
		}
		for _, name := range identifierText.FindAll(quoted, -1) {
			if isRunTestName(string(name)) {
				names = append(names, string(name))
			}
		}
	}
	return names
}

// strangerInRow is the first test the row names that no move of m takes from the directory of mv to that of mv; ""
// when every test of the row goes there.
func strangerInRow(row []byte, m *renameMap, mv testMove) string {
	goes := map[string]bool{}
	for _, other := range m.moves {
		for _, d := range other.decls {
			if o, ok := parseTestObject(d); ok && other.from == mv.from && other.to == mv.to {
				goes[o.name] = true
			}
		}
	}
	names := testsNamedIn(row)
	if i := slices.IndexFunc(names, func(name string) bool { return !goes[name] }); i >= 0 {
		return names[i]
	}
	return ""
}
