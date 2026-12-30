package validate

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// refusal is one finding a pattern is refused with: its code, where it points (the nth occurrence of tok in the rule)
// and its whole message.
type refusal struct {
	code, tok string
	nth       int
	msg       string
}

// checkRefusals: the program made of prelude and rule raises exactly the findings of want, in the order of the text.
func checkRefusals(t *testing.T, prelude, rule string, want []refusal) {
	t.Helper()
	src := prelude + rule
	var wanted, got []string
	for _, r := range want {
		nth := strings.Count(prelude, r.tok) + r.nth
		wanted = append(wanted, r.code+" at "+posOf(t, src, r.tok, nth, 0)+": "+r.msg)
	}
	for _, f := range findings(t, "unit.cep", src, Options{}) {
		got = append(got, f.String())
	}
	if !slices.Equal(got, wanted) {
		t.Errorf("got\n  %s\nwant\n  %s\nfor %s", strings.Join(got, "\n  "), strings.Join(wanted, "\n  "), rule)
	}
}

// TestPatternScopeAndIdle: in a pattern over streams that all declare idle after, a step's condition reads its own
// event and earlier steps, an absence's its own event and the first step (E-PAT-007), and chain names steps in the
// order the rule writes them, each once (E-PAT-008). One finding per filter and per select item, at the first name out
// of place, wherever it stands in the expression; a function that may not be called there is reported instead, and a
// name no step has stays an unknown name.
func TestPatternScopeAndIdle(t *testing.T) {
	t.Parallel()
	const (
		key    = "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every "
		oneKey = "rule P intent 'x' partition by k of S ttl 1 hour from every "
	)
	for _, c := range []struct {
		name, from string
		want       []refusal
	}{
		{name: "a step names the one after it",
			from: oneKey + "a = S -> b = S[n < c.n] -> c = S",
			want: []refusal{{"E-PAT-007", "c.n", 1, "step b's condition uses c, which may not have happened yet: use only step b and the steps before it"}}},
		{name: "the first step names the last",
			from: oneKey + "a = S[n < c.n] -> b = S -> c = S",
			want: []refusal{{"E-PAT-007", "c.n", 1, "step a's condition uses c, which may not have happened yet: use only step a"}}},
		{name: "a later step inside a function's argument",
			from: oneKey + "a = S -> b = S[n > 1 and abs(minimum(n, c.n)) > 2] -> c = S",
			want: []refusal{{"E-PAT-007", "c.n", 1, "step b's condition uses c, which may not have happened yet: use only step b and the steps before it"}}},
		{name: "a later step's text_invisibles",
			from: oneKey + "a = S[b.text_invisibles] -> b = S",
			want: []refusal{{"E-PAT-007", "b.text_invisibles", 1, "step a's condition uses b, which may not have happened yet: use only step a"}}},
		{name: "a later step's original text",
			from: oneKey + "a = S -> b = S[raw(c.k) == 'x'] -> c = S",
			want: []refusal{{"E-PAT-007", "raw(c.k)", 1, "step b's condition uses c, which may not have happened yet: use only step b and the steps before it"}}},
		{name: "two later steps in one condition: the first one written",
			from: oneKey + "a = S[n > a.n or n > c.n or n > b.n] -> b = S -> c = S",
			want: []refusal{{"E-PAT-007", "c.n", 1, "step a's condition uses c, which may not have happened yet: use only step a"}}},
		{name: "two conditions, each naming a later step",
			from: oneKey + "a = S[n > b.n] -> b = S[n > c.n] -> c = S",
			want: []refusal{
				{"E-PAT-007", "b.n", 1, "step a's condition uses b, which may not have happened yet: use only step a"},
				{"E-PAT-007", "c.n", 1, "step b's condition uses c, which may not have happened yet: use only step b and the steps before it"},
			}},
		{name: "a later step before a name no step has, in a condition that would not type",
			from: oneKey + "a = S[b.nope + d.n] -> b = S",
			want: []refusal{{"E-PAT-007", "b.nope", 1, "step a's condition uses b, which may not have happened yet: use only step a"}}},
		{name: "an absence names the step it stands after, which is not the first",
			from: key + "a = S -> b = S and not R[m == b.n] for 1 min",
			want: []refusal{{"E-PAT-007", "b.n", 1, `this "and not" condition uses b, but an event of R can arrive before b happens: use only that event and step a, or keep the values in a table and check them in step b`}}},
		{name: "an absence reads the last step's text_invisibles",
			from: key + "a = S -> b = S and not R[b.text_invisibles] for 1 min",
			want: []refusal{{"E-PAT-007", "b.text_invisibles", 1, `this "and not" condition uses b, but an event of R can arrive before b happens: use only that event and step a, or keep the values in a table and check them in step b`}}},
		{name: "an absence between two steps names the second",
			from: key + "a = S and not R[m == b.n] for 1 min -> b = S",
			want: []refusal{{"E-PAT-007", "b.n", 1, `this "and not" condition uses b, but an event of R can arrive before b happens: use only that event and step a, or keep the values in a table and check them in step b`}}},
		{name: "a second absence names a later step",
			from: key + "a = S -> b = S and not S[n == a.n] for 1 min and not R[m == a.n and m == b.n] for 1 min",
			want: []refusal{{"E-PAT-007", "b.n", 1, `this "and not" condition uses b, but an event of R can arrive before b happens: use only that event and step a, or keep the values in a table and check them in step b`}}},
		{name: "a step after an absence names the step after it: the absence is no step",
			from: key + "a = S and not R for 1 min -> b = S[n == c.n] -> c = S",
			want: []refusal{{"E-PAT-007", "c.n", 1, "step b's condition uses c, which may not have happened yet: use only step b and the steps before it"}}},
		{name: "in a pair, the member written first names the other",
			from: oneKey + "(a = S[n > b.n] and b = S[n > a.n])",
			want: []refusal{{"E-PAT-007", "b.n", 1, "step a's condition uses b, which may not have happened yet: use only step a"}}},

		{name: "a later step, and after it an aggregate, which no condition may call: the aggregate",
			from: oneKey + "a = S -> b = S[n < c.n and count() > 1] -> c = S",
			want: []refusal{{"E-FN-001", "count()", 1, "count() is an aggregate: it belongs in a window rule's select"}}},
		{name: "an absence that names a later step, and after it calls chain: the chain",
			from: key + "a = S -> b = S and not R[m == b.n and chain(a) is null] for 1 min",
			want: []refusal{{"E-FN-001", "chain(a)", 1, "chain() belongs in a pattern rule's select"}}},

		{name: "a step names itself and the steps before it",
			from: oneKey + "a = S[a.n > 1] -> b = S[n > a.n and b.n > 2] -> c = S[n > a.n and n > b.n and not a.text_invisibles]"},
		{name: "a step after an absence names itself and the step before the absence",
			from: key + "a = S and not R for 1 min -> b = S[b.n > a.n]"},
		{name: "an absence reads its own event and the first step",
			from: key + "a = S -> b = S and not R[m == a.n and k == a.k and text_invisibles] for 1 min"},
		{name: "a name no step has",
			from: oneKey + "a = S[n > d.n] -> b = S",
			want: []refusal{{"E-NAME-001", "d.n", 1, "unknown attribute d.n; did you mean a.n?"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			checkRefusals(t, base, c.from+patternTail+"a.k insert into Out;\n", c.want)
		})
	}

	t.Run("the refusal of an approval compared with the send", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join("testdata", "e-pat-007-absence-names-later-step.cep")
		const want = `this "and not" condition uses egress, but an event of HumanApprovals can arrive before egress ` +
			`happens: use only that event and step read, or keep the values in a table and check them in step egress`
		if got := findings(t, path, readFile(t, path), Options{}); len(got) != 1 || got[0].Msg != want {
			t.Errorf("got %v; want one finding saying %q", got, want)
		}
	})

	t.Run("a model built in Go whose pattern has an absence and no step", func(t *testing.T) {
		t.Parallel()
		app := parse(t, base+key+"a = S and not R[m == 1] for 1 min"+patternTail+"a.k insert into Out;\n")
		app.Rules[0].Body.Pattern.Elements = app.Rules[0].Body.Pattern.Elements[1:]
		_, diags := Check(app, Options{})
		if got := codesAt(diags); len(got) != 1 || !strings.HasPrefix(got[0], "E-NAME-001@") {
			t.Errorf("got %v; want the select's a.k as an unknown name, and nothing else", diags)
		}
	})

	const three = oneKey + "a = S -> b = S -> c = S"
	for _, c := range []struct {
		name, from, item string // from is three when it is empty
		want             []refusal
	}{
		{name: "chain in reverse order",
			item: "chain(b, a) as e",
			want: []refusal{{"E-PAT-008", "a) as", 1, "chain names b before a: name the steps in the order the rule writes them"}}},
		{name: "chain with the last step in the middle",
			item: "chain(a, c, b) as e",
			want: []refusal{{"E-PAT-008", "b) as", 1, "chain names c before b: name the steps in the order the rule writes them"}}},
		{name: "chain with one step twice in a row",
			item: "chain(a, b, b) as e",
			want: []refusal{{"E-PAT-008", "b) as", 1, "chain names b twice: name each step once"}}},
		{name: "chain that comes back to its first step",
			item: "chain(a, b, a) as e",
			want: []refusal{{"E-PAT-008", "a) as", 1, "chain names a twice: name each step once"}}},
		{name: "chain with two arguments out of place: the first one",
			item: "chain(c, b, a) as e",
			want: []refusal{{"E-PAT-008", "b, a)", 1, "chain names c before b: name the steps in the order the rule writes them"}}},
		{name: "chain inside an expression",
			item: "not (chain(b, a) is null) as f",
			want: []refusal{{"E-PAT-008", "a) is", 1, "chain names b before a: name the steps in the order the rule writes them"}}},
		{name: "chain in reverse order, and after it an aggregate, which only a window's select may call: the aggregate",
			item: "not (chain(b, a) is null and count() > 1) as f",
			want: []refusal{{"E-FN-001", "count()", 1, "count() is an aggregate: it belongs in a window rule's select"}}},
		{name: "chain with a name no step has, its steps in order",
			item: "chain(a, d, b) as e",
			want: []refusal{{"E-NAME-001", "d, b", 1, "unknown capture d; did you mean a?"}}},
		{name: "chain with an attribute that is called like the first step",
			from: oneKey + "k = S -> a = S", item: "chain(a, a.k) as e",
			want: []refusal{{"E-FN-001", "chain", 1, "chain takes capture names, got attr"}}},
		{name: "chain with an original text that is called like the first step",
			from: oneKey + "k = S -> a = S", item: "chain(a, raw(k)) as e",
			want: []refusal{{"E-FN-001", "chain", 1, "chain takes capture names, got raw"}}},
		{name: "two steps of one name, both in chain: the name alone is at fault",
			from: oneKey + "a = S -> o = S -> o = S", item: "chain(a, o, o) as e",
			want: []refusal{{"E-PAT-006", "o = S", 2, "capture o is named twice in rule P"}}},

		{name: "chain with a step left out", item: "chain(a, c) as e"},
		{name: "chain with every step", item: "chain(a, b, c) as e"},
		{name: "chain with an absence between its steps",
			from: key + "a = S and not R for 1 min -> b = S", item: "chain(a, b) as e"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			target := "stream E (k string, e object, ts timestamp);\n"
			if strings.HasSuffix(c.item, " as f") {
				target = "stream E (k string, f bool, ts timestamp);\n"
			}
			checkRefusals(t, base+target+plainRuleIntoOut,
				cmp.Or(c.from, three)+patternTail+"a.k, "+c.item+" insert into E;\n", c.want)
		})
	}
}
