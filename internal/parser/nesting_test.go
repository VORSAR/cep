package parser_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/parser"
)

// deepest is the limit SPEC §2.5 states: a statement nests at most this many levels deep.
const deepest = 100

// nestDecls are the three lines every program here opens with.
const nestDecls = "language cep/0.1;\n" +
	"stream S (b bool, n int, s string optional, ts timestamp) time ts watermark ascending idle after 1 min;\n" +
	"stream Out (v int, ts timestamp);\n"

// nestLine is the line a nestForm's openers stand on: nestDecls is lines 1 to 3, before is line 4.
const nestLine = 5

// opener opens one level: the text up to and with the level's token, and the text that ends it.
type opener struct{ open, end string }

// nestForm is one way to nest. The openers stand on a line of their own, taken in turn, around core; before is the
// line above and after the line below, and before leaves outside levels open.
type nestForm struct {
	name                string
	before, core, after string
	outside             int
	openers             []opener
	col                 int // the column of the 101st level's token on the openers' line, counted by hand
}

// program writes the form with levels levels open at its core.
func (f nestForm) program(levels int) string {
	var line strings.Builder
	var ends []string
	for i := range levels - f.outside {
		o := f.openers[i%len(f.openers)]
		line.WriteString(o.open)
		ends = append(ends, o.end)
	}
	slices.Reverse(ends)
	return nestDecls + f.before + "\n" + line.String() + f.core + strings.Join(ends, "") + "\n" + f.after
}

const (
	filterHead  = "rule R intent 'x' from S["
	filterTail  = "] select 1 as v insert into Out;\n"
	selectHead  = "rule R intent 'x' from S select"
	selectTail  = "as v insert into Out;\n"
	patternHead = "rule R intent 'x' partition by n of S ttl 1 hour from every "
	patternTail = " within 9 min after match skip past last late events drop select 1 as v insert into Out;\n"
)

// nestForms are the ways a statement nests, and the places where a level that has ended could still be counted, or an
// open one be missed.
func nestForms() []nestForm {
	bracket, not, minus := opener{"(", ")"}, opener{"not ", ""}, opener{"- ", ""}
	call := opener{"coalesce(", ", 1)"}
	return []nestForm{
		{"brackets in a filter", filterHead, "b", filterTail, 1, []opener{bracket}, 100},
		{"brackets in a select item", selectHead, "n", selectTail, 0, []opener{bracket}, 101},
		{"calls in calls", selectHead, "n", selectTail, 0, []opener{call}, 909},
		{"not before not", filterHead, "b", filterTail, 1, []opener{not}, 397},
		{"minus before minus", filterHead + "n >", "n", filterTail, 1, []opener{minus}, 199},
		{"annotations in an annotation", "", "a = 1",
			"stream Extra (n int, ts timestamp) time ts watermark ascending idle after 1 min;\n", 0,
			[]opener{{"@x(", ")"}}, 303},
		{"brackets, calls, not and minus in turn", filterHead, "n", filterTail, 1,
			[]opener{not, bracket, {"-", ""}, bracket, call}, 320},
		{"a minus sign before a call with a namespace", selectHead, "s", selectTail, 0,
			[]opener{minus, {"str:length(", ")"}}, 651},
		{"a pattern step's filter", patternHead + "(a = S[", "b", "] and c = S)" + patternTail, 2, []opener{bracket}, 99},
		{"an absence's filter", patternHead + "a = S and not S[", "b", "] for 5 min" + patternTail, 1,
			[]opener{bracket}, 100},
		{"a step after an absence without a filter", patternHead + "a = S and not S for 5 min -> c = S[", "b",
			"]" + patternTail, 1, []opener{bracket}, 100},
		{"a not's condition past its comparison sign", filterHead + "not n >", "n", filterTail, 2, []opener{bracket}, 99},
		{"after a not's condition has ended", filterHead + "not b and", "b", filterTail, 1, []opener{bracket}, 100},
		{"after a minus sign's value has ended", filterHead + "-n *", "n", filterTail, 1, []opener{bracket}, 100},
	}
}

// parseCode is the code and position src is refused with; "" when it parses.
func parseCode(t *testing.T, src string) (code string, line, col int) {
	t.Helper()
	_, err := parser.Parse("nesting.cep", src)
	if err == nil {
		return "", 0, 0
	}
	var perr *parser.Error
	if !errors.As(err, &perr) {
		t.Fatalf("Parse: %T; want *parser.Error", err)
	}
	return perr.Code, perr.Line, perr.Col
}

// TestAStatementNestsAtMostAHundredLevelsDeep: a hundred levels are one statement's most, whatever opens them, and
// the hundred and first is refused at its own token.
func TestAStatementNestsAtMostAHundredLevelsDeep(t *testing.T) {
	t.Parallel()
	for _, f := range nestForms() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			if code, line, col := parseCode(t, f.program(deepest)); code != "" {
				t.Errorf("%d levels: %s at %d:%d; want them accepted", deepest, code, line, col)
			}
			code, line, col := parseCode(t, f.program(deepest+1))
			if code != "E-SYN-005" || line != nestLine || col != f.col {
				t.Errorf("%d levels: %q at %d:%d; want E-SYN-005 at %d:%d", deepest+1, code, line, col, nestLine, f.col)
			}
		})
	}
}

// TestNestingIsCountedBeforeAnyOtherSyntaxMistake: an expect record's field and a text operator's set hold no nesting,
// and a filter with a mistake in it is parsed a second time alone. In all three the grammar's own code stands up to
// the limit, and past it the count comes first.
func TestNestingIsCountedBeforeAnyOtherSyntaxMistake(t *testing.T) {
	t.Parallel()
	bracket := []opener{{"(", ")"}}
	for _, c := range []struct {
		form    nestForm
		code    string // at the limit, and its place
		line    int
		codeCol int
	}{
		{nestForm{"an expect record", "rule R intent 'x' from S expect given S [{n:", "1",
			"}] then Out [] select 1 as v insert into Out;\n", 2, bracket, 99}, "E-SYN-001", nestLine, 1},
		{nestForm{"a filter with a mistake in it", filterHead + "n =", "n", filterTail, 1, bracket, 100},
			"E-SYN-002", nestLine - 1, 28},
		{nestForm{"a set inside a not's condition", filterHead + "not s has_any_cs", "'x'", filterTail, 2, bracket, 99},
			"E-SYN-001", nestLine - 1, 32},
	} {
		t.Run(c.form.name, func(t *testing.T) {
			t.Parallel()
			if code, line, col := parseCode(t, c.form.program(deepest)); code != c.code || line != c.line || col != c.codeCol {
				t.Errorf("%d levels: %q at %d:%d; want %s at %d:%d", deepest, code, line, col, c.code, c.line, c.codeCol)
			}
			code, line, col := parseCode(t, c.form.program(deepest+1))
			if code != "E-SYN-005" || line != nestLine || col != c.form.col {
				t.Errorf("%d levels: %q at %d:%d; want E-SYN-005 at %d:%d", deepest+1, code, line, col, nestLine, c.form.col)
			}
		})
	}
}

// TestNestingMessageNamesTheTokenAndTheLimit: the author reads which token is one too many, how deep is too deep, and
// what to do.
func TestNestingMessageNamesTheTokenAndTheLimit(t *testing.T) {
	t.Parallel()
	_, err := parser.Parse("nesting.cep", nestForms()[0].program(deepest+1))
	var perr *parser.Error
	if !errors.As(err, &perr) {
		t.Fatalf("Parse: %v; want *parser.Error", err)
	}
	if want := "this ( opens one level too many: a statement nests at most 100 levels deep"; perr.Msg != want {
		t.Errorf("message %q; want %q", perr.Msg, want)
	}
	if perr.Fix == "" {
		t.Error("no fix text")
	}
}

// TestDeepNestingIsRefusedAndDoesNotEndTheProcess: a stack that overflows ends the whole process and nothing can
// recover from it, so nothing may walk the text recursively before its depth is known.
func TestDeepNestingIsRefusedAndDoesNotEndTheProcess(t *testing.T) {
	t.Parallel()
	for _, f := range nestForms() {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			code, line, col := parseCode(t, f.program(200_000))
			if code != "E-SYN-005" || line != nestLine || col != f.col {
				t.Errorf("200,000 levels: %q at %d:%d; want E-SYN-005 at %d:%d", code, line, col, nestLine, f.col)
			}
		})
	}
}

// TestADeepLiteralIsNoLiteral: a deployment's override is one literal, whose grammar has no nesting, so no depth of
// text reaches a recursion there.
func TestADeepLiteralIsNoLiteral(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"(", "- ", "not ", "[", "{"} {
		_, err := parser.ParseLiteral(strings.Repeat(open, 200_000) + "1")
		var perr *parser.Error
		if !errors.As(err, &perr) || perr.Code != "E-SYN-001" || perr.Line != 1 || perr.Col != 1 {
			t.Errorf("200,000 of %q: error is not E-SYN-001 at 1:1", open)
		}
	}
}

// TestWhatOpensNoLevelIsNotCounted: each condition here stands inside a filter that is already 100 levels deep, so
// one level counted for it would refuse it.
func TestWhatOpensNoLevelIsNotCounted(t *testing.T) {
	t.Parallel()
	many := strings.Repeat
	for _, core := range []string{
		"s == '" + many("(", 200) + "'",
		`s == "` + many("[", 200) + `"`,
		"s == '''" + many("{\n", 200) + "'''",
		"b -- " + many("(", 200) + "\n",
		"b /* " + many("(\n", 200) + "*/",
		"`a" + many(" not", 200) + many("-", 200) + "`",
		"s is not null",
		"s not in Known",
		"n - 1 > 5 min - 2",
		"n > 1.5 - 1 and `n` - 1 > ${p} - 1",
		"b == true and b != false or b",
	} {
		f := nestForms()[0]
		f.core = core
		if code, line, col := parseCode(t, f.program(deepest)); code != "" {
			t.Errorf("%.40q inside %d levels: %s at %d:%d; want it accepted", core, deepest, code, line, col)
		}
	}
}

// TestALevelIsCountedOnlyWhileItIsOpen: levels that stand beside each other do not add up, and a long chain of
// conditions or terms is one level deep.
func TestALevelIsCountedOnlyWhileItIsOpen(t *testing.T) {
	t.Parallel()
	sixty := strings.Repeat("(", 60) + "b" + strings.Repeat(")", 60)
	nots := strings.Repeat("not ", 60) + "b"
	minuses := strings.Repeat("- ", 60) + "n"
	chain := func(term, op string) string { return strings.Repeat(term+op, 999) + term }
	filter := func(cond string) string { return nestDecls + filterHead + cond + filterTail }
	for _, c := range []struct{ name, src string }{
		{"two conditions of one filter", filter(sixty + " and " + sixty)},
		{"two runs of not", filter(nots + " or " + nots)},
		{"two runs of minus signs", filter(minuses + " > " + minuses)},
		{"two arguments", nestDecls + selectHead + " coalesce(" + sixty + ", " + nots + ") " + selectTail},
		{"a filter and a select item", nestDecls + filterHead + nots + "] select " + sixty + " " + selectTail},
		{"two select items", nestDecls + selectHead + " " + nots + " as u, " + nots + " " + selectTail},
		{"two rules", filter(sixty) + strings.Replace(filterHead, "rule R", "rule Q", 1) + sixty + filterTail},
		{"a chain of and", filter(chain("b", " and "))},
		{"a chain of or with not", filter(chain("not b", " or "))},
		{"a chain of plus with minus", filter(chain("-n", " + ") + " > 1")},
		{"a chain of brackets", filter(chain("(b)", " and "))},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if code, line, col := parseCode(t, c.src); code != "" {
				t.Errorf("%s at %d:%d; want it accepted", code, line, col)
			}
		})
	}
}

// TestUnclosedBracketsOfFinishedStatementsAreNoNesting: a bracket cannot reach past its statement's `;`, so a file
// that forgets one in each of many statements hears of the first one forgotten.
func TestUnclosedBracketsOfFinishedStatementsAreNoNesting(t *testing.T) {
	t.Parallel()
	src := nestDecls + strings.Repeat("table T (a string primary key (a;\n", 200)
	if code, line, col := parseCode(t, src); code != "E-SYN-001" || line != 4 || col != 19 {
		t.Errorf("%q at %d:%d; want E-SYN-001 at 4:19, the first statement's missing bracket", code, line, col)
	}
}
