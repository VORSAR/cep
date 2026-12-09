package parser

// parseError's operand nets: one whole-program row per operand of each compound condition in parseError and its
// helpers, the row on which that operand alone decides the answer; and the first-match order across parseError's
// groups (start, arrow, name, operator, missing part, bound, then the clause loop and the bare-duration check), one input
// with two faults per boundary the groups do not keep apart by the refused token alone. The programs edit
// parseerror_contract_test.go's patternProgram, windowProgram and arrowBeforeAbsenceProgram; a row's E-SYN-001 fallback message is
// participle's expected notation in rule words (ruleWords).

import "testing"

const followedMessage = "followed is not a construct of this language; the canonical form is `->`"

func peoOperandRows(t testing.TB) []parseErrorRow {
	return []parseErrorRow{
		// :135 tok's range past the end: participle stops at the end of input.
		{":135 the end of input", editProgram(t, patternProgram, "  insert into T;\n", "  insert into T\n"),
			"E-SYN-001", 13, 16, `unexpected token "<EOF>"; expected ;`},
		// :148 the filter's error: an end of input becomes its `]`; another token stays.
		{":148 a filter that ends early", editProgram(t, patternProgram, "a == 'x'", "a == "),
			"E-SYN-001", 7, 26, `unexpected token "]"; expected a name`},
		// :160 later's scan for the clause's word, from the refused token to the statement's ; or the end of input.
		{":160 the clause's word only after the statement's ;", editProgram(t, patternProgram, "  intent 'x'\n", "", "  insert into T;\n", "  insert into T;\nintent\n"),
			"E-INT-001", 5, 3, "the intent clause is missing"},
		{":160 no ; before the end of input", editProgram(t, patternProgram, "  intent 'x'\n", "", "  insert into T;\n", "  insert into T\n"),
			"E-INT-001", 5, 3, "the intent clause is missing"},
		// :177 -> and not.
		{":177 and not after a synonym", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "followed and not S[a == 'y'] for 5 min"),
			"E-SYN-001", 7, 31, followedMessage},
		{":177 -> then a keyword then not", editProgram(t, patternProgram, "-> e2 = S[a == 'y']\n  within 5 min", "->\n  within not 5 min"),
			"E-PAT-005", 8, 3, "a step must follow ->"},
		// :179 -> not.
		{":179 not after a synonym", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "followed not S[a == 'y'] for 5 min"),
			"E-SYN-001", 7, 31, followedMessage},
		// :182 -> with nothing that begins a step after it.
		{":182 a -> refused before a step", editProgram(t, patternProgram, "-> e2 = S[a == 'y']", "and not S[a == 'y'] -> e2 = S[a == 'y']"),
			"E-PAT-004", 7, 51, "the absence has no bound"},
		// :184 a keyword where a name goes.
		{":184/:205 a number where a name goes", editProgram(t, patternProgram, "rule R\n", "rule 5\n"),
			"E-SYN-001", 4, 6, `unexpected token "5"; expected a name`},
		{":184 a mixed-case keyword where a name goes", editProgram(t, patternProgram, "rule R\n", "rule SELECT\n"),
			"E-KW-001", 4, 6, "SELECT is a reserved word, so it cannot be a name"},
		// :193 = after from <name>.
		{":193 = after from every", editProgram(t, patternProgram, "every e1 = S", "every = S"),
			"E-SYN-002", 7, 14, "= is not an operator here"},
		{":193 a name after from <name>", editProgram(t, patternProgram, "every e1 = S[a == 'x']", "e1 S[a == 'x']"),
			"E-SYN-001", 7, 11, `unexpected token "S"; expected select`},
		// :197 ( after in.
		{":197 a number after in", editProgram(t, patternProgram, "a == 'x'", "a in 5"),
			"E-SYN-001", 7, 26, `unexpected token "5"; expected a name`},
		{":197 ( after (", editProgram(t, patternProgram, "stream T (a string", "stream T ((a string"),
			"E-SYN-001", 3, 11, `unexpected token "("; expected an attribute, <attr> <type>`},
		// :199 * after select.
		{":199 ) after select", editProgram(t, patternProgram, "  select e1.a\n", "  select )\n"),
			"E-SYN-001", 11, 10, `unexpected token ")"; expected a name`},
		{":199 * after ==", editProgram(t, patternProgram, "a == 'x'", "a == *"),
			"E-SYN-001", 7, 26, `unexpected token "*"; expected a name`},
		// :201 and where a positive step goes.
		{":201 a number where a step goes", editProgram(t, patternProgram, "every e1 = S[a == 'x'] -> e2 = S[a == 'y']", "every 5"),
			"E-SYN-001", 7, 14, `unexpected token "5"; expected a step`},
		{":201 and after late events", editProgram(t, patternProgram, "late events drop", "late events and"),
			"E-SYN-001", 10, 15, `unexpected token "and"; expected drop or allow <duration>`},
		// :203 ) after ( <string>.
		{":203 a second string after ( <string>", editProgram(t, windowProgram, "cron('0 0 * * *', 'UTC')", "cron('0 0 * * *' 'UTC')"),
			"E-SYN-001", 7, 44, `unexpected token "'UTC'"; expected ,`},
		{":203 ) after a string, no (", editProgram(t, patternProgram, "  select e1.a\n", "  select 'x')\n"),
			"E-SYN-001", 11, 13, `unexpected token ")"; expected insert`},
		{":203 ) after ( <name>", editProgram(t, patternProgram, "stream T (a string, ts timestamp)", "stream T (a)"),
			"E-SYN-001", 3, 12, `unexpected token ")"; expected string`},
		{":219 an abandoned clause with no bare number", editProgram(t, windowProgram, "cron('0 0 * * *', 'UTC') emit on close", "delay(x) emit on due"),
			"E-SYN-001", 7, 20, `unexpected token "window"; expected select`},
	}
}

func TestParseErrorMapsEachConditionToItsCode(t *testing.T) {
	t.Parallel()
	for _, r := range peoOperandRows(t) {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			checkParseError(t, r)
		})
	}
}

// TestParseErrorFirstMatchAcrossGroups: an input where two groups' cases both hold answers with the earlier one.
// The arrow, operator and missing-part groups need the refused token to be `->`, `=`/`(`/`*` and `and`/`)`, and the
// name group a Keyword, MixedKeyword or Ident, so those four never both hold; the rows pair each group with the
// start group before it (the refused token at index 0, or a reserved word where a name goes) and the name group
// with the clause loop after the bound group.
func TestParseErrorFirstMatchAcrossGroups(t *testing.T) {
	t.Parallel()
	const prag = "the file does not start with the version pragma"
	for _, r := range []parseErrorRow{
		{"start/start: a block comment at the start", "/* x\n", "E-CMT-001", 1, 1, "the block comment never closes"},
		{"start/arrow: -> not at the start", "-> not x;\n", "E-PRAG-001", 1, 1, prag},
		{"start/name: a mixed-case keyword at the start", "FROM x;\n", "E-PRAG-001", 1, 1, prag},
		{"start/name: a reserved word where a name goes", editProgram(t, patternProgram, "rule R\n", "rule group\n"),
			"E-RES-001", 4, 6, "group is reserved for a later version"},
		{"start/operator: = at the start", "= x;\n", "E-PRAG-001", 1, 1, prag},
		{"start/missing part: and at the start", "and x;\n", "E-PRAG-001", 1, 1, prag},
		{"start/bound: a number at the start", "5 x;\n", "E-PRAG-001", 1, 1, prag},
		{"name/clause loop: a synonym where within goes", editProgram(t, patternProgram, "  within 5 min", "  timeout 5 min"),
			"E-SYN-001", 8, 3, "timeout is not a construct of this language; the canonical form is `within <duration>`"},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			checkParseError(t, r)
		})
	}
}
