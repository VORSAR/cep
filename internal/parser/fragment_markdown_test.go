package parser

// Tests of checkMarkdown, the fragment check's Markdown reader: what it reads as one text, which spans it judges,
// and the faults it gives.

import (
	"strings"
	"testing"
)

type fragFault struct {
	line int    // the line the fault names (file:line)
	sub  string // a text the fault holds ("" for any; alternatives split by " | ")
}

type fragCase struct {
	name    string
	md      string
	invalid []invalidExample
	want    []fragFault // none: the document is clean
	notWant []string    // texts no fault may hold
}

const fragDoc = "doc.md"

// markdownFaults gives checkMarkdown's faults for md, with no register.
func markdownFaults(md string) []string {
	return checkMarkdown("doc.md", md, nil)
}

func anyFaultContains(faults []string, sub string) bool {
	for _, f := range faults {
		if strings.Contains(f, sub) {
			return true
		}
	}
	return false
}

// TestCheckMarkdownReportsEachRulesFault: synthetic Markdown through checkMarkdown; the case count is what the teeth pin.
func TestCheckMarkdownReportsEachRulesFault(t *testing.T) {
	for _, c := range fragCases {
		t.Run(c.name, func(t *testing.T) {
			faults := checkMarkdown(fragDoc, c.md, c.invalid)
			for _, f := range faults {
				if !strings.HasPrefix(f, fragDoc+":") {
					t.Errorf("a fault does not begin %s:line: %q", fragDoc, f)
				}
				for _, nw := range c.notWant {
					if strings.Contains(f, nw) {
						t.Errorf("a fault holds %q: %q", nw, f)
					}
				}
			}
			assertFaults(t, faults, c.want)
		})
	}
}

// TestCheckMarkdownFindsAnArrowBeforeAbsenceHoweverItIsRendered: the incident's shape (`-> and not`, `-> not`) is checked on every prose
// text and every span (ADR-0015 §3.6, residue (c), keeps that check) as a reader sees it rendered: written across a
// soft line break, with emphasis between its words, or with a no-break space, it still gives a fault.
func TestCheckMarkdownFindsAnArrowBeforeAbsenceHoweverItIsRendered(t *testing.T) {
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
			if f := markdownFaults(c.md); !anyFaultContains(f, "-> before and/not") {
				t.Errorf("the incident's shape, rendered as one sentence, gives no -> before and/not fault: %q -> %q", c.md, f)
			}
		})
	}
}

// TestCheckMarkdownRefusesRuleTextInAnHTMLBlock: an HTML block's rule text is never read, so the block is refused by name, not
// only a backticked span inside it: a <pre> block (rendered as code) holding a wrong rule gives a fault.
func TestCheckMarkdownRefusesRuleTextInAnHTMLBlock(t *testing.T) {
	t.Parallel()
	md := "Example:\n\n<pre>\nfrom every a = A -> b = B within\nselect a.x insert into Out;\n</pre>\n\nEnd.\n"
	if f := markdownFaults(md); len(f) == 0 {
		t.Errorf("an HTML <pre> block holding a wrong rule (within with no duration) gives no fault; "+
			"HTML blocks are refused by name: %q", md)
	}
}

// TestCheckMarkdownRefusesAnIndentedCodeBlockAfterAHeadingBreakOrFence: CommonMark starts an indented code block after a heading, a thematic
// break or a closed fence with no blank line between (it only cannot interrupt a paragraph); readBlocks refuses such a
// block as it refuses one after a blank line, so a wrong rule in it is not read as prose.
func TestCheckMarkdownRefusesAnIndentedCodeBlockAfterAHeadingBreakOrFence(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, md string }{
		{"after a heading", "## Example\n    from every a = A -> b = B within\n"},
		{"after a thematic break", "Text.\n\n---\n    from every a = A -> b = B within\n"},
		{"after a closed fence", "```go\nx := 1\n```\n    from every a = A -> b = B within\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := markdownFaults(c.md); !anyFaultContains(f, "indented code block") {
				t.Errorf("an indented code block %s is not refused (a wrong rule in it passes): %q -> %q", c.name, c.md, f)
			}
		})
	}
}

// TestCheckMarkdownNamesAnUnknownPlaceholderUnderATextMarker: under <!--text--> (or in a text fence) a rule-like span of grammar
// tokens is refused (`text marker on grammar tokens`); an angle name outside the table is never a notation token, so a
// misspelt placeholder does not make the span text-able, and the misspelling is named (`unknown placeholder <name>`).
func TestCheckMarkdownNamesAnUnknownPlaceholderUnderATextMarker(t *testing.T) {
	t.Parallel()
	control := "Form: `partition by <key> of <Stream> ttl <duration>`<!--text-->.\n"
	if f := markdownFaults(control); !anyFaultContains(f, "text marker on grammar tokens") {
		t.Fatalf("control: the span with known placeholders under text should be refused: %q", f)
	}
	for _, c := range []struct{ name, md string }{
		{"inline text marker", "Form: `partition by <key> of <Strem> ttl <duration>`<!--text-->.\n"},
		{"text fence", "```text\npartition by <key> of <Strem> ttl <duration>\n```\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := markdownFaults(c.md); !anyFaultContains(f, "unknown placeholder <Strem>") {
				t.Errorf("a misspelt placeholder (%s) silences the text-marker check and is never named: %q -> %q", c.name, c.md, f)
			}
		})
	}
}

// TestCheckMarkdownOpensNoFenceOnABacktickInfoString: a backtick fence whose info string holds a backtick is not a fence to
// CommonMark, so readBlocks opens none there: a fence would swallow every later line unjudged. A wrong rule span
// written after such a line renders as an inline span and is judged.
func TestCheckMarkdownOpensNoFenceOnABacktickInfoString(t *testing.T) {
	t.Parallel()
	md := "```go `x` is how a Go fence opens.\n\nThe clause `from every a = A -> b = B within`<!--cep:patternbody--> closes it.\n"
	if f := markdownFaults(md); len(f) == 0 {
		t.Errorf("a wrong cep-marked span after a line that is not a fence (info string with a backtick) is unjudged: %q", md)
	}
	// control: without the line, the same span is refused
	if f := markdownFaults("The clause `from every a = A -> b = B within`<!--cep:patternbody--> closes it.\n"); len(f) == 0 {
		t.Fatalf("control: the wrong span alone should be refused")
	}
}

// TestCheckMarkdownRefusesASecondOccurrenceOfAListedSpan: a register entry covers one occurrence of its span in its file. A
// listed span stands, the incident's shape included, and its marker is invisible when rendered, so an entry covering
// every occurrence would let a listed wrong form be written again in that document as the right one. One listed
// `→ not B for D`, as a correction note quotes it, is clean; a second sentence recommending it gives a fault.
func TestCheckMarkdownRefusesASecondOccurrenceOfAListedSpan(t *testing.T) {
	t.Parallel()
	listed := []invalidExample{{File: "doc.md", Span: "→ not B for D", Stage: stageGrammar}}
	note := "*(Corrected: this line showed a `→ not B for D`<!--cep-invalid:chainelem--> form the grammar does not have.)*\n"
	if f := checkMarkdown("doc.md", note, listed); len(f) != 0 {
		t.Fatalf("control: the one listed occurrence should be clean: %q", f)
	}
	md := note + "\nAn absence is written `→ not B for D`<!--cep-invalid:chainelem--> after its step.\n"
	if f := checkMarkdown("doc.md", md, listed); len(f) == 0 {
		t.Errorf("a second occurrence of a listed wrong form (the incident's shape, recommended) gives no fault: %q", md)
	}
}

// TestCheckMarkdownRefusesAnInvalidMarkerOnTextValidAtAnotherKind: a cep-invalid span listed at grammar must fail at every kind, not only at
// its marker's, so a document cannot show a valid clause as refused: `within 5 min` parses at within, so marked
// cep-invalid:expr and listed, it gives a fault.
func TestCheckMarkdownRefusesAnInvalidMarkerOnTextValidAtAnotherKind(t *testing.T) {
	t.Parallel()
	if err := parseFragment(kindWithin, "within 5 min"); err != nil {
		t.Fatalf("control: within 5 min parses at within: %v", err)
	}
	listed := []invalidExample{{File: "doc.md", Span: "within 5 min", Stage: stageGrammar}}
	md := "Refused: `within 5 min`<!--cep-invalid:expr-->.\n"
	if f := checkMarkdown("doc.md", md, listed); len(f) == 0 {
		t.Errorf("a span valid at another kind, marked cep-invalid at a kind it fails at, passes as documented-invalid: %q", md)
	}
}

// TestCheckMarkdownJudgesSpansWrittenInCapitalKeywords: keywords written in capitals still make a span rule-like (the
// language refuses them, E-KW-002, "keywords are lowercase"), so a span of SQL-style capitals needs a marker; and the
// incident's shape is matched in any case, so `-> AND NOT` gives a fault in a span and in prose.
func TestCheckMarkdownJudgesSpansWrittenInCapitalKeywords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, md, want string }{
		{"capital keywords", "Write `FROM S[x == 1] SELECT a INSERT INTO Out` for a filter.\n", "mark its kind"},
		{"the incident in capitals", "Write `EVERY a = A -> AND NOT B[x == 1] FOR 5 MIN` for an absence.\n", "-> before and/not"},
		{"the incident in capitals, prose", "Write EVERY a = A -> NOT B[x == 1] FOR 5 MIN for an absence.\n", "-> before and/not"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if f := markdownFaults(c.md); !anyFaultContains(f, c.want) {
				t.Errorf("%s gives no %q fault: %q -> %q", c.name, c.want, c.md, f)
			}
		})
	}
}

// TestCheckMarkdownRefusesADoubledLeadingComma: the leading-comma binding (the notation E-PART-002's pinned fix uses)
// applies once: one leading comma is the notation; a second is a typo the language refuses, so a doubled comma does
// not bind away and the span gives a fault.
func TestCheckMarkdownRefusesADoubledLeadingComma(t *testing.T) {
	t.Parallel()
	if f := markdownFaults("Fix: `, k of S`<!--cep-meta:partkey-->.\n"); len(f) != 0 {
		t.Fatalf("control: one leading comma is the notation: %q", f)
	}
	md := "Fix: `, , k of S`<!--cep-meta:partkey-->.\n"
	if f := markdownFaults(md); len(f) == 0 {
		t.Errorf("a doubled leading comma binds away and the span passes: %q", md)
	}
}

func TestCheckMarkdownReadsTextsAsAReaderSeesThem(t *testing.T) {
	t.Parallel()
	twice := []invalidExample{{File: fragDoc, Span: "every D", Stage: stageGrammar}, {File: fragDoc, Span: "every D", Stage: stageGrammar}}
	for _, c := range []fragCase{
		{name: "a fence never closed hides every line after it", md: "```text\nintro\n\nThe clause `within 5`<!--cep:within--> closes it.\n",
			want: []fragFault{{1, "fence never closes"}}},
		{name: "the arrow as an entity", md: "Never write a -&gt; and not B[x == 1] for 5 min.\n",
			want: []fragFault{{1, "-> before and/not"}}},
		{name: "the arrow as a numeric entity", md: "Never write a -&#62; not B[x == 1] for 5 min.\n",
			want: []fragFault{{1, "-> before and/not"}}},
		{name: "the arrow as &rarr;", md: "Never write a &rarr; not B for D.\n",
			want: []fragFault{{1, "-> before and/not"}}},
		{name: "a zero-width space", md: "Never write a ->​and not B for D.\n",
			want: []fragFault{{1, "-> before and/not"}}},
		{name: "strikethrough between the words", md: "Never write a -> ~~and~~ not B for D.\n",
			want: []fragFault{{1, "-> before and/not"}}},
		{name: "wrapped in a list item, named at the line the shape starts on", md: "Intro.\n\n- first\n- never a ->\n  and not B for D\n",
			want: []fragFault{{4, "-> before and/not"}}},
		{name: "two list items are two texts", md: "* a step ->\n* not a form\n"},
		{name: "two paragraphs are two texts", md: "A step ->\n\nnot a form.\n"},
		{name: "two table rows are two texts", md: "| a | -> |\n| not | b |\n"},
		{name: "an HTML block after a heading is refused", md: "## Example\n<pre>\nfrom S\n</pre>\n",
			want: []fragFault{{2, "HTML block"}}},
		{name: "an unbound placeholder in an unmarked span is named", md: "Form: `partition by <key> of <Strem>`.\n",
			want: []fragFault{{1, "unknown placeholder <Strem>"}}},
		{name: "a span listed twice covers two occurrences", invalid: twice,
			md: "Not `every D`<!--cep-invalid:within-->, nor `every D`<!--cep-invalid:within-->.\n"},
		{name: "a span listed twice and written once", invalid: twice,
			md: "Not `every D`<!--cep-invalid:within-->.\n", want: []fragFault{{0, "listed invalid example not found: every D (listed 2 times, found 1)"}}},
		{name: "a listed lowering example parses at no kind", invalid: []invalidExample{{File: fragDoc, Span: "1.5 min", Stage: stageLowering}},
			md: "Not `1.5 min`<!--cep-invalid:duration-->.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			faults := checkMarkdown(fragDoc, c.md, c.invalid)
			assertFaults(t, faults, c.want)
		})
	}
}
