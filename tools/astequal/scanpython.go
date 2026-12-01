package main

import (
	"bytes"
	"slices"
	"strings"
)

// The leftover scan's Python segments (design note §2.10): the bare old spelling is searched in a Python file's string
// constants only, the qualified and distinctive needles in its whole text.

// pythonSegments splits a Python file into its string constants (bare) and the text between them, code and comments
// (not bare). A file the string reader cannot read is searched as any other text file, by textLineSegments.
func pythonSegments(body []byte) []leftoverSegment {
	constants, ok := pythonConstants(body)
	if !ok {
		return textLineSegments(body)
	}
	var segs []leftoverSegment
	end := 0
	for _, c := range append(constants, byteRange{len(body), len(body)}) {
		if end < c.start {
			segs = append(segs, leftoverSegment{text: string(body[end:c.start]), offset: end})
		}
		if c.start < c.end {
			segs = append(segs, leftoverSegment{text: string(body[c.start:c.end]), offset: c.start, bare: true})
		}
		end = c.end
	}
	return segs
}

// pythonConstants is where the string constants of a Python file lie, in source order; ok is false when the string
// reader cannot read the file: it holds a carriage return, or a string token it reads is left open.
func pythonConstants(body []byte) (constants []byteRange, ok bool) {
	if bytes.IndexByte(body, '\r') >= 0 {
		return nil, false
	}
	for _, str := range pythonStringTokens(body) {
		if isOpenPythonString(str) {
			return nil, false
		}
		constants = append(constants, pythonTokenConstants(str)...)
	}
	return constants, true
}

// isOpenPythonString reports a string token without its closing quotes: the text around its body is then the prefix
// and one or three quotes, not two or six.
func isOpenPythonString(str pythonString) bool {
	prefix := strings.IndexAny(str.text, `"'`)
	return (len(str.text)-prefix-len(str.body))%2 != 0
}

// pythonTokenConstants is where the constant text of a string token lies: the token after its prefix, quotes
// included; of an f-string, the parts of it outside its replacement fields' code. An f-string whose fields cannot be
// read is constant as a whole, and so is a t-string (the text of its fields is kept at run time).
func pythonTokenConstants(str pythonString) []byteRange {
	prefix := strings.IndexAny(str.text, `"'`)
	start := str.offset + prefix
	fields := pythonFieldReader{src: str.text[prefix:], raw: strings.ContainsAny(str.text[:prefix], "rR")}
	if !strings.ContainsAny(str.text[:prefix], "fF") || !fields.readConstant(false) {
		return []byteRange{{start, str.offset + len(str.text)}}
	}
	for i := range fields.constants {
		fields.constants[i].start += start
		fields.constants[i].end += start
	}
	return fields.constants
}

// pythonFieldReader reads an f-string without its prefix (src, quotes included): its constant parts, in order.
type pythonFieldReader struct {
	src       string
	raw       bool
	at        int
	constants []byteRange
}

// keep adds the text from start to end to the constant parts, when it is not empty.
func (r *pythonFieldReader) keep(start, end int) {
	if start < end {
		r.constants = append(r.constants, byteRange{start, end})
	}
}

// readConstant reads constant text and the fields in it to the end of src, or, in a field's format spec, to the brace
// closing that field; it reports whether every field could be read.
func (r *pythonFieldReader) readConstant(inSpec bool) bool {
	start := r.at
	for r.at < len(r.src) {
		switch length := r.escapeLength(inSpec); {
		case length > 0:
			r.at += length
		case inSpec && r.src[r.at] == '}':
			r.keep(start, r.at)
			return true
		case r.src[r.at] == '{':
			r.keep(start, r.at)
			if !r.readField() {
				return false
			}
			start = r.at
		default:
			r.at++
		}
	}
	r.keep(start, r.at)
	return !inSpec
}

// escapeLength is the length of the escape at the reader's place that holds a brace or hides one: a doubled brace
// (not in a format spec), a doubled backslash, a \N{…} character name; 0 when there is none.
func (r *pythonFieldReader) escapeLength(inSpec bool) int {
	rest := r.src[r.at:]
	switch {
	case !inSpec && (strings.HasPrefix(rest, "{{") || strings.HasPrefix(rest, "}}")):
		return 2
	case !r.raw && strings.HasPrefix(rest, `\\`):
		return 2
	case !r.raw && strings.HasPrefix(rest, `\N{`):
		return strings.IndexByte(rest, '}') + 1
	}
	return 0
}

// readField reads the replacement field whose opening brace is at the reader's place and reports whether it is
// closed. Its constant parts are keepFieldCode's and those of its format spec.
func (r *pythonFieldReader) readField() bool {
	start := r.at + 1
	code := pythonReader{src: r.src, at: start, depth: 1} // in the field's brace no newline ends a logical line
	for code.at < len(r.src) && code.depth > 0 && (code.depth > 1 || strings.IndexByte("}:", r.src[code.at]) < 0) {
		code.readNext()
	}
	if code.at >= len(r.src) || code.depth == 0 {
		return false
	}
	r.keepFieldCode(start, code)
	r.at = code.at + 1
	if r.src[code.at] == '}' {
		return true
	}
	closed := r.readConstant(true)
	r.at++
	return closed
}

// keepFieldCode adds the strings in a field's code, read from start; the code itself when the field is self-documenting
// (f"{x=}" prints "x=").
func (r *pythonFieldReader) keepFieldCode(start int, code pythonReader) {
	if isSelfDocumentingField(code.line) {
		r.keep(start, code.at)
		return
	}
	for _, token := range code.line {
		if token.isString {
			r.constants = append(r.constants, pythonTokenConstants(token.literal)...)
		}
	}
}

// isSelfDocumentingField reports a field's code that ends in '=', a conversion (!r) after it left out.
func isSelfDocumentingField(code []pythonToken) bool {
	if last := len(code) - 1; last > 0 && code[last-1].text == "!" && !code[last].isString {
		code = code[:last-1]
	}
	return len(code) > 0 && code[len(code)-1].text == "="
}

// pythonHasIdentifier reports a whole-word occurrence of name in a Python file's code outside quotes and '#'
// comments, line by line (textLineParts' approximation: a triple-quoted string spanning lines is read as code, so
// it can only make a spelling non-distinctive).
func pythonHasIdentifier(body []byte, name string) bool {
	for line := range strings.SplitSeq(string(body), "\n") {
		code, spans := textLineParts(line)
		for _, at := range wordOccurrences(code, name) {
			if !slices.ContainsFunc(spans, func(s byteRange) bool { return s.start <= at && at < s.end }) {
				return true
			}
		}
	}
	return false
}
