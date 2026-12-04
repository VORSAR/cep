package parser

// Cases the rule-fragment checker must refuse however the Markdown is written: the incident's shape hidden by
// rendering, HTML blocks, indented code blocks, a line that is not a fence, misspelt placeholders, repeated listed
// spans, a cep-invalid marker at a wrong kind, capital keywords and doubled commas; and two parse messages, a bare
// number past an earlier mistake and a grammar quantifier. The faults are read through checkMarkdown, the function
// TestEveryQuotedRuleFragmentParses judges the real documents with.

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

// breakitFaults gives checkMarkdown's faults for md, with no register.
func breakitFaults(md string) []string {
	return checkMarkdown("doc.md", md, nil)
}

func breakitHas(faults []string, sub string) bool {
	for _, f := range faults {
		if strings.Contains(f, sub) {
			return true
		}
	}
	return false
}

// TestBreakitIncidentShapeEvadedByRendering: the incident's shape (`-> and not`, `-> not`) is checked on every prose
// text and every span (ADR-0015 §3.6, residue (c), keeps that check) as a reader sees it rendered: written across a
// soft line break, with emphasis between its words, or with a no-break space, it still gives a fault.
func TestBreakitIncidentShapeEvadedByRendering(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, md string }{
		{"prose wrapped after and", "The refused form is every a = A -> and\nnot B[x == 1] for 5 min in a rule.\n"},
		{"prose wrapped after the arrow", "The refused form is every a = A ->\nnot B[x == 1] for 5 min in a rule.\n"},
		{"prose with emphasis", "The refused form is every a = A -> *and not* B[x == 1] for 5 min in a rule.\n"},
		{"prose with a no-break space", "The refused form is every a = A -> not B[x == 1] for 5 min in a rule.\n"},
		{"text span with a no-break space", "Refused: `every a = A -> and not B[x == 1] for 5 min`<!--text-->.\n"},
		{"text fence with a no-break space", "```text\nevery a = A -> and not B[x == 1] for 5 min\n```\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := breakitFaults(c.md); !breakitHas(f, "-> before and/not") {
				t.Errorf("BK-B1: the incident's shape, rendered as one sentence, gives no -> before and/not fault: %q -> %q", c.md, f)
			}
		})
	}
}

// TestBreakitHTMLBlockRuleTextUnread: an HTML block's rule text is never read, so the block is refused by name, not
// only a backticked span inside it: a <pre> block (rendered as code) holding a wrong rule gives a fault.
func TestBreakitHTMLBlockRuleTextUnread(t *testing.T) {
	t.Parallel()
	md := "Example:\n\n<pre>\nfrom every a = A -> b = B within\nselect a.x insert into Out;\n</pre>\n\nEnd.\n"
	if f := breakitFaults(md); len(f) == 0 {
		t.Errorf("BK-S1: an HTML <pre> block holding a wrong rule (within with no duration) gives no fault; "+
			"the design refuses HTML blocks by name: %q", md)
	}
}

// TestBreakitIndentedCodeBlockWithoutBlankLine: CommonMark starts an indented code block after a heading, a thematic
// break or a closed fence with no blank line between (it only cannot interrupt a paragraph); readBlocks refuses such a
// block as it refuses one after a blank line, so a wrong rule in it is not read as prose.
func TestBreakitIndentedCodeBlockWithoutBlankLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, md string }{
		{"after a heading", "## Example\n    from every a = A -> b = B within\n"},
		{"after a thematic break", "Text.\n\n---\n    from every a = A -> b = B within\n"},
		{"after a closed fence", "```go\nx := 1\n```\n    from every a = A -> b = B within\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := breakitFaults(c.md); !breakitHas(f, "indented code block") {
				t.Errorf("BK-S2: an indented code block %s is not refused (a wrong rule in it passes): %q -> %q", c.name, c.md, f)
			}
		})
	}
}

// TestBreakitUnknownPlaceholderHiddenByTextMarker: under <!--text--> (or in a text fence) a rule-like span of grammar
// tokens is refused (`text marker on grammar tokens`); an angle name outside the table is never a notation token, so a
// misspelt placeholder does not make the span text-able, and the misspelling is named (`unknown placeholder <name>`).
func TestBreakitUnknownPlaceholderHiddenByTextMarker(t *testing.T) {
	t.Parallel()
	control := "Form: `partition by <key> of <Stream> ttl <duration>`<!--text-->.\n"
	if f := breakitFaults(control); !breakitHas(f, "text marker on grammar tokens") {
		t.Fatalf("control: the span with known placeholders under text should be refused: %q", f)
	}
	for _, c := range []struct{ name, md string }{
		{"inline text marker", "Form: `partition by <key> of <Strem> ttl <duration>`<!--text-->.\n"},
		{"text fence", "```text\npartition by <key> of <Strem> ttl <duration>\n```\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := breakitFaults(c.md); !breakitHas(f, "unknown placeholder <Strem>") {
				t.Errorf("BK-B2: a misspelt placeholder (%s) silences the text-marker check and is never named: %q -> %q", c.name, c.md, f)
			}
		})
	}
}

// TestBreakitBacktickInfoStringIsNotAFence: a backtick fence whose info string holds a backtick is not a fence to
// CommonMark, so readBlocks opens none there: a fence would swallow every later line unjudged. A wrong rule span
// written after such a line renders as an inline span and is judged.
func TestBreakitBacktickInfoStringIsNotAFence(t *testing.T) {
	t.Parallel()
	md := "```go `x` is how a Go fence opens.\n\nThe clause `from every a = A -> b = B within`<!--cep:patternbody--> closes it.\n"
	if f := breakitFaults(md); len(f) == 0 {
		t.Errorf("BK-S3: a wrong cep-marked span after a line that is not a fence (info string with a backtick) is unjudged: %q", md)
	}
	// control: without the line, the same span is refused
	if f := breakitFaults("The clause `from every a = A -> b = B within`<!--cep:patternbody--> closes it.\n"); len(f) == 0 {
		t.Fatalf("control: the wrong span alone should be refused")
	}
}

// TestBreakitBareDurationScanMasksEarlierError: the bare-number check (bareDurationIndex) applies only where
// participle backed out of the number's clause, so a later bare number never replaces the error participle stopped
// at. A stream with a missing comma is E-SYN-001 at the attribute after it, with or without a bare `bounded 1` or
// `idle after 5` later in the statement.
func TestBreakitBareDurationScanMasksEarlierError(t *testing.T) {
	t.Parallel()
	const head = "language cep/0.1;\n"
	_, ctrl := Parse("p.cep", head+"stream S (a string ts timestamp) time ts watermark bounded 1 min;\n")
	var want *Error
	if !errors.As(ctrl, &want) {
		t.Fatalf("control: a missing comma should be a parse error, got %v", ctrl)
	}
	for _, src := range []string{
		"stream S (a string ts timestamp) time ts watermark bounded 1;\n",
		"stream S (a string ts timestamp) time ts watermark bounded 1 min idle after 5;\n",
	} {
		_, err := Parse("p.cep", head+src)
		var got *Error
		if !errors.As(err, &got) {
			t.Fatalf("%q: want a parse error, got %v", src, err)
		}
		if got.Line != want.Line || got.Col != want.Col {
			t.Errorf("BK-S4: %q reports %s at %d:%d (%s); the first mistake, the missing comma, is %s at %d:%d (%s)",
				src, got.Code, got.Line, got.Col, got.Msg, want.Code, want.Line, want.Col, want.Msg)
		}
	}
}

// TestBreakitMessageKeepsGrammarQuantifier: ruleWords puts what participle expected into words and keeps none of its
// grammar notation: the message holds no quantifier (`?`, `*`, `+`, `|`) outside its quoted tokens.
func TestBreakitMessageKeepsGrammarQuantifier(t *testing.T) {
	t.Parallel()
	_, err := Parse("p.cep", "language cep/0.1;\nstream S (a string ts timestamp) time ts;\n")
	var got *Error
	if !errors.As(err, &got) {
		t.Fatalf("want a parse error, got %v", err)
	}
	unquoted := regexp.MustCompile(`"(?:[^"\\]|\\.)*"`).ReplaceAllString(got.Msg, `""`)
	if strings.ContainsAny(unquoted, "?*+|") {
		t.Errorf("BK-L1: the message holds a grammar quantifier outside its quoted tokens: %s", got.Msg)
	}
}

// TestBreakitListedSpanCoversEveryOccurrence: a register entry covers one occurrence of its span in its file. A
// listed span stands, the incident's shape included, and its marker is invisible when rendered, so an entry covering
// every occurrence would let a listed wrong form be written again in that document as the right one. One listed
// `→ not B for D`, as a correction note quotes it, is clean; a second sentence recommending it gives a fault.
func TestBreakitListedSpanCoversEveryOccurrence(t *testing.T) {
	t.Parallel()
	listed := []invalidExample{{File: "doc.md", Span: "→ not B for D", Stage: stageGrammar}}
	note := "*(Corrected: this line showed a `→ not B for D`<!--cep-invalid:chainelem--> form the grammar does not have.)*\n"
	if f := checkMarkdown("doc.md", note, listed); len(f) != 0 {
		t.Fatalf("control: the one listed occurrence should be clean: %q", f)
	}
	md := note + "\nAn absence is written `→ not B for D`<!--cep-invalid:chainelem--> after its step.\n"
	if f := checkMarkdown("doc.md", md, listed); len(f) == 0 {
		t.Errorf("BK-S6: a second occurrence of a listed wrong form (the incident's shape, recommended) gives no fault: %q", md)
	}
}

// TestBreakitInvalidMarkerAtAWrongKind: a cep-invalid span listed at grammar must fail at every kind, not only at
// its marker's, so a document cannot show a valid clause as refused: `within 5 min` parses at within, so marked
// cep-invalid:expr and listed, it gives a fault.
func TestBreakitInvalidMarkerAtAWrongKind(t *testing.T) {
	t.Parallel()
	if err := parseFragment(kindWithin, "within 5 min"); err != nil {
		t.Fatalf("control: within 5 min parses at within: %v", err)
	}
	listed := []invalidExample{{File: "doc.md", Span: "within 5 min", Stage: stageGrammar}}
	md := "Refused: `within 5 min`<!--cep-invalid:expr-->.\n"
	if f := checkMarkdown("doc.md", md, listed); len(f) == 0 {
		t.Errorf("BK-L3: a span valid at another kind, marked cep-invalid at a kind it fails at, passes as documented-invalid: %q", md)
	}
}

// TestBreakitCapitalKeywordsEscapeTheDetector: keywords written in capitals still make a span rule-like (the
// language refuses them, E-KW-002, "keywords are lowercase"), so a span of SQL-style capitals needs a marker; and the
// incident's shape is matched in any case, so `-> AND NOT` gives a fault in a span and in prose.
func TestBreakitCapitalKeywordsEscapeTheDetector(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, md, want string }{
		{"capital keywords", "Write `FROM S[x == 1] SELECT a INSERT INTO Out` for a filter.\n", "mark its kind"},
		{"the incident in capitals", "Write `EVERY a = A -> AND NOT B[x == 1] FOR 5 MIN` for an absence.\n", "-> before and/not"},
		{"the incident in capitals, prose", "Write EVERY a = A -> NOT B[x == 1] FOR 5 MIN for an absence.\n", "-> before and/not"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := breakitFaults(c.md); !breakitHas(f, c.want) {
				t.Errorf("BK-S7: %s gives no %q fault: %q -> %q", c.name, c.want, c.md, f)
			}
		})
	}
}

// TestBreakitDoubledLeadingCommaBindsAway: the leading-comma binding (the notation E-PART-002's pinned fix uses)
// applies once: one leading comma is the notation; a second is a typo the language refuses, so a doubled comma does
// not bind away and the span gives a fault.
func TestBreakitDoubledLeadingCommaBindsAway(t *testing.T) {
	t.Parallel()
	if f := breakitFaults("Fix: `, k of S`<!--cep-meta:partkey-->.\n"); len(f) != 0 {
		t.Fatalf("control: one leading comma is the notation: %q", f)
	}
	md := "Fix: `, , k of S`<!--cep-meta:partkey-->.\n"
	if f := breakitFaults(md); len(f) == 0 {
		t.Errorf("BK-L4: a doubled leading comma binds away and the span passes: %q", md)
	}
}
