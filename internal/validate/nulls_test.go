package validate

import (
	"strings"
	"testing"
)

// TestNullTestHandlesTheAttributeOfOneElement: `is [not] null` handles the attribute of the element it names, and of
// no other. Two elements that read one stream share the stream's declaration, but a null in one says nothing about
// the other: an optional attribute left untested is still reported, by the name the filter gives it.
func TestNullTestHandlesTheAttributeOfOneElement(t *testing.T) {
	t.Parallel()
	const (
		overS = "rule P intent 'x' partition by k of S ttl 1 hour from every a = S"
		// The capture's stream is another one, with an optional attribute of the same name.
		overTwoStreams = "stream Q (k string, note string optional, ts timestamp)" + idleTimeClause +
			"rule P intent 'x' partition by k of Q, k of S ttl 1 hour from every a = Q"
		intoOut = patternTail + "a.k insert into Out;\n"
		plain   = "rule P intent 'x' from S"
		plainTo = " select k insert into Out;\n"
	)
	inAbsence := func(attrs string) string {
		return "comparison over the optional attribute " + attrs + " inside an absence:"
	}
	blind := func(attrs, op string) string {
		return attrs + " is optional, and `" + op + "` is false when it is null;"
	}
	cases := []struct {
		name, rule string
		code       string // the one finding's code; empty when the program has none
		at         string // the comparison the finding points at
		msg        string // how its message starts, the attributes it names included
	}{
		{name: "absence: only the capture's attribute tested",
			rule: overS + " and not S[note == a.note and a.note is not null] for 1 min" + intoOut,
			code: "E-NULL-001", at: "note == a.note", msg: inAbsence("note")},
		{name: "absence: only its own attribute tested",
			rule: overS + " and not S[note == a.note and note is not null] for 1 min" + intoOut,
			code: "E-NULL-001", at: "note == a.note", msg: inAbsence("a.note")},
		{name: "absence: a test after an or, with is null",
			rule: overS + " and not S[a.note is null or note == a.note] for 1 min" + intoOut,
			code: "E-NULL-001", at: "note == a.note", msg: inAbsence("note")},
		{name: "absence: neither tested",
			rule: overS + " and not S[note == a.note] for 1 min" + intoOut,
			code: "E-NULL-001", at: "note == a.note", msg: inAbsence("note, a.note")},
		{name: "absence: both tested",
			rule: overS + " and not S[note == a.note and note is not null and a.note is not null] for 1 min" + intoOut},
		{name: "absence: both in coalesce",
			rule: overS + " and not S[coalesce(note, 'x') == coalesce(a.note, 'y')] for 1 min" + intoOut},
		{name: "absence: one tested, the other in coalesce",
			rule: overS + " and not S[coalesce(note, 'x') == a.note and a.note is not null] for 1 min" + intoOut},

		{name: "absence over another stream: only the capture's attribute tested",
			rule: overTwoStreams + " and not S[note == a.note and a.note is not null] for 1 min" + intoOut,
			code: "E-NULL-001", at: "note == a.note", msg: inAbsence("note")},
		{name: "absence over another stream: only its own attribute tested",
			rule: overTwoStreams + " and not S[note == a.note and note is not null] for 1 min" + intoOut,
			code: "E-NULL-001", at: "note == a.note", msg: inAbsence("a.note")},
		{name: "absence over another stream: both tested",
			rule: overTwoStreams + " and not S[note == a.note and note is not null and a.note is not null] for 1 min" + intoOut},

		{name: "step: only the earlier capture's attribute tested",
			rule: overS + " -> b = S[note != a.note and a.note is not null]" + intoOut,
			code: "E-NULL-002", at: "note != a.note", msg: blind("note", "!=")},
		{name: "step: only its own attribute tested",
			rule: overS + " -> b = S[note != a.note and note is not null]" + intoOut,
			code: "E-NULL-002", at: "note != a.note", msg: blind("a.note", "!=")},
		{name: "step: both tested",
			rule: overS + " -> b = S[note != a.note and note is not null and a.note is not null]" + intoOut},
		{name: "step: a table lookup, only the earlier capture's attribute tested",
			rule: overS + " -> b = S[note in T and a.note is not null]" + intoOut,
			code: "E-NULL-002", at: "note in T", msg: blind("note", "in")},
		{name: "step: two earlier captures, one tested",
			rule: overS + " -> b = S -> c = S[a.note != b.note and a.note is not null]" + intoOut,
			code: "E-NULL-002", at: "a.note != b.note", msg: blind("b.note", "!=")},

		{name: "one element: the qualified name tested, the bare one compared",
			rule: overS + " -> b = S[b.note is not null and note != 'x']" + intoOut},
		{name: "one element: the bare name tested, the qualified one compared",
			rule: overS + " -> b = S[note is not null and b.note != 'x']" + intoOut},

		{name: "plain rule: untested", rule: plain + "[note != 'x']" + plainTo,
			code: "E-NULL-002", at: "note != 'x'", msg: blind("note", "!=")},
		{name: "plain rule: tested", rule: plain + "[note is not null and note != 'x']" + plainTo},
		{name: "plain rule: a table lookup, untested", rule: plain + "[note not in T]" + plainTo,
			code: "E-NULL-002", at: "note not in T", msg: blind("note", "not in")},
		{name: "plain rule: a table lookup, tested", rule: plain + "[note is null or note not in T]" + plainTo},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			src := base + c.rule
			_, diags := Check(parse(t, src), Options{})
			if c.code == "" {
				if len(diags) != 0 {
					t.Fatalf("got %v, want no finding", diags)
				}
				return
			}
			want := c.code + "@" + posOf(t, src, c.at, 1, 0)
			if got := codesAt(diags); len(got) != 1 || got[0] != want {
				t.Fatalf("got %v, want [%s]\n%v", got, want, diags)
			}
			if !strings.HasPrefix(diags[0].Msg, c.msg) {
				t.Fatalf("message %q, want it to start %q", diags[0].Msg, c.msg)
			}
		})
	}
}
