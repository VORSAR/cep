package parser

// The parseError contract: one whole-program input per branch of parseError (parseerror.go) and of lexError
// (parse.go), reached through Parse and through each wrapped clause — for, output first every, within, after match,
// late events, the partition keys and ttl — with the code, the line:col and the message Parse gives. A production
// that renames what participle expects moves a key parseError reads; this table is what sees it.

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// patternProgram is a valid program with a pattern rule that states every clause the grammar wraps: the partition's
// keys and ttl (line 6), the chain (7), within (8), after match (9), late events (10) and output first every (12).
const patternProgram = "language cep/0.1;\n" +
	"stream S (a string, ts timestamp) time ts watermark bounded 1 min;\n" +
	"stream T (a string, ts timestamp);\n" +
	"rule R\n" +
	"  intent 'x'\n" +
	"  partition by a of S ttl 1 hour\n" +
	"  from every e1 = S[a == 'x'] -> e2 = S[a == 'y']\n" +
	"  within 5 min\n" +
	"  after match skip past last\n" +
	"  late events drop\n" +
	"  select e1.a\n" +
	"  output first every 1 min\n" +
	"  insert into T;\n"

// windowProgram is a valid program with a window rule (line 7: the window, its emit and its late events).
const windowProgram = "language cep/0.1;\n" +
	"stream S (a string, ts timestamp) time ts watermark bounded 1 min;\n" +
	"stream T (a string, ts timestamp);\n" +
	"rule W\n" +
	"  intent 'x'\n" +
	"  partition by a of S ttl 1 hour\n" +
	"  from S[a == 'x'] window cron('0 0 * * *', 'UTC') emit on close late events drop\n" +
	"  select a\n" +
	"  insert into T;\n"

// arrowBeforeAbsenceProgram is the incident's rule: an absence written after a `->` (line 7).
const arrowBeforeAbsenceProgram = "language cep/0.1;\n" +
	"stream A (x int, ts timestamp) time ts watermark bounded 1 min;\n" +
	"stream B (x int, ts timestamp);\n" +
	"rule R\n" +
	"  intent 'x'\n" +
	"  partition by x of A ttl 1 hour\n" +
	"  from every a = A[x == 1] -> and not B[x == 1] for 5 min\n" +
	"  within 5 min\n" +
	"  after match skip past last\n" +
	"  late events drop\n" +
	"  select a.x\n" +
	"  insert into B;\n"

// invalidCorpusDir is docs/language/invalid, seen from this package's directory.
const invalidCorpusDir = "../../docs/language/invalid"

// editProgram applies each (old, new) pair once, in order, to base; it fails the test, naming the pair, when base does
// not hold an old text or the texts are odd in number (a broken row).
func editProgram(t testing.TB, base string, pairs ...string) string {
	t.Helper()
	if len(pairs)%2 != 0 {
		t.Fatalf("editProgram: %d texts, not (old, new) pairs; the last is %q", len(pairs), pairs[len(pairs)-1])
	}
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(base, pairs[i]) {
			t.Fatalf("editProgram: the program does not hold %q", pairs[i])
		}
		base = strings.Replace(base, pairs[i], pairs[i+1], 1)
	}
	return base
}

type parseErrorRow struct {
	name      string // branch / the clause it is reached through
	src       string
	code      string
	line, col int
	msg       string
}

// parseErrorRows is one row per branch, with the code, position and message Parse gives. Rows marked "(names a type)"
// in their name are the fallbacks where participle's own message names a grammar.go type: ruleWords gives what was
// expected in rule words, and TestParseErrorMessagesNameNoGrammarType checks that no type name is left.
func parseErrorRows(t testing.TB) []parseErrorRow {
	return []parseErrorRow{
		// The valid programs the rows edit (no error).
		{"valid/pattern", patternProgram, "", 0, 0, ""},
		{"valid/window", windowProgram, "", 0, 0, ""},
		{"valid/idle after", editProgram(t, patternProgram, "bounded 1 min;", "bounded 1 min idle after 5 min;"), "", 0, 0, ""},
		{"valid/window delay", editProgram(t, windowProgram, "cron('0 0 * * *', 'UTC') emit on close", "delay(5 min) emit on due"), "", 0, 0, ""},

		// case kind == "BadComment"
		{"E-CMT-001/before select", editProgram(t, patternProgram, "  select e1.a\n", "  /* open\n  select e1.a\n"),
			"E-CMT-001", 11, 3, "the block comment never closes"},
		// case at == 0
		// Also parseError's operand row ":129 at the start" (the refused token found by line and column).
		{"E-PRAG-001/a stream first", editProgram(t, patternProgram, "language cep/0.1;\n", ""),
			"E-PRAG-001", 1, 1, "the file does not start with the version pragma"},
		{"E-PRAG-001/a rule first", "rule R intent 'x' from S select a insert into T;\n",
			"E-PRAG-001", 1, 1, "the file does not start with the version pragma"},
		// case reservedFuture
		// Also parseError's operand row ":172 reserved" (a reserved word).
		{"E-RES-001/before select", editProgram(t, patternProgram, "  select e1.a\n", "  group by a\n  select e1.a\n"),
			"E-RES-001", 11, 3, "group is reserved for a later version"},
		// case Keyword expecting a name
		// Also parseError's operand row ":172/:184 a keyword where a name goes" (a reserved word).
		{"E-KW-001/rule name", editProgram(t, patternProgram, "rule R\n", "rule select\n"),
			"E-KW-001", 4, 6, "select is a reserved word, so it cannot be a name"},
		// case MixedKeyword
		// Also parseError's operand row ":182/:184 a mixed-case keyword before a keyword".
		{"E-KW-002/from", editProgram(t, patternProgram, "  from every", "  FROM every"),
			"E-KW-002", 7, 3, "keywords are lowercase: write from"},
		{"E-KW-002/within", editProgram(t, patternProgram, "  within 5 min", "  WITHIN 5 min"),
			"E-KW-002", 8, 3, "keywords are lowercase: write within"},
		// case synonyms
		// Also parseError's operand row ":188 a synonym".
		{"E-SYN-001 synonym/chain followed", editProgram(t, patternProgram, "-> e2", "followed by e2"),
			"E-SYN-001", 7, 31, "followed is not a construct of this language; the canonical form is `->`"},
		{"E-SYN-001 synonym/chain unless", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "unless S[a == 'y'] for 5 min"),
			"E-SYN-001", 7, 31, "unless is not a construct of this language; the canonical form is `and not … for <duration>`"},
		{"E-SYN-001 synonym/within", editProgram(t, patternProgram, "  within 5 min", "  timeout 5 min"),
			"E-SYN-001", 8, 3, "timeout is not a construct of this language; the canonical form is `within <duration>`"},
		// case unsuffixed (in a filter: the filter re-parse path; in select: the whole-file parse)
		// Also parseError's operand row ":148/:191 a filter refused inside".
		{"E-TXT-001/filter", editProgram(t, patternProgram, "a == 'x'", "a has 'x'"),
			"E-TXT-001", 7, 23, "has has no case mode"},
		{"E-TXT-001/select", editProgram(t, patternProgram, "  select e1.a\n", "  select e1.a contains 'x'\n"),
			"E-TXT-001", 11, 15, "contains has no case mode"},
		// case `=` after `from <ident>`
		// Also parseError's operand row ":193 the restart marker".
		{"E-PAT-003/from", editProgram(t, patternProgram, "from every e1", "from e1"),
			"E-PAT-003", 7, 11, "the pattern has no restart marker"},
		// case `=`
		// Also parseError's operand row ":193 = in a filter".
		{"E-SYN-002/filter", editProgram(t, patternProgram, "a == 'x'", "a = 'x'"),
			"E-SYN-002", 7, 23, "= is not an operator here"},
		{"E-SYN-002/select", editProgram(t, patternProgram, "  select e1.a\n", "  select e1.a = 'x'\n"),
			"E-SYN-002", 11, 15, "= is not an operator here"},
		// case `(` after `in`
		// Also parseError's operand row ":197 a list after in".
		{"E-SYN-003/filter", editProgram(t, patternProgram, "a == 'x'", "a in ('x', 'y')"),
			"E-SYN-003", 7, 26, "in takes a table name, not a list"},
		// case `*` after `select`
		// Also parseError's operand row ":199 select *".
		{"E-SYN-004/select", editProgram(t, patternProgram, "  select e1.a\n", "  select *\n"),
			"E-SYN-004", 11, 10, "select * is not allowed"},
		// case `and` expecting PosElem
		// Also parseError's operand row ":201 no positive step".
		{"E-PAT-005/chain", editProgram(t, patternProgram, "every e1 = S[a == 'x'] -> e2 = S[a == 'y']", "every and not S[a == 'y'] for 5 min"),
			"E-PAT-005", 7, 14, "the pattern has no positive step"},
		// case `)` after `( <string>`
		// Also parseError's operand row ":203 cron without its timezone".
		{"E-WIN-001/window", editProgram(t, windowProgram, "cron('0 0 * * *', 'UTC')", "cron('0 0 * * *')"),
			"E-WIN-001", 7, 43, "cron needs its timezone"},
		// case Number expecting DurationOrParam / Duration — through each clause that wraps a duration
		// Also parseError's operand row ":129 a column a token on line 1 shares, a line another token starts" (the
		// refused token found by line and column).
		{"E-DUR-001/within", editProgram(t, patternProgram, "  within 5 min", "  within 5"),
			"E-DUR-001", 8, 10, "5 has no unit"},
		// Also parseError's operand row ":205 for 5" (a number where a duration goes).
		{"E-DUR-001/for", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "and not S[a == 'y'] for 5"),
			"E-DUR-001", 7, 55, "5 has no unit"},
		{"E-DUR-001/partition ttl", editProgram(t, patternProgram, "ttl 1 hour", "ttl 1"),
			"E-DUR-001", 6, 27, "1 has no unit"},
		{"E-DUR-001/output first every", editProgram(t, patternProgram, "output first every 1 min", "output first every 1"),
			"E-DUR-001", 12, 22, "1 has no unit"},
		{"E-DUR-001/late events allow", editProgram(t, patternProgram, "late events drop", "late events allow 5"),
			"E-DUR-001", 10, 21, "5 has no unit"},
		// case expects "for"
		// Also parseError's operand row ":207 no bound" (the absence's bound).
		{"E-PAT-004/for", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "and not S[a == 'y']"),
			"E-PAT-004", 8, 3, "the absence has no bound"},
		// the clauseStart loop: a missing clause, one row per key
		// Also parseError's operand row ":207 a missing clause" (the absence's bound).
		{"E-INT-001/intent missing", editProgram(t, patternProgram, "  intent 'x'\n", ""),
			"E-INT-001", 5, 3, "the intent clause is missing"},
		{"E-PAT-001/within missing", editProgram(t, patternProgram, "  within 5 min\n", ""),
			"E-PAT-001", 8, 3, "the within clause is missing"},
		{"E-PAT-002/after match missing", editProgram(t, patternProgram, "  after match skip past last\n", ""),
			"E-PAT-002", 9, 3, "the after clause is missing"},
		{"E-LATE-001/late events missing, pattern", editProgram(t, patternProgram, "  late events drop\n", ""),
			"E-LATE-001", 10, 3, "the late clause is missing"},
		{"E-LATE-001/late events missing, window", editProgram(t, windowProgram, " late events drop", ""),
			"E-LATE-001", 8, 3, "the late clause is missing"},
		{"E-EMIT-001/emit missing", editProgram(t, windowProgram, " emit on close", ""),
			"E-EMIT-001", 7, 52, "the emit clause is missing"},
		{"E-TTL-001/ttl missing", editProgram(t, patternProgram, " ttl 1 hour", ""),
			"E-TTL-001", 7, 3, "the ttl clause is missing"},
		// the clauseStart loop: the clause is later in the statement (E-ORD-001), one row per key
		{"E-ORD-001/within after after match", editProgram(t, patternProgram, "  within 5 min\n  after match skip past last\n", "  after match skip past last\n  within 5 min\n"),
			"E-ORD-001", 8, 3, "clauses are out of order: within comes before after"},
		{"E-ORD-001/after match after late events", editProgram(t, patternProgram, "  after match skip past last\n  late events drop\n", "  late events drop\n  after match skip past last\n"),
			"E-ORD-001", 9, 3, "clauses are out of order: after comes before late"},
		// Also parseError's operand row ":160 the clause written later in the statement".
		{"E-ORD-001/intent after partition", editProgram(t, patternProgram, "  intent 'x'\n  partition by a of S ttl 1 hour\n", "  partition by a of S ttl 1 hour\n  intent 'x'\n"),
			"E-ORD-001", 5, 3, "clauses are out of order: intent comes before partition"},
		{"E-ORD-001/late events after select", editProgram(t, patternProgram, "  late events drop\n  select e1.a\n", "  select e1.a\n  late events drop\n"),
			"E-ORD-001", 10, 3, "clauses are out of order: late comes before select"},
		{"E-ORD-001/emit after late events", editProgram(t, windowProgram, " emit on close late events drop", " late events drop emit on close"),
			"E-ORD-001", 7, 52, "clauses are out of order: emit comes before late"},
		{"E-ORD-001/ttl after from", editProgram(t, patternProgram, " ttl 1 hour\n", "\n", "  within 5 min\n", "  within 5 min ttl 1 hour\n"),
			"E-ORD-001", 7, 3, "clauses are out of order: ttl comes before from"},
		// A malformed chain (`-> ->`, a trailing `->`, `-> not`) and a broken filter (`S[a == ]`) are pinned in
		// bareDurationAndMissingStepRows, arrowBeforeAbsenceRows and TestParseErrorFilterPlacedAtTheBracket.
		// parseError's ruleWords fallback (E-SYN-001), through each wrapped clause
		// Also parseError's operand row ":205 a name where a duration goes" (a number where a duration goes).
		{"E-SYN-001 fallback/within (names a type)", editProgram(t, patternProgram, "  within 5 min", "  within min"),
			"E-SYN-001", 8, 10, `unexpected token "min"; expected a duration or ${param}`},
		{"E-SYN-001 fallback/for (names a type)", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "and not S[a == 'y'] for min"),
			"E-SYN-001", 7, 55, `unexpected token "min"; expected a duration or ${param}`},
		{"E-SYN-001 fallback/partition ttl (names a type)", editProgram(t, patternProgram, "ttl 1 hour", "ttl hour"),
			"E-SYN-001", 6, 27, `unexpected token "hour"; expected a duration or ${param}`},
		{"E-SYN-001 fallback/output first every (names a type)", editProgram(t, patternProgram, "output first every 1 min", "output first every min"),
			"E-SYN-001", 12, 22, `unexpected token "min"; expected a duration or ${param}`},
		{"E-SYN-001 fallback/output first, no every (names a type)", editProgram(t, patternProgram, "output first every 1 min", "output first 1 min"),
			"E-SYN-001", 12, 3, `unexpected token "output"; expected insert`},
		{"E-SYN-001 fallback/late events (names a type)", editProgram(t, patternProgram, "late events drop", "late events keep"),
			"E-SYN-001", 10, 15, `unexpected token "keep"; expected drop or allow <duration>`},
		{"E-SYN-001 fallback/late events allow (names a type)", editProgram(t, patternProgram, "late events drop", "late events allow min"),
			"E-SYN-001", 10, 21, `unexpected token "min"; expected a duration or ${param}`},
		{"E-SYN-001 fallback/after match", editProgram(t, patternProgram, "after match skip past last", "after match skip past first"),
			"E-SYN-001", 9, 25, `unexpected token "first"; expected last`},
		{"E-SYN-001 fallback/partition key missing (names a type)", editProgram(t, patternProgram, "partition by a of S", "partition by of S"),
			"E-SYN-001", 6, 3, `unexpected token "partition"; expected from`},
		{"E-SYN-001 fallback/partition key without of (names a type)", editProgram(t, patternProgram, "partition by a of S", "partition by a S"),
			"E-SYN-001", 6, 18, `unexpected token "S"; expected of`},
		{"E-SYN-001 fallback/partition key group (names a type)", editProgram(t, patternProgram, "partition by a of S", "partition by (a, ) of S"),
			"E-SYN-001", 6, 3, `unexpected token "partition"; expected from`},
		// Bare integers where a duration is taken outside the rule body are pinned in bareDurationAndMissingStepRows.

		// lexError (parse.go): the character at the refused position says why; else the ruleWords fallback.
		{"lexError E-STR-001/single quote", editProgram(t, patternProgram, "  select e1.a\n", "  select 'x\n"),
			"E-STR-001", 11, 10, "a single-quoted string does not end on its line"},
		{"lexError E-STR-001/double quote", editProgram(t, patternProgram, "a == 'x'", "a == \"x"),
			"E-STR-001", 7, 26, "a double-quoted string does not end on its line"},
		{"lexError E-SYN-001/backticked name", editProgram(t, patternProgram, "stream T (a string", "stream `9T (a string"),
			"E-SYN-001", 3, 8, "a backticked name starts with an ASCII letter or `_`, holds only ASCII letters, digits, `_`, `-`, `.` and spaces, and closes on its line"},
		{"lexError E-SYN-001 fallback/select", editProgram(t, patternProgram, "  select e1.a\n", "  select e1.a § \n"),
			"E-SYN-001", 11, 15, `lexer: invalid input text "§ \n  output firs..."`},
	}
}

func checkParseError(t *testing.T, r parseErrorRow) {
	t.Helper()
	_, err := Parse("t.cep", r.src)
	if r.code == "" {
		if err != nil {
			t.Fatalf("Parse refused a valid program: %v", err)
		}
		return
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("Parse gave %v (%T); want %s at %d:%d %q", err, err, r.code, r.line, r.col, r.msg)
	}
	if e.Code != r.code || e.Line != r.line || e.Col != r.col || e.Msg != r.msg {
		t.Errorf("Parse gave\n  %s at %d:%d %q\nwant\n  %s at %d:%d %q", e.Code, e.Line, e.Col, e.Msg, r.code, r.line, r.col, r.msg)
	}
}

// TestParseErrorGivesEachBranchItsCodePositionAndMessage pins, for one input per parseError branch through each wrapped clause, the code, the
// position and the message Parse gives.
func TestParseErrorGivesEachBranchItsCodePositionAndMessage(t *testing.T) {
	for _, r := range parseErrorRows(t) {
		t.Run(r.name, func(t *testing.T) { checkParseError(t, r) })
	}
	// parseError's first branch: an error that is not participle's (not reachable through Parse today).
	t.Run("E-SYN-001/not a participle error", func(t *testing.T) {
		e := parseError("t.cep", nil, errors.New("boom"))
		if e.Code != "E-SYN-001" || e.Line != 1 || e.Col != 1 || e.Msg != "boom" {
			t.Errorf("parseError gave %s at %d:%d %q; want E-SYN-001 at 1:1 %q", e.Code, e.Line, e.Col, e.Msg, "boom")
		}
		if want := fixes["E-SYN-001"]; want == "" || e.Fix != want {
			t.Errorf("parseError's fix %q; want the catalogue's E-SYN-001 fix %q", e.Fix, want)
		}
		if got, want := e.Error(), "t.cep:1:1: E-SYN-001: boom. Fix: "+fixes["E-SYN-001"]; got != want {
			t.Errorf("parseError's text %q; want %q", got, want)
		}
	})
	// lexError's first branch, the same fallback (not reachable through Parse or ParseLiteral today).
	t.Run("E-SYN-001/not a participle error from the lexer", func(t *testing.T) {
		e := lexError("t.cep", "", errors.New("boom"))
		if e.Code != "E-SYN-001" || e.Line != 1 || e.Col != 1 || e.Msg != "boom" {
			t.Errorf("lexError gave %s at %d:%d %q; want E-SYN-001 at 1:1 %q", e.Code, e.Line, e.Col, e.Msg, "boom")
		}
		if want := fixes["E-SYN-001"]; want == "" || e.Fix != want {
			t.Errorf("lexError's fix %q; want the catalogue's E-SYN-001 fix %q", e.Fix, want)
		}
		if got, want := e.Error(), "t.cep:1:1: E-SYN-001: boom. Fix: "+fixes["E-SYN-001"]; got != want {
			t.Errorf("lexError's text %q; want %q", got, want)
		}
	})
}

// arrowBeforeAbsenceRows: the incident's whole program is E-PAT-005 at the `and`, with a message that says to drop the `->`;
// `-> not` with no and is the same mistake; and the neighbours that must not move.
func arrowBeforeAbsenceRows(t testing.TB) []parseErrorRow {
	return []parseErrorRow{
		// `-> and not`: E-PAT-005 at the `and`, before any out-of-order clause after it.
		// Also parseError's operand row ":177 the incident".
		{"the incident", arrowBeforeAbsenceProgram,
			"E-PAT-005", 7, 31, "an absence follows its step directly: drop the -> before and not"},
		{"the incident at the second ->", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "-> e2 = S[a == 'y'] -> and not S[a == 'z'] for 5 min"),
			"E-PAT-005", 7, 54, "an absence follows its step directly: drop the -> before and not"},
		{"the incident, then an out-of-order clause: the incident wins", editProgram(t, arrowBeforeAbsenceProgram,
			"  within 5 min\n  after match skip past last\n", "  after match skip past last\n  within 5 min\n"),
			"E-PAT-005", 7, 31, "an absence follows its step directly: drop the -> before and not"},
		// `-> not`, no and: the same mistake, at the `not`, with the message that says to write and not.
		// Also parseError's operand row ":179 -> not".
		{"-> not, no and", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "-> not S[a == 'y'] for 5 min"),
			"E-PAT-005", 7, 34, "an absence is written and not, straight after its step: write and not instead of -> not"},
		{"the incident without its and", editProgram(t, arrowBeforeAbsenceProgram, "-> and not", "-> not"),
			"E-PAT-005", 7, 31, "an absence is written and not, straight after its step: write and not instead of -> not"},
		// An out-of-order clause before the incident is named first.
		{"an out-of-order clause, then the incident: the clause wins", editProgram(t, arrowBeforeAbsenceProgram,
			"  intent 'x'\n  partition by x of A ttl 1 hour\n", "  partition by x of A ttl 1 hour\n  intent 'x'\n"),
			"E-ORD-001", 5, 3, "clauses are out of order: intent comes before partition"},
	}
}

// TestParseErrorNamesAnArrowBeforeAnAbsence pins arrowBeforeAbsenceRows; the e-pat-005 file, an absence with no positive step, keeps
// E-PAT-005 at 8:14 with its own message.
func TestParseErrorNamesAnArrowBeforeAnAbsence(t *testing.T) {
	for _, r := range arrowBeforeAbsenceRows(t) {
		t.Run(r.name, func(t *testing.T) { checkParseError(t, r) })
	}
	t.Run("every and not R[…] for 5 min: the e-pat-005 file", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(invalidCorpusDir, "e-pat-005-absence-only-pattern.cep"))
		if err != nil {
			t.Fatal(err)
		}
		checkParseError(t, parseErrorRow{src: string(data), code: "E-PAT-005", line: 8, col: 14, msg: "the pattern has no positive step"})
	})
}

// bareDurationAndMissingStepRows: a bare number where a duration belongs outside the rule body is E-DUR-001 at the number; a `->` with
// no step after it is E-PAT-005 "a step must follow ->" at the token after the `->`.
func bareDurationAndMissingStepRows(t testing.TB) []parseErrorRow {
	return []parseErrorRow{
		// A bare number as the watermark's bound.
		// Also parseError's operand row ":219 bounded 1" (the bare-duration check: a bare number found, and a unit
		// after it gets the parse past it).
		{"F3/watermark bounded 1", editProgram(t, patternProgram, "bounded 1 min", "bounded 1"),
			"E-DUR-001", 2, 61, "1 has no unit"},
		// A bare number after idle after.
		{"F3/idle after 5", editProgram(t, patternProgram, "bounded 1 min;", "bounded 1 min idle after 5;"),
			"E-DUR-001", 2, 78, "5 has no unit"},
		// A bare number in a window's delay.
		{"F3/window delay(5)", editProgram(t, windowProgram, "cron('0 0 * * *', 'UTC') emit on close", "delay(5) emit on due"),
			"E-DUR-001", 7, 33, "5 has no unit"},
		// A `->` straight after a `->`: E-PAT-005 at the second.
		{"F5/-> ->", editProgram(t, patternProgram, "-> e2 = S", "-> -> e2 = S"),
			"E-PAT-005", 7, 34, "a step must follow ->"},
		// A trailing `->`: E-PAT-005 at the clause after it.
		// Also parseError's operand row ":182 a trailing -> before within".
		{"F5/a trailing -> before within", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "->"),
			"E-PAT-005", 8, 3, "a step must follow ->"},
		// `-> and S[…]`, no not: the same answer at the and.
		// Also parseError's operand row ":177/:179 -> and, no not".
		{"F5/-> and, no not", editProgram(t, arrowBeforeAbsenceProgram, "-> and not B[x == 1] for 5 min", "-> and B[x == 1]"),
			"E-PAT-005", 7, 31, "a step must follow ->"},
		// A bare number is named only where participle stopped at the clause it backed out of, and only when a unit
		// after the number lets the parse get past it: an earlier mistake is named first.
		// Also parseError's operand row ":191 a name that is neither".
		{"F3/a missing comma before bounded 1", editProgram(t, patternProgram, "stream S (a string, ts timestamp) time ts watermark bounded 1 min;", "stream S (a string ts timestamp) time ts watermark bounded 1;"),
			"E-SYN-001", 2, 20, `unexpected token "ts"; expected )`},
		{"F3/a missing comma before idle after 5", editProgram(t, patternProgram, "stream S (a string, ts timestamp) time ts watermark bounded 1 min;", "stream S (a string ts timestamp) time ts watermark bounded 1 min idle after 5;"),
			"E-SYN-001", 2, 20, `unexpected token "ts"; expected )`},
		// Also parseError's operand row ":219 a bare number a unit does not mend" (the bare-duration check: a bare
		// number found, and a unit after it gets the parse past it).
		{"F3/a misspelt watermark before bounded 1", editProgram(t, patternProgram, "time ts watermark bounded 1 min;", "time ts watermarkk bounded 1;"),
			"E-SYN-001", 2, 35, `unexpected token "time"; expected ;`},
	}
}

// TestParseErrorNamesABareDurationAndAMissingStep pins bareDurationAndMissingStepRows: bare numbers in a duration slot outside the rule body, and a `->` with no
// step after it.
func TestParseErrorNamesABareDurationAndAMissingStep(t *testing.T) {
	for _, r := range bareDurationAndMissingStepRows(t) {
		t.Run(r.name, func(t *testing.T) { checkParseError(t, r) })
	}
}

// TestParseErrorFilterPlacedAtTheBracket: a broken filter is E-SYN-001 at its `]`, and the message names the `]`,
// never an end of input the user did not write. The message's expected part (ruleWords') is not pinned here.
func TestParseErrorFilterPlacedAtTheBracket(t *testing.T) {
	for _, r := range []parseErrorRow{
		{"a pattern step's filter", editProgram(t, patternProgram, "a == 'x'", "a == "), "E-SYN-001", 7, 26, ""},
		{"a window rule's filter", editProgram(t, windowProgram, "a == 'x'", "a == "), "E-SYN-001", 7, 15, ""},
	} {
		t.Run(r.name, func(t *testing.T) {
			_, err := Parse("t.cep", r.src)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("Parse gave %v (%T); want %s at %d:%d", err, err, r.code, r.line, r.col)
			}
			if e.Code != r.code || e.Line != r.line || e.Col != r.col {
				t.Errorf("Parse gave %s at %d:%d %q; want %s at %d:%d (the ])", e.Code, e.Line, e.Col, e.Msg, r.code, r.line, r.col)
			}
			if !strings.Contains(e.Msg, `unexpected token "]"`) || strings.Contains(e.Msg, "<EOF>") {
				t.Errorf("the message %q: want it to name the ] (unexpected token \"]\"), not <EOF>", e.Msg)
			}
		})
	}
}

// verbatimTokenRows: a failing program whose unexpected token is a name spelled like a grammar.go type (Step, Source,
// Record, Duration). The message keeps the token as written — ruleWords rewrites the expected part only — and
// names no grammar type outside quotes. msg is the whole message, or a prefix when it ends in "; expected ".
func verbatimTokenRows(t testing.TB) []parseErrorRow {
	return []parseErrorRow{
		// participle's expected part names NameTok; the message says of, and keeps Step as written.
		{"Step after a partition key", editProgram(t, patternProgram, "partition by a of S", "partition by a Step"),
			"E-SYN-001", 6, 18, `unexpected token "Step"; expected of`},
		// participle expects a keyword only; the message keeps Source as written.
		{"Source after skip past", editProgram(t, patternProgram, "after match skip past last", "after match skip past Source"),
			"E-SYN-001", 9, 25, `unexpected token "Source"; expected last`},
		// A declared stream named Record where a duration belongs: participle's expected part names DurationOrParam
		// and LateClause; the message says a duration or ${param}.
		{"Record, a declared stream, after within", editProgram(t, patternProgram, "stream T (", "stream Record (", "insert into T;", "insert into Record;", "  within 5 min", "  within Record"),
			"E-SYN-001", 8, 10, `unexpected token "Record"; expected a duration or ${param}`},
		// A name spelled like the type the expected part names: replacing whole names in the whole message would
		// rewrite the token too.
		{"DurationOrParam where a duration belongs", editProgram(t, patternProgram, "  within 5 min", "  within DurationOrParam"),
			"E-SYN-001", 8, 10, `unexpected token "DurationOrParam"; expected a duration or ${param}`},
	}
}

// TestParseErrorKeepsTheTokenVerbatim: verbatimTokenRows; ruleWords rewrites the expected part, never the token.
func TestParseErrorKeepsTheTokenVerbatim(t *testing.T) {
	types := grammarTypeNames(t)
	for _, r := range verbatimTokenRows(t) {
		t.Run(r.name, func(t *testing.T) {
			_, err := Parse("t.cep", r.src)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("Parse gave %v (%T); want %s at %d:%d", err, err, r.code, r.line, r.col)
			}
			if e.Code != r.code || e.Line != r.line || e.Col != r.col || !strings.HasPrefix(e.Msg, r.msg) {
				t.Errorf("Parse gave\n  %s at %d:%d %q\nwant\n  %s at %d:%d, the message beginning %q", e.Code, e.Line, e.Col, e.Msg, r.code, r.line, r.col, r.msg)
			}
			if !strings.HasSuffix(r.msg, "; expected ") && e.Msg != r.msg {
				t.Errorf("the message %q moved; want %q", e.Msg, r.msg)
			}
			if found := grammarTypesIn(e.Msg, types); len(found) > 0 {
				t.Errorf("the message names grammar type(s) %v outside quotes: %q", found, e.Msg)
			}
		})
	}
}

// grammarTypeNames is every type name grammar.go declares, read from its syntax tree, so a new production joins.
func grammarTypeNames(t *testing.T) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "grammar.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	ast.Inspect(f, func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok {
			names = append(names, ts.Name.Name)
		}
		return true
	})
	if len(names) < 30 {
		t.Fatalf("grammar.go declares %d types; the reader is broken", len(names))
	}
	slices.Sort(names)
	return names
}

// quotedRun is a double-quoted run in participle's message: the token found, or a literal the grammar expects —
// the user's text or a keyword, never a type name.
var quotedRun = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// grammarTypesIn names the grammar types msg holds as whole words, outside quoted runs.
func grammarTypesIn(msg string, types []string) []string {
	bare := quotedRun.ReplaceAllString(msg, `""`)
	var found []string
	for _, ty := range types {
		if regexp.MustCompile(`\b` + ty + `\b`).MatchString(bare) {
			found = append(found, ty)
		}
	}
	return found
}

// TestParseErrorMessagesNameNoGrammarType: no message a user reads names a grammar.go type, over every documented
// invalid file and this file's inputs.
func TestParseErrorMessagesNameNoGrammarType(t *testing.T) {
	types := grammarTypeNames(t)
	type input struct{ name, src string }
	var inputs []input
	paths, err := filepath.Glob(filepath.Join(invalidCorpusDir, "*.cep"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no invalid files under %s (%v)", invalidCorpusDir, err)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, input{"invalid/" + filepath.Base(path), string(data)})
	}
	for _, r := range slices.Concat(parseErrorRows(t), arrowBeforeAbsenceRows(t), bareDurationAndMissingStepRows(t), verbatimTokenRows(t)) {
		inputs = append(inputs, input{"table/" + r.name, r.src})
	}
	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			_, err := Parse("t.cep", in.src)
			var e *Error
			if !errors.As(err, &e) {
				return // a valid program: no message
			}
			if found := grammarTypesIn(e.Msg, types); len(found) > 0 {
				t.Errorf("%s at %d:%d: the message names grammar type(s) %v: %q", e.Code, e.Line, e.Col, found, e.Msg)
			}
		})
	}
}

// TestParseErrorTypeReaderSeesTypes keeps the message test honest: the reader finds the type names a leaking message
// holds outside quotes, and ignores a quoted token that happens to share a type's name.
func TestParseErrorTypeReaderSeesTypes(t *testing.T) {
	types := grammarTypeNames(t)
	for _, want := range []string{"DurationOrParam", "LateClause", "NameTok", "Body", "SelectClause", "Extra"} {
		if !slices.Contains(types, want) {
			t.Errorf("the grammar.go reader misses %s", want)
		}
	}
	if got := grammarTypesIn(`unexpected token "min" (expected DurationOrParam)`, types); !slices.Equal(got, []string{"DurationOrParam"}) {
		t.Errorf("grammarTypesIn on a leaking message = %v; want [DurationOrParam]", got)
	}
	if got := grammarTypesIn(`unexpected token "Body" (expected ";")`, types); len(got) != 0 {
		t.Errorf("grammarTypesIn counted a quoted token: %v", got)
	}
}
