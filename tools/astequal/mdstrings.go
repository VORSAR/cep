package main

import (
	"regexp"
	"strconv"
	"strings"
)

// pythonEscape is one backslash sequence of a Python string: the octal, \x, \u and \U forms whole, else the backslash
// and one character.
var pythonEscape = regexp.MustCompile(`\\(?:[0-7]{1,3}|x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8}|(?s:.))`)

// decodedGoString is the value of a Go string token, or the token itself when it does not decode.
func decodedGoString(literal string) string {
	if decoded, err := strconv.Unquote(literal); err == nil {
		return decoded
	}
	return literal
}

// decodedPythonStrings is pythonStringsOutsideDocstrings with each string's escapes decoded as Python does, a raw
// string kept as it stands; an f-string is decoded whole, its fields included.
func decodedPythonStrings(src []byte) []string {
	source := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(string(src), byteOrderMark))
	var values []string
	for _, str := range readPythonStrings(source) {
		if !str.docstring {
			prefix := strings.ToLower(str.text[:strings.IndexAny(str.text, `"'`)])
			values = append(values, decodedPythonBody(str.body, prefix))
		}
	}
	return values
}

// decodedPythonBody is the value of the body of a string with the lower-case prefix; a raw string's body is its value.
func decodedPythonBody(body, prefix string) string {
	if strings.Contains(prefix, "r") {
		return body
	}
	isBytes := strings.Contains(prefix, "b")
	return pythonEscape.ReplaceAllStringFunc(body, func(escape string) string {
		return decodedPythonEscape(escape, isBytes)
	})
}

// decodedPythonEscape is what one backslash sequence stands for; one Python does not know, and \N{NAME}, stay as they
// are.
func decodedPythonEscape(escape string, isBytes bool) string {
	const simple, values = "abfnrtv\\'\"\n", "\a\b\f\n\r\t\v\\'\""
	digits, base := escape[1:], 8
	switch {
	case digits[0] >= '0' && digits[0] <= '7':
	case len(digits) == 3 || len(digits) > 3 && !isBytes: // \x, or a str's \u or \U
		digits, base = digits[1:], 16
	default:
		if at := strings.Index(simple, digits); at >= 0 {
			return values[at:min(at+1, len(values))] // a backslash before a newline stands for nothing
		}
		return escape
	}
	code, err := strconv.ParseUint(digits, base, 32)
	if err != nil || code > 0x10ffff {
		return escape
	}
	if isBytes {
		return string([]byte{byte(code)})
	}
	return string(rune(code))
}
