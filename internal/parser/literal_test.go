package parser

// ParseLiteral, and the promise it keeps: a deployment override and a param's default are read alike.

import (
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/model"
)

// TestParseLiteralRefusesMalformedUTF8: an override is held to the rule a source is (SPEC §2.1). A byte that starts no
// character is refused wherever it stands, at its own line and column in characters, and before any other fault of the
// text. Valid text is accepted, U+FFFD among it: the character is not the fault it often stands for. A byte order mark
// is refused outside a string or a comment, since only a file may begin with one. Each text is read as a param's
// default too, and the two agree: the same value, or the same code at the same place.
func TestParseLiteralRefusesMalformedUTF8(t *testing.T) {
	t.Parallel()
	const noCharacter = "is not UTF-8: this byte starts no character"
	for _, c := range []struct {
		name, text string
		want       string // the accepted string
		line, col  int    // where the text is refused; 0 when it is accepted
		msg        string // what both refusals say, when they say the same
	}{
		{name: "a bad byte in a single-quoted string", text: "'a\xffb'", line: 1, col: 3, msg: noCharacter},
		{name: "a bad byte in a double-quoted string", text: "\"a\xffb\"", line: 1, col: 3, msg: noCharacter},
		{name: "a bad byte in a triple-quoted string", text: "'''é\né\xff'''", line: 2, col: 2, msg: noCharacter},
		{name: "a bad byte in a line comment", text: "'x' -- \xff", line: 1, col: 8, msg: noCharacter},
		{name: "a bad byte in a block comment", text: "'x' /* é\xff */", line: 1, col: 9, msg: noCharacter},
		{name: "a bad byte alone", text: "\xff", line: 1, col: 1, msg: noCharacter},
		{name: "a bad byte after longer characters", text: "'é€😀\xff'", line: 1, col: 5, msg: noCharacter},
		{name: "a character cut short", text: "'\xe2\x82'", line: 1, col: 2, msg: noCharacter},
		{name: "half a surrogate pair", text: "'\xed\xa0\x80'", line: 1, col: 2, msg: noCharacter},
		{name: "a bad byte in a string that does not end", text: "'\xff", line: 1, col: 2, msg: noCharacter},
		{name: "a bad byte after a backslash", text: "'\\\xff'", line: 1, col: 3, msg: noCharacter},
		{name: "a byte order mark before the literal", text: "\uFEFF'x'", line: 1, col: 1},
		{name: "a byte order mark in a string", text: "'\uFEFFx'", want: "\uFEFFx"},
		{name: "a byte order mark in a comment", text: "'x' -- \uFEFF", want: "x"},
		{name: "U+FFFD in a string", text: "'a\uFFFDb'", want: "a\uFFFDb"},
		{name: "U+FFFD in a triple-quoted string", text: "'''a\uFFFDb'''", want: "a\uFFFDb"},
		{name: "U+FFFD in a comment", text: "'x' -- \uFFFD", want: "x"},
		{name: "characters of two, three and four bytes", text: "'é€😀'", want: "é€😀"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			const before = "param p string = "
			override, overrideErr := ParseLiteral(c.text)
			// the ';' stands on a line of its own, or a line comment would take it
			res, defaultErr := Parse("default.cep", "language cep/0.1;\n"+before+c.text+"\n;\n")
			if c.line == 0 {
				want := model.Literal{Kind: model.LitString, Str: c.want}
				if overrideErr != nil || override != want {
					t.Errorf("as an override, %q is %+v, error %v; want %+v", c.text, override, overrideErr, want)
				}
				if defaultErr != nil {
					t.Fatalf("as a default, %q: %v; want it accepted", c.text, defaultErr)
				}
				if got := res.App.Params[0].Default; got != want {
					t.Errorf("as a default, %q is %+v; want %+v", c.text, got, want)
				}
				return
			}
			wantSyntaxErrorAt(t, "as an override", overrideErr, c.line, c.col, c.msg)
			col := c.col
			if c.line == 1 { // the default's first line begins after the param's name and type
				col += len(before)
			}
			wantSyntaxErrorAt(t, "as a default", defaultErr, c.line+1, col, c.msg)
		})
	}
}

// wantSyntaxErrorAt checks that err is E-SYN-001 at line:col with msg in its message.
func wantSyntaxErrorAt(t *testing.T, route string, err error, line, col int, msg string) {
	t.Helper()
	e, ok := err.(*Error)
	if !ok {
		t.Errorf("%s: error %v; want E-SYN-001 at %d:%d", route, err, line, col)
		return
	}
	if e.Code != "E-SYN-001" || e.Line != line || e.Col != col || !strings.Contains(e.Msg, msg) {
		t.Errorf("%s: %s at %d:%d %q; want E-SYN-001 at %d:%d saying %q",
			route, e.Code, e.Line, e.Col, e.Msg, line, col, msg)
	}
}
