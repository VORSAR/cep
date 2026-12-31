package parser_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/parser"
)

// mostParts is the limit SPEC §2.5 states: an expression has at most this many parts.
const mostParts = 1000

// joiner is one operator that joins two parts, and the column where the 1,001st part starts on a line that holds a
// chain of n's and nothing before it, counted by hand: 1,000 times "n", the operator and its two spaces, and one more.
type joiner struct {
	op  string
	col int
}

func joiners() []joiner {
	return []joiner{{"and", 6001}, {"or", 5001}, {"+", 4001}, {"-", 4001}, {"*", 4001}, {"/", 4001}, {"%", 4001}}
}

// partsPlace is a place where an expression stands, with the text above and below its line. The parser reads no
// types, so a chain of any operator can stand in each.
type partsPlace struct{ name, before, after string }

func partsPlaces() []partsPlace {
	return []partsPlace{
		{"a filter", filterHead, filterTail},
		{"a filter after a comparison sign", filterHead + "n >", filterTail},
		{"a window's filter", filterHead, "] window batch() emit on batch end late events drop select 1 as v insert into Out;\n"},
		{"a select item", selectHead, selectTail},
		{"a second select item", selectHead + " n as u,", selectTail},
		{"a call's argument", selectHead + " coalesce(", ", 1) " + selectTail},
		{"brackets, a not and a minus sign", filterHead + "not (n > - (", "))" + filterTail},
		{"a first step's filter", patternHead + "a = S[", "] -> c = S" + patternTail},
		{"a later step's filter", patternHead + "a = S -> c = S[", "]" + patternTail},
		{"a pair's filter", patternHead + "(a = S and c = S[", "])" + patternTail},
		{"an absence's filter", patternHead + "a = S and not S[", "] for 5 min" + patternTail},
		{"a pattern's select item", patternHead + "a = S" + strings.TrimSuffix(patternTail, " 1 as v insert into Out;\n"),
			selectTail},
	}
}

// joined is a chain of parts n's.
func joined(op string, parts int) string { return strings.Repeat("n "+op+" ", parts-1) + "n" }

// inFilter is a program whose one filter is cond, written on the line nestLine.
func inFilter(cond string) string { return nestDecls + filterHead + "\n" + cond + "\n" + filterTail }

// wantAccepted fails the test when src is refused.
func wantAccepted(t *testing.T, name, src string) {
	t.Helper()
	if code, line, col := parseCode(t, src); code != "" {
		t.Errorf("%s: %s at %d:%d; want it accepted", name, code, line, col)
	}
}

// wantTooManyParts fails the test unless src is refused for its 1,001st part, which starts at line and col.
func wantTooManyParts(t *testing.T, name, src string, line, col int) {
	t.Helper()
	if code, l, c := parseCode(t, src); code != "E-SYN-006" || l != line || c != col {
		t.Errorf("%s: %q at %d:%d; want E-SYN-006 at %d:%d", name, code, l, c, line, col)
	}
}

// TestAnExpressionHasAtMostAThousandParts: a thousand parts are one expression's most, whichever operator joins them
// and wherever the expression stands, and the thousand and first is refused where it starts. The first place is tried
// with every operator, and each other place with two, taken in turn.
func TestAnExpressionHasAtMostAThousandParts(t *testing.T) {
	t.Parallel()
	all := joiners()
	for i, p := range partsPlaces() {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			tried := []joiner{all[i%len(all)], all[(i+3)%len(all)]}
			if i == 0 {
				tried = all
			}
			for _, j := range tried {
				program := func(parts int) string { return nestDecls + p.before + "\n" + joined(j.op, parts) + "\n" + p.after }
				wantAccepted(t, "1,000 parts joined by "+j.op, program(mostParts))
				wantTooManyParts(t, "1,001 parts joined by "+j.op, program(mostParts+1), nestLine, j.col)
			}
		})
	}
}

// TestThePartsOfOneExpressionAddUp: the count is the whole expression's. What stands inside a bracket or a call, on
// either side of a comparison, or in a chain of another operator, is counted with the rest, and the 1,001st part is
// the one that comes after 1,000 operators.
func TestThePartsOfOneExpressionAddUp(t *testing.T) {
	t.Parallel()
	// Ten lines of a hundred parts, each line but the last ending with the bracket that holds the next. The last
	// bracket is part 1,001 when the tenth line opens one too.
	opened := strings.Repeat(strings.Repeat("n and ", 100)+"(\n", 9) + strings.Repeat("n and ", 100)
	closed := strings.Repeat(")", 9)
	atLimit := strings.TrimSuffix(opened, " and ") + closed
	overLimit := opened + "(n)" + closed
	// Ten operators and 52 characters each time, the comparison sign not among them.
	mixed := strings.Repeat("n + n * n - n / n % n > n and n or n and n and n or ", 100)
	half := joined("or", 500)
	for _, c := range []struct {
		name, passes, refused string
		line, col             int
	}{
		{"brackets inside brackets", atLimit, overLimit, nestLine + 9, 601},
		{"every operator in one chain", strings.TrimSuffix(mixed, " or "), mixed + "n", nestLine, 5201},
		{"brackets beside each other", "(" + half + ") and (" + half + ")", "(" + half + ") and (" + half + " or n)",
			nestLine, 5005},
		{"the two sides of a comparison", joined("+", 500) + " > " + joined("+", 501),
			joined("+", 500) + " > " + joined("+", 502), nestLine, 4005},
		{"the arguments of a call", "coalesce(" + joined("+", 500) + ", " + joined("+", 501) + ") > 1",
			"coalesce(" + joined("+", 500) + ", " + joined("+", 502) + ") > 1", nestLine, 4013},
		{"nots and minus signs in front of parts", strings.Repeat("not - n > - 1 and ", 999) + "n",
			strings.Repeat("not - n > - 1 and ", 1000) + "not n", nestLine, 18001},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantAccepted(t, "1,000 parts", inFilter(c.passes))
			wantTooManyParts(t, "1,001 parts", inFilter(c.refused), c.line, c.col)
		})
	}
}

// TestTheMessageForTooManyPartsNamesTheLimitAndTheTable: the author reads how many parts are too many, what joins
// them, and where a long list belongs.
func TestTheMessageForTooManyPartsNamesTheLimitAndTheTable(t *testing.T) {
	t.Parallel()
	_, err := parser.Parse("parts.cep", inFilter(joined("or", mostParts+1)))
	perr, ok := errors.AsType[*parser.Error](err)
	if !ok {
		t.Fatalf("Parse: %v; want *parser.Error", err)
	}
	const want = "one part too many: an expression has at most 1000, joined by and, or, +, -, *, / and %; " +
		"a long list of values belongs in a table"
	if perr.Msg != want {
		t.Errorf("message %q; want %q", perr.Msg, want)
	}
	if !strings.Contains(perr.Fix, "table") {
		t.Errorf("fix %q; want it to name a table", perr.Fix)
	}
}

// TestWhatJoinsNoPartsIsNotCounted: each condition here is the last part of an expression that already has a
// thousand, so one part counted for it would refuse it.
func TestWhatJoinsNoPartsIsNotCounted(t *testing.T) {
	t.Parallel()
	many := strings.Repeat
	for _, core := range []string{
		"s == '" + many("a and b or ", 200) + "'",
		`s == "` + many("1 + 2 - ", 200) + `"`,
		"s == '''" + many("a * b\n", 200) + "'''",
		"b -- " + many("and b ", 200) + "\n",
		"b /* " + many("or b\n", 200) + "*/",
		"`a" + many(" and b", 200) + many("-", 200) + "`",
		"not not b",
		"- - n > -1",
		"n >= 5 min",
		"s is not null",
		"s not in Known",
		"s has_any_cs('a', 'b', 'c')",
		"coalesce(n, 1, -2) == 1",
		"((b))",
	} {
		wantAccepted(t, core[:min(len(core), 40)], inFilter(strings.Repeat("n and ", mostParts-1)+core))
	}
}

// TestEachExpressionHasItsOwnParts: expressions that stand beside each other do not add up, and neither do the `and`s
// and commas of a pattern and of a select list, which join no parts of an expression.
func TestEachExpressionHasItsOwnParts(t *testing.T) {
	t.Parallel()
	long := joined("and", 600)
	pattern := func(chain string) string { return nestDecls + patternHead + chain + patternTail }
	for _, c := range []struct{ name, src string }{
		{"a filter and a select item", nestDecls + filterHead + long + "] select " + long + " " + selectTail},
		{"two select items", nestDecls + selectHead + " " + long + " as u, " + long + " " + selectTail},
		{"two rules", inFilter(long) + strings.Replace(filterHead, "rule R", "rule Q", 1) + long + filterTail},
		{"two steps", pattern("a = S[" + long + "] -> c = S[" + long + "]")},
		{"a pair", pattern("(a = S[" + long + "] and c = S[" + long + "])")},
		{"a step and an absence", pattern("a = S[" + long + "] and not S[" + long + "] for 5 min")},
		{"1,001 absences", pattern("a = S" + strings.Repeat(" and not S for 5 min", mostParts+1))},
		{"1,001 pairs", pattern("(a = S and c = S)" + strings.Repeat(" -> (a = S and c = S)", mostParts))},
		{"1,001 select items", nestDecls + selectHead + strings.Repeat(" n + 1 as u,", mostParts) + " n + 1 " + selectTail},
	} {
		wantAccepted(t, c.name, c.src)
	}
}

// TestAMistakeInALongFilterComesBeforeItsLength: the parts are counted once the file is known to be a program, so a
// filter with a mistake in it, which the grammar reads a second time alone, is refused for the mistake, however long
// it is.
func TestAMistakeInALongFilterComesBeforeItsLength(t *testing.T) {
	t.Parallel()
	src := inFilter(strings.Repeat("n == 1 or ", mostParts+1) + "n = 1")
	if code, line, col := parseCode(t, src); code != "E-SYN-002" || line != nestLine || col != 10013 {
		t.Errorf("%q at %d:%d; want E-SYN-002 at %d:10013", code, line, col, nestLine)
	}
}
