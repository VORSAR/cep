package validate

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// flaggedRow is a row on which only the event in slot holds an invisible character. It answers nothing else.
type flaggedRow struct {
	expr.Row
	slot int
}

func (r flaggedRow) Invisibles(slot int) bool { return slot == r.slot }

// ruleScope is the scope the checker gives the first rule of app, with bare names reading slot 0.
func ruleScope(app *model.App) *scope {
	c := &checker{app: app, streams: map[string]*model.Stream{}, tables: map[string]*model.Table{}, params: map[string]*model.Param{}}
	c.index()
	return c.scopeOf(&app.Rules[0])
}

// slotsFlagged builds node in scope sc and returns the slots, of the first n, whose event alone being flagged makes it
// true.
func slotsFlagged(t *testing.T, node model.Expr, sc *scope, n int) []int {
	t.Helper()
	e, err := expr.Build(node, sc)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var slots []int
	for slot := range n {
		v, err := e.Eval(flaggedRow{slot: slot})
		if err != nil {
			t.Fatalf("Eval with slot %d flagged: %v", slot, err)
		}
		if v.B {
			slots = append(slots, slot)
		}
	}
	return slots
}

// TestTextInvisiblesReadsItsOwnElementsEvent: Check accepts text_invisibles in every filter of a pattern and in a plain
// rule's; in the scope Check types each filter with, the bare name reads the flag of that filter's own event and
// capture.text_invisibles the capture's.
func TestTextInvisiblesReadsItsOwnElementsEvent(t *testing.T) {
	t.Parallel()
	pattern := base + "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every a = S[text_invisibles]" +
		" -> b = R[text_invisibles] and not S[text_invisibles] for 1 min" + patternTail + "a.k insert into Out;\n"
	qualified := base + "rule P intent 'x' partition by k of S, k of R ttl 1 hour from every a = S" +
		" -> b = R[a.text_invisibles] and not S[b.text_invisibles] for 1 min" + patternTail + "a.k insert into Out;\n"
	plain := base + "rule P intent 'x' from S[text_invisibles] select k insert into Out;\n"
	for _, src := range []string{pattern, qualified, plain} {
		if got := findings(t, "unit.cep", src, Options{}); len(got) != 0 {
			t.Errorf("findings %v; want none for\n%s", got, src)
		}
	}

	filters := func(app *model.App) (step, absence model.Expr) {
		for _, el := range app.Rules[0].Body.Pattern.Elements {
			for _, st := range el.Steps {
				step = st.Source.Filter // the last step's
			}
			if el.Kind == model.ElemAbsence {
				absence = el.Absence.Filter
			}
		}
		return step, absence
	}
	patternApp, qualifiedApp, plainApp := parse(t, pattern), parse(t, qualified), parse(t, plain)
	bareStep, bareAbsence := filters(patternApp)
	stepOfA, absenceOfB := filters(qualifiedApp)
	for _, c := range []struct {
		name string
		app  *model.App
		node model.Expr
		at   int // the filter's own slot: a 0, b 1, the absence 2
		want []int
	}{
		{"the first step", patternApp, patternApp.Rules[0].Body.Pattern.Elements[0].Steps[0].Source.Filter, 0, []int{0}},
		{"the second step", patternApp, bareStep, 1, []int{1}},
		{"the absence", patternApp, bareAbsence, 2, []int{2}},
		{"a's flag in the second step", qualifiedApp, stepOfA, 1, []int{0}},
		{"b's flag in the absence", qualifiedApp, absenceOfB, 2, []int{1}},
		{"a plain rule", plainApp, plainApp.Rules[0].Body.Source.Filter, 0, []int{0}},
	} {
		if got := slotsFlagged(t, c.node, ruleScope(c.app).at(c.at), 3); !slices.Equal(got, c.want) {
			t.Errorf("%s: true when the event in slot %v is flagged; want %v", c.name, got, c.want)
		}
	}
}

// TestTextInvisiblesInASelect: a plain rule's select takes the bare flag; a pattern's takes only a capture's, and
// refuses the bare name as E-NAME-001 at the name, naming the capture whose stream declares it.
func TestTextInvisiblesInASelect(t *testing.T) {
	t.Parallel()
	const streams = "stream Q (k string, text_invisibles bool, ts timestamp)" + idleTimeClause +
		"stream F (k string, f bool, ts timestamp);\n"
	pattern := func(source, item string) string {
		return base + streams + "rule P intent 'x' partition by k of " + source + " ttl 1 hour from every a = " + source +
			patternTail + "a.k, " + item + " insert into F;\n" + plainRuleIntoOut
	}
	for _, c := range []struct{ name, src, at, msg string }{
		{name: "a plain rule", src: base + streams +
			"rule P intent 'x' from S select k, text_invisibles as f insert into F;\n" + plainRuleIntoOut},
		{name: "a capture's", src: pattern("S", "a.text_invisibles as f")},
		{name: "bare in a pattern", src: pattern("S", "text_invisibles as f"), at: "text_invisibles as f",
			msg: "unknown attribute text_invisibles"},
		{name: "bare under not in a pattern", src: pattern("S", "not text_invisibles as f"), at: "text_invisibles as f",
			msg: "unknown attribute text_invisibles"},
		{name: "bare in a pattern over a stream that declares it", src: pattern("Q", "text_invisibles as f"),
			at: "text_invisibles as f", msg: "did you mean a.text_invisibles?"},
	} {
		got := findings(t, "unit.cep", c.src, Options{})
		if c.at == "" {
			if len(got) != 0 {
				t.Errorf("%s: findings %v; want none", c.name, got)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: findings %v; want one E-NAME-001", c.name, got)
			continue
		}
		want := "E-NAME-001 at " + posOf(t, c.src, c.at, 1, 0)
		if !strings.HasPrefix(got[0].String(), want+": ") || !strings.Contains(got[0].Msg, c.msg) {
			t.Errorf("%s: %s; want %s with %q", c.name, got[0], want, c.msg)
		}
	}
}

// TestScopeGivesEachSlotsSchema: a slot's schema is its element's stream as declared: the name, every attribute in
// order with its type and optionality, and the time attribute. Bare is the filter's own slot, and none in a pattern's
// select.
func TestScopeGivesEachSlotsSchema(t *testing.T) {
	t.Parallel()
	app := parse(t, base+"stream Heard (k string, o object optional) time arrival;\n"+
		"rule P intent 'x' partition by k of S, k of Heard ttl 1 hour from every a = S and not Heard for 1 min -> b = R"+
		patternTail+"a.k insert into Out;\n")
	sc := ruleScope(app)
	for slot, want := range []struct {
		stream   string
		attrs    []event.Attr
		timeAttr int
	}{
		{"S", []event.Attr{{Name: "k", Type: event.TString}, {Name: "n", Type: event.TInt},
			{Name: "note", Type: event.TString, Optional: true}, {Name: "ts", Type: event.TTimestamp}}, 3},
		{"Heard", []event.Attr{{Name: "k", Type: event.TString}, {Name: "o", Type: event.TObject, Optional: true}},
			event.ArrivalTime},
		{"R", []event.Attr{{Name: "k", Type: event.TString}, {Name: "m", Type: event.TInt}, {Name: "ts", Type: event.TTimestamp}}, 2},
	} {
		wantSchema, err := event.NewSchema(want.stream, want.attrs, want.timeAttr)
		if err != nil {
			t.Fatal(err)
		}
		if got := sc.Schema(slot); !reflect.DeepEqual(got, wantSchema) {
			t.Errorf("Schema(%d) = %+v; want %+v", slot, got, wantSchema)
		}
		if bare, ok := sc.at(slot).Bare(); bare != slot || !ok {
			t.Errorf("Bare in slot %d's filter = %d, %v; want %d, true", slot, bare, ok, slot)
		}
	}
	if _, ok := sc.at(-1).Bare(); ok {
		t.Error("a bare name resolves in a pattern's select")
	}
}

// TestScopeSchemaOfAFaultyDeclaration: a time attribute that is unknown or no timestamp leaves the attributes typed,
// with no time attribute; an attribute declared twice gives the zero Schema.
func TestScopeSchemaOfAFaultyDeclaration(t *testing.T) {
	t.Parallel()
	const rule = "rule P intent 'x' from S select k insert into Out;\n"
	for _, c := range []struct{ name, stream, want string }{
		{"an unknown time attribute", "stream S (k string, n int) time nope watermark ascending;\n", "S"},
		{"a time attribute that is no timestamp", "stream S (k string, n int) time n watermark ascending;\n", "S"},
		{"an attribute declared twice", "stream S (k string, k int) time arrival;\n", ""},
	} {
		app := parse(t, "language cep/0.1;\n"+c.stream+"stream Out (k string);\n"+rule)
		got := ruleScope(app).Schema(0)
		attrs := 0
		if c.want != "" {
			attrs = 2
		}
		if got.Stream() != c.want || got.NumAttrs() != attrs || (attrs > 0 && got.TimeAttr() != event.ArrivalTime) {
			t.Errorf("%s: %+v; want stream %q with %d attributes and no time attribute", c.name, got, c.want, attrs)
		}
	}
}
