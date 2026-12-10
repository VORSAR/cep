package parser

// The rule-fragment check's detector: a span's tokens as the detector counts them, the traits it reads from
// them, and detect, which decides whether an unmarked span is rule text.

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/participle/v2/lexer"
)

// fragTok is one token of a span as the detector counts it: a lexer token, an angle placeholder, or a notation
// token (a character no lexer rule accepts).
type fragTok struct {
	typ      lexer.TokenType
	val      string
	angle    bool
	notation bool
}

// fragTokens counts s's tokens by lexer.go's rules; an angle placeholder is one token, and a character no rule
// accepts is one notation token (the span need not lex).
func fragTokens(s string) []fragTok {
	var out []fragTok
	for s != "" {
		if a := angleAt.FindString(s); a != "" {
			out = append(out, fragTok{val: a, angle: true})
			s = s[len(a):]
			continue
		}
		lx, err := rules.LexString("", s)
		if err != nil {
			return out
		}
		rest := ""
		for {
			t, err := lx.Next()
			if err != nil {
				at := 0
				if le, ok := errors.AsType[*lexer.Error](err); ok {
					at = le.Pos.Offset
				}
				_, size := utf8.DecodeRuneInString(s[at:])
				out = append(out, fragTok{val: s[at : at+size], notation: true})
				rest = s[at+size:]
				break
			}
			if t.EOF() {
				break
			}
			if t.Type == tokSpace || t.Type == tokCmt {
				continue
			}
			if t.Value == "<" && angleAt.MatchString(s[t.Pos.Offset:]) {
				rest = s[t.Pos.Offset:]
				break
			}
			out = append(out, fragTok{typ: classify(t, tokIdent).Type, val: t.Value})
		}
		s = rest
	}
	return out
}

// spanTraits is the detector's reading of one span.
type spanTraits struct {
	ruleLike bool  // ≥ 2 tokens, a keyword, not path-like
	exempt   bool  // rule-like, keyword-only, no ->: a mention
	notation bool  // a notation token after binding; an angle name is never one
	unbound  error // the binding's error: an angle name outside the table
}

// isKeywordTok reports whether t is a reserved word in any case: a keyword written in capitals is still one to a
// reader, and the language refuses it (E-KW-002).
func isKeywordTok(t fragTok) bool { return t.typ == tokKeyword || t.typ == tokMixedKeyword }

// minMixedKeywords is how many reserved words in another case make a span rule-like on their own: one capitalised
// word is an acronym, a catalogue code's segment or a placeholder (`TTL ≥ D`, `E-TIME-001`, `name = Stream[filter]`
// in the documents); rule text in capitals holds several (`FROM S[x == 1] SELECT a INSERT INTO Out`).
const minMixedKeywords = 2

var (
	pathLike = regexp.MustCompile(`^[\w.\-]+(/[\w.\-*]+)+/?$`)
	fileLike = regexp.MustCompile(`^[\w\-]+(\.[\w\-]+)*\.(go|md|py|json|jsonl|cep|lark|ebnf|txt|yaml|yml|toml)$`)
)

// detect reads a span: rule-like when it holds ≥ 2 tokens, one a keyword (or minMixedKeywords in another case),
// and is not path-like; an exempt mention when its bound tokens are keywords, in any case, only and it holds no ->;
// text-able when a notation token survives binding. A placeholder that does not bind is unbound, never notation.
func detect(span string) spanTraits {
	raw := fragTokens(span)
	kw, mixed := 0, 0
	for _, t := range raw {
		switch t.typ {
		case tokKeyword:
			kw++
		case tokMixedKeyword:
			mixed++
		}
	}
	trimmed := strings.TrimSpace(span)
	path := !strings.ContainsAny(trimmed, " \t\n") && (pathLike.MatchString(trimmed) || fileLike.MatchString(trimmed))
	tr := spanTraits{ruleLike: len(raw) >= 2 && (kw >= 1 || mixed >= minMixedKeywords) && !path}
	toks := raw
	if bound, err := bindPlaceholders(span); err == nil {
		toks = fragTokens(bound)
	} else {
		tr.unbound = err
	}
	kwOnly := len(toks) > 0
	for _, t := range toks {
		if t.notation {
			tr.notation = true
		}
		if !isKeywordTok(t) && t.typ != tokArrow {
			kwOnly = false
		}
	}
	tr.exempt = tr.ruleLike && kwOnly && !strings.Contains(span, "->")
	return tr
}
