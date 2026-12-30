package expr_test

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// The slots of the pattern `read = Actions and not Mail -> send = Mail -> again = Actions`: the absence takes one too.
const (
	slotRead = iota
	slotNoMail
	slotSend
	slotAgain
	matchSlots
)

// matchRow is a completed match: one event per slot. It has no other method of a Row, so an expression that reads a
// match in any other way panics.
type matchRow struct {
	expr.Row
	events [matchSlots]event.Event
}

func (r *matchRow) Event(slot int) event.Event { return r.events[slot] }

// matchScope is a select's scope over that pattern: Actions is timed by its attribute at, Mail by its arrival.
func matchScope(t testing.TB) scope {
	t.Helper()
	schema := func(stream string, timeAttr int, attrs ...event.Attr) event.Schema {
		s, err := event.NewSchema(stream, attrs, timeAttr)
		if err != nil {
			t.Fatalf("NewSchema(%s): %v", stream, err)
		}
		return s
	}
	actions := schema("Actions", 1, event.Attr{Name: "session", Type: event.TString},
		event.Attr{Name: "at", Type: event.TTimestamp}, event.Attr{Name: "cost", Type: event.TFloat},
		event.Attr{Name: "tool", Type: event.TString, Optional: true})
	mail := schema("Mail", event.ArrivalTime, event.Attr{Name: "to", Type: event.TString},
		event.Attr{Name: "meta", Type: event.TObject})
	return scope{captures: map[string]int{"read": slotRead, "send": slotSend, "again": slotAgain},
		schemas: []event.Schema{actions, mail, mail, actions}, bare: noBareName}
}

const (
	atTen          = 1767261600000 // 2026-01-01T10:00:00Z
	atThreePastTen = atTen + 3*60*1000
	readEntry      = `{"attrs":{"at":"2026-01-01T10:00:00.000Z","cost":0.5,"session":"s1","tool":null},"step":"read","stream":"Actions"}`
	sendEntry      = `{"attrs":{"meta":{"b":[1]},"to":"x@example.net"},"batch":"b1","step":"send","stream":"Mail","ts":"2026-01-01T10:03:00.000Z"}`
	againEntry     = `{"attrs":{"at":"2026-01-01T10:03:00.000Z","cost":2,"session":"s1","tool":"web"},"step":"again","stream":"Actions"}`
	wholeChain     = "[" + readEntry + "," + sendEntry + "," + againEntry + "]"
	mailToOther    = `[{"attrs":{"meta":null,"to":"other"},"step":"send","stream":"Mail","ts":"2026-01-01T10:00:00.000Z"}]`
)

// actionEvent is an event of Actions at ms.
func actionEvent(ms int64, cost float64, tool event.Value) event.Event {
	return event.Event{Ts: ms, Values: []event.Value{{Kind: event.TString, Str: "s1"},
		{Kind: event.TTimestamp, T: ms}, {Kind: event.TFloat, F: cost}, tool}}
}

// mailEvent is an event of Mail that arrived at ms.
func mailEvent(ms int64, batch, to string, meta event.Value) event.Event {
	return event.Event{Ts: ms, BatchID: batch, Values: []event.Value{{Kind: event.TString, Str: to}, meta}}
}

// completedMatch is the match readEntry, sendEntry and againEntry describe. The slot of the absence holds no event.
func completedMatch() *matchRow {
	return &matchRow{events: [matchSlots]event.Event{
		slotRead:  actionEvent(atTen, 0.5, event.Value{Kind: event.TString, Null: true}),
		slotSend:  mailEvent(atThreePastTen, "b1", "x@example.net", event.Value{Kind: event.TObject, Obj: `{"b":[1]}`}),
		slotAgain: actionEvent(atThreePastTen, 2, event.Value{Kind: event.TString, Str: "web"}),
	}}
}

// chainOf is the call chain(names...) built to run over matchScope.
func chainOf(t testing.TB, names ...string) expr.Expr {
	t.Helper()
	args := make([]model.Expr, len(names))
	for i, name := range names {
		args[i] = attrRef(name)
	}
	e, err := expr.BuildRunnable(call("chain", args...), matchScope(t))
	if err != nil {
		t.Fatalf("BuildRunnable(chain%v): %v", names, err)
	}
	return e
}

// evidenceOf evaluates e over r and returns the text of the object it gives.
func evidenceOf(t testing.TB, e expr.Expr, r *matchRow) string {
	t.Helper()
	v, err := e.Eval(r)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	text, ok := v.Obj.(string)
	if v.Kind != event.TObject || v.Null || !ok {
		t.Fatalf("Eval = %+v; want an object holding its JSON text", v)
	}
	return text
}

// TestChainListsTheNamedCapturesInTheWrittenOrder: chain gives an object, a JSON list with one entry per argument,
// a comma and no space between them: each capture whole, under the name the argument gives it, in its own stream's
// form. One stream captured by two steps gives two entries; a slot no argument names, an absence's, is not read.
func TestChainListsTheNamedCapturesInTheWrittenOrder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		names []string
		want  string
	}{
		{"one step", []string{"send"}, "[" + sendEntry + "]"},
		{"two streams", []string{"read", "send"}, "[" + readEntry + "," + sendEntry + "]"},
		{"one stream under two names", []string{"read", "again"}, "[" + readEntry + "," + againEntry + "]"},
		{"every step", []string{"read", "send", "again"}, wholeChain},
		{"another order", []string{"again", "read"}, "[" + againEntry + "," + readEntry + "]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := chainOf(t, c.names...)
			if e.Type() != event.TObject {
				t.Errorf("Type() = %v; want object", e.Type())
			}
			if got := evidenceOf(t, e, completedMatch()); got != c.want {
				t.Errorf("chain%v =\n%s\nwant\n%s", c.names, got, c.want)
			}
		})
	}
}

// TestChainGivesEachMatchATextOfItsOwn: an alert is delivered after its rule has gone on, so a later evaluation over
// another match changes no byte of an earlier one's text.
func TestChainGivesEachMatchATextOfItsOwn(t *testing.T) {
	t.Parallel()
	e := chainOf(t, "send")
	first := evidenceOf(t, e, completedMatch())
	other := &matchRow{events: [matchSlots]event.Event{
		slotSend: mailEvent(atTen, "", "other", event.Value{Kind: event.TObject, Null: true})}}
	if second := evidenceOf(t, e, other); second != mailToOther {
		t.Errorf("the second match's chain = %s; want %s", second, mailToOther)
	}
	if want := "[" + sendEntry + "]"; first != want {
		t.Errorf("the first match's chain became %s; want %s", first, want)
	}
}

// TestChainIsReadBackAsItWasWritten: the text parses with encoding/json, which finds every original value again, the
// quotes, controls and invisible characters of a payload included; and the engine's own decoder takes it as an
// object value and stores it as it is, so an alert's evidence survives a recording byte for byte.
func TestChainIsReadBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	const to = "say \"hi\"\\ \x00\n é😀 a\u200bb\u202e\u2028"
	match := completedMatch()
	match.events[slotSend] = mailEvent(atThreePastTen, "b\"1", to, event.Value{Kind: event.TObject, Obj: `{"é":[{"a":null}]}`})
	text := evidenceOf(t, chainOf(t, "read", "send"), match)

	type entry struct {
		Attrs                   map[string]any
		Batch, Step, Stream, TS string
	}
	var got []entry
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("encoding/json: %v\n%s", err, text)
	}
	want := []entry{
		{Attrs: map[string]any{"at": "2026-01-01T10:00:00.000Z", "cost": 0.5, "session": "s1", "tool": nil},
			Step: "read", Stream: "Actions"},
		{Attrs: map[string]any{"to": to, "meta": map[string]any{"é": []any{map[string]any{"a": nil}}}},
			Batch: "b\"1", Step: "send", Stream: "Mail", TS: "2026-01-01T10:03:00.000Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("encoding/json read %+v; want %+v", got, want)
	}

	alerts, err := event.NewSchema("Alerts", []event.Attr{{Name: "evidence", Type: event.TObject}}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	vals, _, err := event.NewDecoder(alerts).Decode([]byte(`{"evidence":`+text+`}`), nil)
	if err != nil {
		t.Fatalf("the engine's decoder: %v\n%s", err, text)
	}
	if vals[0].Obj != any(text) {
		t.Errorf("the engine's decoder stored %v; want %s", vals[0].Obj, text)
	}
}

// TestChainFailsWholeAndNamesTheStep: a capture that cannot be written fails the expression as any run-time error
// does, naming the step, with a null object and never a part of the list; the next match is not touched by it.
func TestChainFailsWholeAndNamesTheStep(t *testing.T) {
	t.Parallel()
	nonFinite, tooLate := completedMatch(), completedMatch()
	nonFinite.events[slotAgain] = actionEvent(atThreePastTen, math.NaN(), event.Value{Kind: event.TString, Null: true})
	tooLate.events[slotSend].Ts = math.MaxInt64
	for _, c := range []struct {
		name  string
		match *matchRow
		want  string
	}{
		{"a float JSON has no form for", nonFinite,
			`chain: step "again": stream "Actions": attribute "cost": a NaN or infinite float is not encodable`},
		{"an arrival outside the writable years", tooLate,
			`chain: step "send": stream "Mail": ts: a timestamp outside the years 0000-9999 is not encodable in RFC 3339`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := chainOf(t, "read", "send", "again")
			v, err := e.Eval(c.match)
			if _, ok := errors.AsType[*expr.RuntimeError](err); !ok || err.Error() != c.want {
				t.Errorf("Eval error = %v; want the run-time error %q", err, c.want)
			}
			if v != (event.Value{Kind: event.TObject, Null: true}) {
				t.Errorf("Eval = %+v with its error; want a null object", v)
			}
			if got := evidenceOf(t, e, completedMatch()); got != wholeChain {
				t.Errorf("the next match's chain =\n%s\nwant\n%s", got, wholeChain)
			}
		})
	}
}

// TestChainAllocatesItsTextAndNothingElse: once its buffer is warm, a chain costs the finished text and that text's
// box in Obj, whatever the number of its entries.
// Not parallel: testing.AllocsPerRun counts the whole process's allocations.
func TestChainAllocatesItsTextAndNothingElse(t *testing.T) {
	match := completedMatch()
	for _, names := range [][]string{{"read"}, {"read", "send", "again"}} {
		e := chainOf(t, names...)
		if allocs := testing.AllocsPerRun(200, func() { _, _ = e.Eval(match) }); allocs != 2 {
			t.Errorf("chain%v allocates %v times per call; want 2", names, allocs)
		}
	}
}
