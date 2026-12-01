package main

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// pythonStringsOutsideDocstrings is the body (the source text between the quotes) of each string token of the Python
// source src that is not a docstring, in source order; comments are never strings. A docstring is a str literal that
// is alone on the first logical line of the module or of a def or class body; a string the reader is not sure of
// counts as a string, so a path named in it is read by the code (FIX-ROUND F-MD-PY).
func pythonStringsOutsideDocstrings(src []byte) []string {
	source := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(string(src), byteOrderMark))
	var bodies []string
	for _, str := range readPythonStrings(source) {
		if !str.docstring {
			bodies = append(bodies, str.body)
		}
	}
	return bodies
}

// byteOrderMark may open a Python file; it is no part of its source.
const byteOrderMark = "\ufeff"

// pythonString is one string token of a Python file: its whole source text (prefix and quotes included), the text
// between its quotes, its byte offset in the file, the 1-based line it starts on, and whether it is a docstring.
type pythonString struct {
	text, body   string
	offset, line int
	docstring    bool
}

// pythonStringTokens is every string token of the Python file src, docstrings included, an f-string as one token, in
// source order. A file holding a carriage return gives none: its line ends are not the reader's.
func pythonStringTokens(src []byte) []pythonString {
	source, marked := strings.CutPrefix(string(src), byteOrderMark)
	if strings.Contains(source, "\r") {
		return nil
	}
	tokens := readPythonStrings(source)
	line, counted := 1, 0
	for i := range tokens {
		line += strings.Count(source[counted:tokens[i].offset], "\n")
		counted = tokens[i].offset
		tokens[i].line = line
		if marked {
			tokens[i].offset += len(byteOrderMark)
		}
	}
	return tokens
}

// readPythonStrings reads every string token of source, its offset in it; the line is left to the caller.
func readPythonStrings(source string) []pythonString {
	reader := pythonReader{src: source}
	for reader.at < len(source) {
		reader.readNext()
	}
	reader.endLogicalLine()
	return reader.strings
}

// pythonToken is one token of a logical line: a string, a name or number, or one operator byte.
type pythonToken struct {
	text     string // empty for a string
	isString bool
	literal  pythonString // the string, when isString
	isText   bool         // a str literal: no b, f or t in its prefix
}

// pythonReader reads Python source as logical lines: a newline inside brackets or after a backslash does not end one.
type pythonReader struct {
	src            string
	at, depth      int
	line, previous []pythonToken
	strings        []pythonString
}

// readNext reads one token, comment, newline or spacing byte at the reader's place.
func (r *pythonReader) readNext() {
	c := r.src[r.at]
	switch {
	case c == '#':
		r.at = endOfLine(r.src, r.at)
	case strings.HasPrefix(r.src[r.at:], "\\\n"):
		r.at += 2
	case c == '\n':
		r.at++
		if r.depth == 0 {
			r.endLogicalLine()
		}
	case strings.IndexByte(" \t\f", c) >= 0:
		r.at++
	case isPythonQuote(c):
		r.readString("", r.at)
	case isPythonNameByte(c):
		r.readName()
	default:
		r.readOperator(c)
	}
}

// readName reads a name, keyword or number, or the string it is the prefix of.
func (r *pythonReader) readName() {
	start := r.at
	for r.at < len(r.src) && isPythonNameByte(r.src[r.at]) {
		r.at++
	}
	name := r.src[start:r.at]
	if prefix := strings.ToLower(name); r.at < len(r.src) && isPythonQuote(r.src[r.at]) &&
		slices.Contains([]string{"r", "u", "b", "f", "t", "br", "rb", "fr", "rf", "tr", "rt"}, prefix) {
		r.readString(prefix, start)
		return
	}
	r.line = append(r.line, pythonToken{text: name})
}

// readOperator reads one operator byte, counting the open brackets.
func (r *pythonReader) readOperator(c byte) {
	switch c {
	case '(', '[', '{':
		r.depth++
	case ')', ']', '}':
		r.depth = max(0, r.depth-1)
	}
	r.line = append(r.line, pythonToken{text: string(c)})
	r.at++
}

// readString reads the string whose opening quote is at the reader's place and whose prefix starts at first.
func (r *pythonReader) readString(prefix string, first int) {
	quote := r.src[r.at : r.at+1]
	if triple := strings.Repeat(quote, 3); strings.HasPrefix(r.src[r.at:], triple) {
		quote = triple
	}
	start := r.at + len(quote)
	end := pythonStringEnd(r.src, start, quote)
	if len(quote) == 1 && strings.ContainsAny(prefix, "ft") {
		end = pythonFieldStringEnd(r.src, start, quote[0])
	}
	r.at = end
	if strings.HasPrefix(r.src[end:], quote) {
		r.at += len(quote)
	}
	r.line = append(r.line, pythonToken{isString: true, isText: !strings.ContainsAny(prefix, "bft"),
		literal: pythonString{text: r.src[first:r.at], body: r.src[start:end], offset: first}})
}

// endLogicalLine keeps the strings of the logical line just read, the docstring it may be marked as one.
func (r *pythonReader) endLogicalLine() {
	if len(r.line) == 0 {
		return
	}
	isDocstring := len(r.line) == 1 && r.line[0].isText && (len(r.previous) == 0 || isPythonBodyHeader(r.previous))
	for _, token := range r.line {
		if token.isString {
			token.literal.docstring = isDocstring
			r.strings = append(r.strings, token.literal)
		}
	}
	r.previous, r.line = r.line, nil
}

// isPythonBodyHeader reports a logical line that opens a def or class body on the lines below it.
func isPythonBodyHeader(line []pythonToken) bool {
	opens := func(words ...string) bool {
		return len(line) > len(words) && slices.EqualFunc(line[:len(words)], words, func(t pythonToken, word string) bool {
			return !t.isString && t.text == word
		})
	}
	last := line[len(line)-1]
	return !last.isString && last.text == ":" && (opens("def") || opens("class") || opens("async", "def"))
}

// pythonStringEnd is where the body of the string starting at start ends: at its closing quote, at the end of its
// line when a one-line string stays open, or at the end of the source.
func pythonStringEnd(src string, start int, quote string) int {
	for at := start; at < len(src); at++ {
		switch {
		case strings.HasPrefix(src[at:], quote), src[at] == '\n' && len(quote) == 1:
			return at
		case src[at] == '\\':
			at++
		}
	}
	return len(src)
}

// pythonFieldStringEnd is pythonStringEnd for a one-line f- or t-string, whose {} fields hold quotes of their own.
func pythonFieldStringEnd(src string, start int, quote byte) int {
	fields, at := 0, start
	for ; at < len(src) && src[at] != '\n'; at++ {
		c := src[at]
		switch {
		case c == '\\':
			at++
		case fields == 0 && c == quote:
			return at
		case fields > 0 && isPythonQuote(c):
			at = nestedPythonStringEnd(src, at)
		case fields == 0 && strings.HasPrefix(src[at:], "{{"):
			at++
		default:
			fields = max(0, fields+fieldStep(c))
		}
	}
	return min(at, len(src))
}

// fieldStep is the change c makes to the number of open f-string fields.
func fieldStep(c byte) int {
	switch c {
	case '{':
		return 1
	case '}':
		return -1
	}
	return 0
}

// nestedPythonStringEnd is the closing quote of the string a field of an f-string opens at start, or start itself
// when the string does not close on its line (a fill character of a format spec).
func nestedPythonStringEnd(src string, start int) int {
	if end := pythonStringEnd(src, start+1, src[start:start+1]); end < len(src) && src[end] == src[start] {
		return end
	}
	return start
}

// endOfLine is the offset of the newline ending the line that holds start, or the end of the source.
func endOfLine(src string, start int) int {
	if length := strings.IndexByte(src[start:], '\n'); length >= 0 {
		return start + length
	}
	return len(src)
}

// isPythonNameByte is a byte of a Python name or number: a word byte, or any byte of a non-ASCII character.
func isPythonNameByte(c byte) bool { return isWordByte(c) || c >= utf8.RuneSelf }

// isPythonQuote is a byte that opens a Python string.
func isPythonQuote(c byte) bool { return c == '"' || c == '\'' }
