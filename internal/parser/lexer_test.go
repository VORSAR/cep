package parser

import (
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
		res, err := Parse("vsc-f1.cep", vscRule(tc.filter, tc.sel))
		if err != nil {
			t.Errorf("[%s] select %s: %v; want it accepted as a division", tc.filter, tc.sel, err)
			continue
		}
		if toks := vscTokens(res.Tokens); !vscHasRun(toks, tc.want) {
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
