package validate

import (
	"slices"
	"strings"
	"testing"
)

// absenceBase adds to base a stream V with an optional int, string and two optional yes/no attributes, and a table of
// ints.
const absenceBase = base +
	"stream V (k string, v int optional, w string optional, flag bool optional, seen bool optional, ts timestamp)" +
	idleTimeClause + "table N (n int) primary key (n);\n"

// The ways one condition stands in a rule: as an absence's filter, as a step's after the step a, and as a plain
// rule's. The condition goes between the two halves.
const (
	absenceOf     = "rule P intent 'x' partition by k of V ttl 1 hour from every a = V and not V["
	absenceOfTail = "] for 1 min" + patternTail + "a.k insert into Out;\n"
	stepOf        = "rule P intent 'x' partition by k of V ttl 1 hour from every a = V -> b = V["
	stepOfTail    = "]" + patternTail + "a.k insert into Out;\n"
	plainOf       = "rule P intent 'x' from V["
	plainOfTail   = "] select k insert into Out;\n"
)

// nullHazard is one E-NULL-001 a condition must give: the place in the condition it points at, and how its message
// starts, the attributes it names included.
type nullHazard struct{ at, msg string }

func comparisonHazard(at, attrs string) nullHazard {
	return nullHazard{at: at, msg: "comparison over the optional attribute " + attrs +
		" inside an absence: a null makes it false, so the absence would fire;"}
}

func textHazard(at, op, attrs string) nullHazard {
	return nullHazard{at: at, msg: "text operator " + op + " over the optional attribute " + attrs +
		" inside an absence: a null makes it false, so the absence would fire;"}
}

func yesNoHazard(at, attrs string) nullHazard {
	return nullHazard{at: at, msg: "yes/no value over the optional attribute " + attrs +
		" inside an absence: a missing value counts as no, which can change the detection either way"}
}

func conditionHazard(at, attrs string) nullHazard {
	return nullHazard{at: at, msg: "condition of ifThenElse over the optional attribute " + attrs +
		" inside an absence: a null there is an expression error, so the event does not count and the absence would fire;"}
}

// checkHazards checks the program head + cond + tail: it gives exactly the wanted findings, in the order of their
// places, each an E-NULL-001 where the condition holds the place it names.
func checkHazards(t *testing.T, head, cond, tail string, want []nullHazard) {
	t.Helper()
	src := head + cond + tail
	_, diags := Check(parse(t, src), Options{})
	places := make([]string, 0, len(want))
	for _, h := range want {
		if !strings.Contains(cond, h.at) {
			t.Fatalf("the condition %q does not hold the place %q", cond, h.at)
		}
		places = append(places, "E-NULL-001@"+posOf(t, src, "["+cond+"]", 1, 1+strings.Index(cond, h.at)))
	}
	if got := codesAt(diags); !slices.Equal(got, places) {
		t.Fatalf("[%s]: got %v, want %v\n%v", cond, got, places, diags)
	}
	for i, h := range want {
		if !strings.HasPrefix(diags[i].Msg, h.msg) {
			t.Fatalf("[%s]: message %q, want it to start %q", cond, diags[i].Msg, h.msg)
		}
	}
}

// TestNullableOperandInAnAbsenceIsRefused: an operand of a comparison, a membership test or a text operator that can
// be null, however it is computed, is reported at the operator with the attributes that make it so: in the order they
// are written, each once, and none whose null cannot reach the operand's result.
func TestNullableOperandInAnAbsenceIsRefused(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cond string
		want nullHazard
	}{
		{"v == 1", comparisonHazard("v == 1", "v")},
		{"1 < v", comparisonHazard("1 < v", "v")},
		{"v == v", comparisonHazard("v == v", "v")},
		{"v in N", comparisonHazard("v in N", "v")},
		{"raw(w) == 'x'", comparisonHazard("raw(w)", "w")},

		{"v + 1 == 2", comparisonHazard("v + 1", "v")},
		{"2 == v + 1", comparisonHazard("2 == v", "v")},
		{"-v == 1", comparisonHazard("-v", "v")},
		{"abs(v) == 1", comparisonHazard("abs(v)", "v")},
		{"abs(v - 1) != 1", comparisonHazard("abs(v - 1)", "v")},
		{"cast(w, 'int') == 1", comparisonHazard("cast(w, 'int')", "w")},
		{"v + 1 in N", comparisonHazard("v + 1", "v")},
		{"abs(v) not in N", comparisonHazard("abs(v)", "v")},
		{"k == 'z' and abs(v) == 1", comparisonHazard("abs(v)", "v")},
		{"not (abs(v) == 1)", comparisonHazard("abs(v)", "v")},

		{"ifThenElse(k == 'z', v, v) == 1", comparisonHazard("ifThenElse", "v")},
		{"ifThenElse(k == 'z', 0, v) == 1", comparisonHazard("ifThenElse", "v")},
		{"ifThenElse(v is null, 0, a.v) == 1", comparisonHazard("ifThenElse", "a.v")},

		{"w has_ci 'x'", textHazard("w has_ci", "has_ci", "w")},
		{"raw(w) has_ci 'x'", textHazard("raw(w)", "has_ci", "w")},
		{"a.w starts_with_cs 'x'", textHazard("a.w", "starts_with_cs", "a.w")},
		{"w has_any_ci ('x', 'y')", textHazard("w has_any_ci", "has_any_ci", "w")},
		{"w matches_cs 'x+'", textHazard("w matches_cs", "matches_cs", "w")},
		{"coalesce(w, a.w) has_ci 'x'", textHazard("coalesce", "has_ci", "w, a.w")},

		{"coalesce(v, a.v) == 1", comparisonHazard("coalesce", "v, a.v")},
		{"a.v + v == 2", comparisonHazard("a.v", "a.v, v")},
		{"v == a.v", comparisonHazard("v == a.v", "v, a.v")},
		{"v + a.v == v", comparisonHazard("v + a.v", "v, a.v")},
		{"maximum(v, coalesce(a.v, 0)) == 1", comparisonHazard("maximum", "v")},
		{"coalesce(v, 0) + a.v == 2", comparisonHazard("coalesce", "a.v")},
	}
	for _, c := range cases {
		t.Run(c.cond, func(t *testing.T) {
			t.Parallel()
			checkHazards(t, absenceBase+absenceOf, c.cond, absenceOfTail, []nullHazard{c.want})
		})
	}
}

// TestNullableYesNoInAnAbsenceIsRefused: a value that can be null and stands where a yes/no is expected is reported at
// the value itself: as the whole condition, as an operand of and, or and not, and as the condition of ifThenElse,
// wherever that call is nested. A comparison over a yes/no attribute is reported as the comparison alone.
func TestNullableYesNoInAnAbsenceIsRefused(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cond string
		want []nullHazard
	}{
		{"flag", []nullHazard{yesNoHazard("flag", "flag")}},
		{"a.flag", []nullHazard{yesNoHazard("a.flag", "a.flag")}},
		{"not flag", []nullHazard{yesNoHazard("flag", "flag")}},
		{"not not flag", []nullHazard{yesNoHazard("flag", "flag")}},
		{"flag and k == 'z'", []nullHazard{yesNoHazard("flag", "flag")}},
		{"k == 'z' or flag", []nullHazard{yesNoHazard("flag", "flag")}},
		{"flag and seen", []nullHazard{yesNoHazard("flag", "flag"), yesNoHazard("seen", "seen")}},
		{"cast(w, 'bool')", []nullHazard{yesNoHazard("cast", "w")}},
		{"coalesce(flag, seen)", []nullHazard{yesNoHazard("coalesce", "flag, seen")}},
		{"ifThenElse(k == 'z', flag, true)", []nullHazard{yesNoHazard("ifThenElse", "flag")}},

		{"ifThenElse(flag, true, false)", []nullHazard{conditionHazard("flag", "flag")}},
		{"ifThenElse(flag, 1, 0) == 1", []nullHazard{conditionHazard("flag", "flag")}},
		{"abs(ifThenElse(flag, 1, 0)) == 1", []nullHazard{conditionHazard("flag", "flag")}},
		{"coalesce(ifThenElse(flag, 1, 0), 0) == 1", []nullHazard{conditionHazard("flag", "flag")}},
		{"ifThenElse(flag, 1, 0) is null", []nullHazard{conditionHazard("flag", "flag")}},
		{"ifThenElse(flag, v, 0) == 1", []nullHazard{comparisonHazard("ifThenElse", "v"), conditionHazard("flag", "flag")}},
		{"ifThenElse(flag, seen, true)", []nullHazard{yesNoHazard("ifThenElse", "seen"), conditionHazard("flag", "flag")}},
		{"ifThenElse(not flag, true, false)", []nullHazard{yesNoHazard("flag", "flag")}},

		{"flag == true", []nullHazard{comparisonHazard("flag", "flag")}},
		{"not (flag != seen)", []nullHazard{comparisonHazard("flag", "flag, seen")}},

		{"(flag and v + 1 == 2) or k == 'z'", []nullHazard{yesNoHazard("flag", "flag"), comparisonHazard("v + 1", "v")}},
		{"not (w has_ci 'x' or not (k == 'z' and abs(v) in N))",
			[]nullHazard{textHazard("w has_ci", "has_ci", "w"), comparisonHazard("abs(v)", "v")}},
	}
	for _, c := range cases {
		t.Run(c.cond, func(t *testing.T) {
			t.Parallel()
			checkHazards(t, absenceBase+absenceOf, c.cond, absenceOfTail, c.want)
		})
	}
}

// TestHandledNullInAnAbsenceIsAccepted: a condition that says what a missing value means gives no finding, whether it
// tests the attribute with `is [not] null` or gives it a fallback that is never null.
func TestHandledNullInAnAbsenceIsAccepted(t *testing.T) {
	t.Parallel()
	for _, cond := range []string{
		"v == 1 or v is null",
		"v is not null and abs(v) == 1",
		"v is not null and v + 1 in N",
		"ifThenElse(v is null, 0, v) == 1",
		"coalesce(v, 0) == 1",
		"abs(coalesce(v, 0)) + 1 == 1",
		"coalesce(abs(v), 0) == 1",
		"coalesce(coalesce(v, a.v), 0) == 1",
		"v is not null and a.v is not null and v + a.v == 2",
		"w is not null and w has_ci 'x'",
		"coalesce(w, 'x') has_ci 'x'",
		"coalesce(flag, false)",
		"not coalesce(flag, true)",
		"flag is null or flag",
		"flag is not null and flag",
		"flag is null or not flag",
		"flag is not null and ifThenElse(flag, 1, 0) == 1",
		"ifThenElse(coalesce(flag, false), 1, 0) == 1",
		"ifThenElse(flag is null, false, true)",
		"flag is null",
		"abs(v) is null",
		"k == 'z' and not (k has_ci 'x')",
		"text_invisibles",
		"text_invisibles == true",
	} {
		t.Run(cond, func(t *testing.T) {
			t.Parallel()
			checkHazards(t, absenceBase+absenceOf, cond, absenceOfTail, nil)
		})
	}
}

// TestFallbackThatIsTestedForNullIsSafe: a fallback the condition tests with `is not null` counts as never null, so
// coalesce over it is safe, as over a literal; the test of an attribute outside the call handles nothing in it.
func TestFallbackThatIsTestedForNullIsSafe(t *testing.T) {
	t.Parallel()
	for _, cond := range []string{
		"a.v is not null and coalesce(v, a.v) == 1",
		"v is not null and coalesce(v, a.v) == 1",
		"a.flag is not null and coalesce(flag, a.flag)",
	} {
		t.Run(cond, func(t *testing.T) {
			t.Parallel()
			checkHazards(t, absenceBase+absenceOf, cond, absenceOfTail, nil)
		})
	}
	t.Run("a test of another attribute", func(t *testing.T) {
		t.Parallel()
		checkHazards(t, absenceBase+absenceOf, "w is not null and coalesce(v, a.v) == 1", absenceOfTail,
			[]nullHazard{comparisonHazard("coalesce", "v, a.v")})
	})
}

// TestNullTestOfOneElementLeavesTheOtherUnhandled: the step a and the absence read one stream, and a null test of an
// attribute of one handles nothing of the other, in every form a value can take.
func TestNullTestOfOneElementLeavesTheOtherUnhandled(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cond string
		want nullHazard
	}{
		{"a.v is not null and abs(v) == 1", comparisonHazard("abs(v)", "v")},
		{"v is not null and abs(a.v) == 1", comparisonHazard("abs(a.v)", "a.v")},
		{"a.v is not null and v + a.v == 2", comparisonHazard("v + a.v", "v")},
		{"a.w is not null and w has_ci 'x'", textHazard("w has_ci", "has_ci", "w")},
		{"flag or a.flag is null", yesNoHazard("flag", "flag")},
		{"not a.flag or flag is null", yesNoHazard("a.flag", "a.flag")},
		{"ifThenElse(flag, 1, 0) == 1 and a.flag is not null", conditionHazard("flag", "flag")},
	}
	for _, c := range cases {
		t.Run(c.cond, func(t *testing.T) {
			t.Parallel()
			checkHazards(t, absenceBase+absenceOf, c.cond, absenceOfTail, []nullHazard{c.want})
		})
	}
}

// TestOptionalPartitionKeyInAnAbsenceIsReported: an optional attribute that is the rule's own partition key is reported
// inside an absence like any other optional attribute, compared directly or not, on the absence's stream and on a
// step's, although an event whose key is null never reaches the rule.
func TestOptionalPartitionKeyInAnAbsenceIsReported(t *testing.T) {
	t.Parallel()
	const (
		streams = base + "stream A (u int optional, ready bool optional, ts timestamp)" + idleTimeClause +
			"stream B (u int optional, ready bool optional, ts timestamp)" + idleTimeClause +
			"stream K (u int, ts timestamp);\n"
		byInt  = "rule P intent 'x' partition by u of A, u of B ttl 1 hour from every a = A and not B["
		byFlag = "rule P intent 'x' partition by ready of A, ready of B ttl 1 hour from every a = A and not B["
		tail   = "] for 1 min" + patternTail + "1 as u insert into K;\n" + plainRuleIntoOut
	)
	cases := []struct {
		name, head, cond string
		want             nullHazard
	}{
		{"compared directly", byInt, "u == 1", comparisonHazard("u == 1", "u")},
		{"compared directly, the step's", byInt, "a.u == 1", comparisonHazard("a.u", "a.u")},
		{"in a sum", byInt, "u + 1 == 2", comparisonHazard("u + 1", "u")},
		{"as a yes/no", byFlag, "ready", yesNoHazard("ready", "ready")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			checkHazards(t, streams+c.head, c.cond, tail, []nullHazard{c.want})
		})
	}
}

// TestNullableValuesOutsideAnAbsenceAreLintedAsDirectOperandsOnly: in a step's filter and in a plain rule's, a value
// that can be null gives a finding only as the direct operand of `!=`, `in` or `not in`, and that one is the lint.
func TestNullableValuesOutsideAnAbsenceAreLintedAsDirectOperandsOnly(t *testing.T) {
	t.Parallel()
	places := []struct{ name, head, tail string }{
		{"step", absenceBase + stepOf, stepOfTail},
		{"plain rule", absenceBase + plainOf, plainOfTail},
	}
	cases := []struct {
		cond string
		lint string // how the lint's message starts; empty when there is no finding
	}{
		{cond: "v == 1"},
		{cond: "v + 1 == 2"},
		{cond: "v + 1 != 2"},
		{cond: "abs(v) == 1"},
		{cond: "abs(v) in N"},
		{cond: "ifThenElse(k == 'z', v, v) == 1"},
		{cond: "w has_ci 'x'"},
		{cond: "raw(w) has_ci 'x'"},
		{cond: "flag"},
		{cond: "not flag"},
		{cond: "flag and k == 'z'"},
		{cond: "ifThenElse(flag, true, false)"},
		{cond: "ifThenElse(flag, 1, 0) == 1"},
		{cond: "v != 1", lint: "v is optional, and `!=` is false when it is null;"},
		{cond: "v != v", lint: "v, v is optional, and `!=` is false when it is null;"},
		{cond: "v in N", lint: "v is optional, and `in` is false when it is null;"},
		{cond: "raw(w) not in T", lint: "w is optional, and `not in` is false when it is null;"},
	}
	for _, p := range places {
		for _, c := range cases {
			t.Run(p.name+": "+c.cond, func(t *testing.T) {
				t.Parallel()
				src := p.head + c.cond + p.tail
				_, diags := Check(parse(t, src), Options{})
				if c.lint == "" {
					if len(diags) != 0 {
						t.Fatalf("got %v, want no finding", diags)
					}
					return
				}
				want := "E-NULL-002@" + posOf(t, src, "["+c.cond+"]", 1, 1)
				if got := codesAt(diags); len(got) != 1 || got[0] != want {
					t.Fatalf("got %v, want [%s]\n%v", got, want, diags)
				}
				if !strings.HasPrefix(diags[0].Msg, c.lint) {
					t.Fatalf("message %q, want it to start %q", diags[0].Msg, c.lint)
				}
			})
		}
	}
}
