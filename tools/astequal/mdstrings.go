package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// pythonEscape is one backslash sequence of a Python string: the octal, \x, \u, \U and \N{NAME} forms whole, else the
// backslash and one character.
var pythonEscape = regexp.MustCompile(
	`\\(?:[0-7]{1,3}|x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8}|N\{[^}\n]*\}|(?s:.))`)

// rawFields is every field of a raw f-string's body, and what is between them.
var rawFields = regexp.MustCompile(`(?s)\{.*\}`)

// anyCharacter is what a \N{NAME} reads as: no character of a path, it stands for any one (FIX-ROUND D-MD).
const anyCharacter = "\uffff"

// holdsPath reports whether a string of the code holds path, a \N{NAME} in it standing for any one character.
func holdsPath(text, path string) bool {
	if !strings.Contains(text, anyCharacter) {
		return strings.Contains(text, path)
	}
	var pattern strings.Builder
	for _, c := range path {
		pattern.WriteString("(?:" + regexp.QuoteMeta(string(c)) + "|" + anyCharacter + ")")
	}
	return regexp.MustCompile(pattern.String()).MatchString(text)
}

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

// decodedPythonBody is the value of the body of a string with the lower-case prefix; a raw string's body is its value,
// but for what is between the first { and the last } of a raw f-string, where a string may have escapes of its own.
func decodedPythonBody(body, prefix string) string {
	decoded := func(text string) string {
		return pythonEscape.ReplaceAllStringFunc(text, func(escape string) string {
			return decodedPythonEscape(escape, strings.Contains(prefix, "b"))
		})
	}
	switch {
	case !strings.Contains(prefix, "r"):
		return decoded(body)
	case strings.ContainsAny(prefix, "ft"):
		return rawFields.ReplaceAllStringFunc(body, decoded)
	}
	return body
}

// decodedPythonEscape is what one backslash sequence stands for; \N{NAME} for any one character; one Python does not
// know stays as it is.
func decodedPythonEscape(escape string, isBytes bool) string {
	const simple, values = "abfnrtv\\'\"\n", "\a\b\f\n\r\t\v\\'\""
	rest := escape[1:]
	switch {
	case '0' <= rest[0] && rest[0] <= '7':
		return decodedPythonCode(escape, rest, 8, isBytes)
	case len(rest) > 1 && rest[0] == 'N' && !isBytes:
		return anyCharacter
	case len(rest) == 3 || len(rest) > 3 && !isBytes: // \x, or a str's \u or \U
		return decodedPythonCode(escape, rest[1:], 16, isBytes)
	}
	if at := strings.Index(simple, rest); at >= 0 {
		return values[at:min(at+1, len(values))] // a backslash before a newline stands for nothing
	}
	return escape
}

// decodedPythonCode is the character, or of a bytes string the byte, of an escape's digits; the escape itself when
// they are no code.
func decodedPythonCode(escape, digits string, base int, isBytes bool) string {
	code, err := strconv.ParseUint(digits, base, 32)
	if err != nil || code > 0x10ffff {
		return escape
	}
	if isBytes {
		return string([]byte{byte(code)})
	}
	return string(rune(code))
}

// jsonToken is a string token of a JSON text, one left open to its line's end; jsonKeyEnd is what follows a key;
// jsonEscape is one escape of a string, or a run of its \u escapes.
var (
	jsonToken  = regexp.MustCompile(`"(?:[^"\\\n]|\\[^\n])*"?`)
	jsonKeyEnd = regexp.MustCompile(`^[ \t\r\n]*:`)
	jsonEscape = regexp.MustCompile(`(?:\\u[0-9a-fA-F]{4})+|\\.`)
)

// jsonTexts is each string token of a JSON text that is no key, as it stands and decoded, and the text between the
// tokens, which holds no path in a JSON text that is one value (FIX-ROUND D-MD).
func jsonTexts(body []byte) []string {
	text, last := string(body), 0
	var texts []string
	for _, at := range jsonToken.FindAllStringIndex(text, -1) {
		texts = append(texts, text[last:at[0]])
		last = at[1]
		if !jsonKeyEnd.MatchString(text[last:]) {
			texts = append(texts, text[at[0]:last], jsonEscape.ReplaceAllStringFunc(text[at[0]:last], decodedJSONEscape))
		}
	}
	return append(texts, text[last:])
}

// decodedJSONEscape is the text one escape of a JSON string, or a run of its \u escapes, stands for.
func decodedJSONEscape(escape string) string {
	const simple, values = `bfnrt"\/`, "\b\f\n\r\t\"\\/"
	var units []uint16
	for digits := range strings.SplitSeq(escape, `\u`) {
		if unit, err := strconv.ParseUint(digits, 16, 16); err == nil && len(digits) == 4 {
			units = append(units, uint16(unit))
		}
	}
	if len(units) > 0 {
		return string(utf16.Decode(units))
	}
	if at := strings.Index(simple, escape[1:]); at >= 0 {
		return values[at : at+1]
	}
	return escape
}
