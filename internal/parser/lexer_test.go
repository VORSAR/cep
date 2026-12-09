package parser

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLexerReadsANameBeforeSlashDecimalAsADivision: a name written straight before `/` and a decimal is a name, a division and a
// number, as SPEC §2.5 and grammar.lark read it, in a filter and in a select; never one version-pragma token.
func TestLexerReadsANameBeforeSlashDecimalAsADivision(t *testing.T) {
	for _, tc := range []struct {
		filter, sel string
		want        []string
	}{
		{"risk/2.5 > 1.0", "risk", []string{"Ident:risk", "Punct:/", "Number:2.5"}},
		{"risk/1.5e3 > 1.0", "risk", []string{"Ident:risk", "Punct:/", "Number:1.5e3"}},
		{"risk > 1.0", "risk/2.5", []string{"Ident:risk", "Punct:/", "Number:2.5"}},
	} {
		res, err := Parse("vsc-f1.cep", ruleWithFilter(tc.filter, tc.sel))
		if err != nil {
			t.Errorf("[%s] select %s: %v; want it accepted as a division", tc.filter, tc.sel, err)
			continue
		}
		if toks := vscTokens(res.Tokens); !hasRun(toks, tc.want) {
			t.Errorf("[%s] select %s: tokens %v; want the run %v", tc.filter, tc.sel, toks, tc.want)
		}
	}
}

// TestThePragmaIDStillJoinsAfterLanguage: the version pragma is still one token straight after `language`, a comment between
// them included, and the pragma's own errors keep the code, position and token they had.
func TestThePragmaIDStillJoinsAfterLanguage(t *testing.T) {
	for _, src := range []string{"language cep/0.1;\n", "language /* c */ cep/0.1;\n"} {
		res, err := Parse("vsc-f1-pragma.cep", src)
		if err != nil {
			t.Errorf("%q: %v; want it accepted", src, err)
			continue
		}
		if toks := vscTokens(res.Tokens); len(toks) < 2 || toks[1] != "Pragma:cep/0.1" {
			t.Errorf("%q: tokens %v; want Pragma:cep/0.1 second", src, toks)
		}
	}
	for _, tc := range []struct {
		src, code string
		line, col int
		token     string
	}{
		{"Language cep/0.1;\n", "E-PRAG-001", 1, 1, ""},
		{"language cep / 0.1;\n", "E-SYN-001", 1, 10, `"cep"`},
		{"language CEP/0.1;\n", "E-SYN-001", 1, 10, `"CEP"`},
		{"language cep/1;\n", "E-SYN-001", 1, 10, `"cep"`},
		{"language cep/0.1e5;\n", "E-SYN-001", 1, 17, `"e5"`},
		// a name written straight after the exponent stays one token with the exponent's rest
		{"language cep/0.1e5x;\n", "E-SYN-001", 1, 17, `"e5x"`},
		{"language cep/0.1e5_;\n", "E-SYN-001", 1, 17, `"e5_"`},
		{"language cep/0.1E5abc;\n", "E-SYN-001", 1, 17, `"E5abc"`},
	} {
		_, err := Parse("vsc-f1-pragma.cep", tc.src)
		e, ok := err.(*Error)
		if !ok {
			t.Errorf("%q: error %v; want %s at %d:%d", tc.src, err, tc.code, tc.line, tc.col)
			continue
		}
		if e.Code != tc.code || e.Line != tc.line || e.Col != tc.col || !strings.Contains(e.Msg, tc.token) {
			t.Errorf("%q: %s %d:%d %q; want %s at %d:%d naming %s", tc.src, e.Code, e.Line, e.Col, e.Msg,
				tc.code, tc.line, tc.col, tc.token)
		}
	}
}

const ruleHead = "language cep/0.1;\n" +
	"stream S (risk float, ts timestamp) time ts watermark bounded 1 min;\n" +
	"stream T (r float, ts timestamp);\n"

func ruleWithFilter(filter, sel string) string {
	return ruleHead + "rule R\n  intent 'x'\n  from S[" + filter + "]\n  select " + sel + " as r\n  insert into T;\n"
}

// vscTokens renders each code token as "Type:Value".
func vscTokens(toks []Token) []string {
	out := make([]string, 0, len(toks))
	for _, tok := range toks {
		out = append(out, tokenTypeName(tok.Type)+":"+tok.Value)
	}
	return out
}

// hasRun reports whether want appears in toks as consecutive entries.
func hasRun(toks, want []string) bool {
	for i := 0; i+len(want) <= len(toks); i++ {
		if slices.Equal(toks[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

// TestBacktickedNamesParseInEveryNameForm: a backticked name starts with an ASCII letter or `_`, then ASCII letters, digits,
// `_ - .` and spaces (grammar.lark's form). Anything else is E-SYN-001 at the backtick, with a message that
// names the form.
func TestBacktickedNamesParseInEveryNameForm(t *testing.T) {
	src := func(name string) string {
		return "language cep/0.1;\nstream " + name + " (a string, ts timestamp);\n"
	}
	for _, name := range []string{"`agent-events`", "`_x`", "`a b`", "`select`", "`a.b-c_1`", "`a `"} {
		if _, err := Parse("vsc-f2.cep", src(name)); err != nil {
			t.Errorf("%s: %v; want it accepted", name, err)
		}
	}
	for _, name := range []string{"`1abc`", "``", "`  `", "`-x`", "`.x`", "` a`", "`abc"} {
		_, err := Parse("vsc-f2.cep", src(name))
		e, ok := err.(*Error)
		if !ok {
			t.Errorf("%s: error %v; want E-SYN-001 at 2:8", name, err)
			continue
		}
		if e.Code != "E-SYN-001" || e.Line != 2 || e.Col != 8 || !strings.Contains(e.Msg, "a backticked name starts with an ASCII letter or `_`") {
			t.Errorf("%s: %s %d:%d %q; want E-SYN-001 at 2:8 naming the form", name, e.Code, e.Line, e.Col, e.Msg)
		}
	}
}

// TestParseLiteralRefusesAMalformedOverride: a deployment override is one literal, so text the lexer refuses there is
// "not a literal", whatever character stopped it. A backtick lexes as a name only when it is one, and a refused one
// must not bring back a file's message. An unclosed string keeps its
// own code.
func TestParseLiteralRefusesAMalformedOverride(t *testing.T) {
	for _, text := range []string{"`1`", "`abc", "`1` "} {
		_, err := ParseLiteral(text)
		e, ok := err.(*Error)
		if !ok || e.Code != "E-SYN-001" || !strings.Contains(e.Msg, "is not a literal") {
			t.Errorf("ParseLiteral(%q): %v; want E-SYN-001 saying it is not a literal", text, err)
		}
	}
	_, err := ParseLiteral("'abc")
	if e, ok := err.(*Error); !ok || e.Code != "E-STR-001" {
		t.Errorf("ParseLiteral(\"'abc\"): %v; want E-STR-001", err)
	}
}

// TestUnclosedStringErrorNamesItsQuoteAsErrorsMdTitlesIt: E-STR-001's message names the quote the string opened with, and the
// catalogue's title covers both one-line forms (SPEC §2.4).
func TestUnclosedStringErrorNamesItsQuoteAsErrorsMdTitlesIt(t *testing.T) {
	for _, tc := range []struct{ quote, want string }{
		{"'", "a single-quoted string does not end on its line"},
		{`"`, "a double-quoted string does not end on its line"},
	} {
		_, err := Parse("vsc-f4.cep", "language cep/0.1;\nparam p string = "+tc.quote+"abc\n;\n")
		e, ok := err.(*Error)
		if !ok || e.Code != "E-STR-001" || e.Line != 2 || e.Col != 18 || e.Msg != tc.want {
			t.Errorf("%s: %v; want E-STR-001 at 2:18 %q", tc.quote, err, tc.want)
		}
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "language", "errors.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "### E-STR-001 Literal newline in a one-line string **[parse]**") {
		t.Error("errors.md: E-STR-001's title should say a one-line string ('…' or \"…\"), not single-quoted")
	}
}
