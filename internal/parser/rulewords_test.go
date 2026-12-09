package parser

// The contract's helpers: expectsName matches whole names only, every
// grammar.go type participle can name has rule words, and ruleWords rewrites only the expected part of a message.

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

// TestExpectsNameMatchesOnlyAWholeFirstName: what must be a whole name, the first thing participle expected (a prefix match would
// take DurationOrParam for Duration, and a renamed DurationBound for it too).
func TestExpectsNameMatchesOnlyAWholeFirstName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		msg, what string
		want      bool
	}{
		{`unexpected token "x" (expected DurationOrParam)`, "Duration", false},
		{`unexpected token "x" (expected DurationBound)`, "Duration", false},
		{`unexpected token "x" (expected DurationOrParam)`, "DurationOrParam", true},
		{`unexpected token "x" (expected (Duration | "y"))`, "Duration", true},
		{`unexpected token "x" (expected Duration)`, "Duration", true},
		{`unexpected token "x" (expected Duration`, "Duration", true},
		{`unexpected token "x" (expected "forx")`, `"for"`, false},
		{`unexpected token "x" (expected "for")`, `"for"`, true},
		{`unexpected token "x" (expected ForBound)`, "ForBound", true},
		{`unexpected token "x" (expected PosElemX)`, "PosElem", false},
		{`unexpected token "x" (expected PosElem_2)`, "PosElem", false},
		{`unexpected token "x" (expected (<ident> | <backticked>))`, "(<ident>", true},
		{`unexpected token "x" (expected "a" Duration)`, "Duration", false}, // not the first thing expected
	} {
		if got := expectsName(c.msg, c.what); got != c.want {
			t.Errorf("expectsName(%q, %q) = %v; want %v", c.msg, c.what, got, c.want)
		}
	}
}

// neverNamed are the grammar.go types participle never names in a message: the root, and every production embedded
// in another (participle flattens an embedded struct's fields into its parent's sequence).
var neverNamed = []string{
	"AfterMatchClause", "IntentClause", "KeyList", "LateEventsClause", "PartitionKeys", "PatternChain",
	"PatternHead", "PrimaryKeyClause", "Program", "RuleHead", "TTLClause", "WithinClause",
}

// TestProductionWordsCoversEveryGrammarType: every type grammar.go declares has rule words, or is on the pinned
// never-named list — not both. A new production joins one or the other, or this is red.
func TestProductionWordsCoversEveryGrammarType(t *testing.T) {
	t.Parallel()
	types := grammarTypeNames(t)
	for _, ty := range types {
		_, worded := productionWords[ty]
		never := slices.Contains(neverNamed, ty)
		switch {
		case !worded && !never:
			t.Errorf("grammar.go type %s has no entry in productionWords and is not on the never-named list", ty)
		case worded && never:
			t.Errorf("grammar.go type %s has rule words and is on the never-named list", ty)
		}
	}
	for name, words := range productionWords {
		if !slices.Contains(types, name) {
			t.Errorf("productionWords names %s, which grammar.go does not declare", name)
		}
		if found := grammarTypesIn(words, types); len(found) > 0 {
			t.Errorf("productionWords[%s] = %q names grammar type(s) %v", name, words, found)
		}
	}
	for _, name := range neverNamed {
		if !slices.Contains(types, name) {
			t.Errorf("the never-named list holds %s, which grammar.go does not declare", name)
		}
	}
}

// unexpectedTokenError is participle's unexpected-token error for a token found where expect was expected.
func unexpectedTokenError(found string, typ lexer.TokenType, expect string) error {
	return &participle.UnexpectedTokenError{Unexpected: lexer.Token{Type: typ, Value: found}, Expect: expect}
}

// TestRuleWordsRewritesOnlyTheExpectedPart: the token found is kept as written, even when it is spelled like a type; what is expected is named
// by its first item only, in rule words — a production by its productionWords entry, a literal as written without
// its quotes, a token type by its words, a group by its own first item — with no grammar operator, quote or
// quantifier: `unexpected token "x"; expected a duration`.
func TestRuleWordsRewritesOnlyTheExpectedPart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"a quoted token spelled like a type stays as written",
			unexpectedTokenError("DurationOrParam", 1, "DurationOrParam"),
			`unexpected token "DurationOrParam"; expected a duration or ${param}`},
		{"the longest name wins",
			unexpectedTokenError("min", 1, "DurationOrParam"),
			`unexpected token "min"; expected a duration or ${param}`},
		{"only the first of two names is named",
			unexpectedTokenError("keep", 1, `DurationOrParam ("after" "match") LateClause`),
			`unexpected token "keep"; expected a duration or ${param}`},
		{"a literal is written without its quotes, never replaced",
			unexpectedTokenError("x", 1, `"Duration" Duration`),
			`unexpected token "x"; expected Duration`},
		{"a name that only begins like a type is not that type",
			unexpectedTokenError("x", 1, `Durations`),
			`unexpected token "x"; expected Durations`},
		{"a quantified first item is named without its quantifier",
			unexpectedTokenError("partition", 1, `Body Extra* SelectClause RateClause? "insert" "into" NameTok ";"`),
			`unexpected token "partition"; expected from`},
		{"a starred first item",
			unexpectedTokenError("x", 1, `Extra* SelectClause`),
			`unexpected token "x"; expected expect or todo`},
		{"a group's first item",
			unexpectedTokenError("first", 1, `("after" "match" "skip" "past" "last")? "late"`),
			`unexpected token "first"; expected after`},
		{"an alternation's first branch, a token type in words",
			unexpectedTokenError("<EOF>", 1, `(<ident> | <backticked>)`),
			`unexpected token "<EOF>"; expected a name`},
		{"a literal holding a quote",
			unexpectedTokenError("x", 1, `"\"" ";"`),
			`unexpected token "x"; expected "`},
		{"no expected part", &participle.UnexpectedTokenError{Unexpected: lexer.Token{Type: 1, Value: "Step"}},
			`unexpected token "Step"`},
		{"not participle's unexpected-token error: names outside quotes replaced, quoted text kept",
			errors.New(`lexer: invalid input text "Step NameTok" near NameTok`),
			`lexer: invalid input text "Step NameTok" near a name`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := ruleWords(c.err); got != c.want {
				t.Errorf("ruleWords = %q\n            want %q", got, c.want)
			}
		})
	}
}

// TestParseErrorMessageHoldsNoGrammarQuantifier: ruleWords puts what participle expected into words and keeps none of its
// grammar notation: the message holds no quantifier (`?`, `*`, `+`, `|`) outside its quoted tokens.
func TestParseErrorMessageHoldsNoGrammarQuantifier(t *testing.T) {
	t.Parallel()
	_, err := Parse("p.cep", "language cep/0.1;\nstream S (a string ts timestamp) time ts;\n")
	var got *Error
	if !errors.As(err, &got) {
		t.Fatalf("want a parse error, got %v", err)
	}
	unquoted := quotedRun.ReplaceAllString(got.Msg, `""`)
	if strings.ContainsAny(unquoted, "?*+|") {
		t.Errorf("BK-L1: the message holds a grammar quantifier outside its quoted tokens: %s", got.Msg)
	}
}

// TestFirstExpectedReadsEachNotation: firstExpected reads each notation participle writes for what it expected
// to its first item, in words.
func TestFirstExpectedReadsEachNotation(t *testing.T) {
	t.Parallel()
	for _, r := range []struct{ expect, want string }{
		{"", ""},
		// A whitespace-only notation other than spaces alone, such as a tab or a newline, gives "", as the empty
		// notation does: strings.Fields gives it no first item. A notation of spaces alone is returned as written.
		{"\t", ""},
		{"\t \n", ""},
		{" ~", " ~"},
		{`"for"`, "for"},
		{`"unterminated`, `"unterminated`},
		{"(<ident>", "a name"},
		{"<string>", "a string"},
		{"<foo>", "foo"},
		{"<noclose", "<noclose"},
		{"Duration", "a duration"},
		{"Duration | x", "a duration"},
		{"Foo?", "Foo"},
		{"[x]", "[x]"},
	} {
		if got := firstExpected(r.expect); got != r.want {
			t.Errorf("firstExpected(%q) = %q; want %q", r.expect, got, r.want)
		}
	}
}
