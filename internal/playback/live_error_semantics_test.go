package playback_test

// The runtime's error semantics (SEMANTICS §10) and the invisible-character flag, live: the program's text through
// the real runtime, its payloads through SendPayload. startCounting runs them: the live harness (live_helpers_test.go)
// without its canonical rendering, which is playback's.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
)

// startCounting is startLive for tests that count outputs or read two values of each: no recorder, and every output
// kept as keep writes it instead of as its canonical line, so it needs nothing of playback. Each output must still
// carry its stream's attributes, each of its declared type, and no timestamp outside the years 0000 to 9999.
func startCounting(t testing.TB, p *plan.App, shards int, now func() int64, keep func(event.Schema, event.Event) string) *liveRun {
	t.Helper()
	l := &liveRun{t: t, p: p, res: runOutputs{outs: map[int][]string{}}}
	var sinks []runtime.SinkBinding
	for i, st := range p.Streams {
		if !st.Derived {
			continue
		}
		sinks = append(sinks, runtime.SinkBinding{Stream: i, Sink: func(e event.Event) error {
			line := "" // an output that does not conform counts, unread: keep may index past its values
			if err := conforms(st.Schema, e); err != nil {
				t.Errorf("output %v: %v", e, err)
			} else {
				line = keep(st.Schema, e)
			}
			l.mu.Lock()
			l.res.outs[e.StreamID] = append(l.res.outs[e.StreamID], line)
			l.mu.Unlock()
			return nil
		}})
	}
	r, err := runtime.Start(runtime.Config{Shards: shards, Now: now, TickEvery: 0}, []runtime.App{runtime.FromPlan(p, nil, sinks)})
	if err != nil {
		t.Fatalf("runtime.Start (shards %d): %v", shards, err)
	}
	l.r = r
	l.ctx, l.cancel = context.WithTimeout(context.Background(), 60*time.Second) // only breaks a hang
	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := r.Close(cctx); err != nil {
			t.Errorf("Close: %v", err)
		}
		l.cancel()
	})
	return l
}

// conforms is nil when e carries one value per attribute of s, each of its declared type (a null keeps its type), and
// every timestamp in it, e's own included, is an instant RFC 3339 can write: the years 0000 to 9999.
func conforms(s event.Schema, e event.Event) error {
	if len(e.Values) != s.NumAttrs() {
		return fmt.Errorf("stream %q: %d values for %d attributes", s.Stream(), len(e.Values), s.NumAttrs())
	}
	for i, v := range e.Values {
		a := s.Attr(i)
		if v.Kind != a.Type {
			return fmt.Errorf("stream %q: attribute %q holds a %v value; it is declared %v", s.Stream(), a.Name, v.Kind, a.Type)
		}
		if v.Kind == event.TTimestamp && !v.Null && !event.TimestampInRange(v.T) {
			return fmt.Errorf("stream %q: attribute %q holds %d ms, outside the years 0000 to 9999", s.Stream(), a.Name, v.T)
		}
	}
	if !event.TimestampInRange(e.Ts) {
		return fmt.Errorf("stream %q: Ts %d ms, outside the years 0000 to 9999", s.Stream(), e.Ts)
	}
	return nil
}

// outputValues is e's values, for the tests that count outputs and print them only on a failure.
func outputValues(_ event.Schema, e event.Event) string { return fmt.Sprint(e.Values) }

// keyAndFlag is "<k> <flag>" of an output of invisiblesFlagProgram; a null flag is "null", as JSON writes it.
func keyAndFlag(s event.Schema, e event.Event) string {
	var k, flag string
	for i, v := range e.Values {
		switch {
		case s.Attr(i).Name == "k":
			k = v.Str
		case s.Attr(i).Name == "flag" && v.Null:
			flag = "null"
		case s.Attr(i).Name == "flag":
			flag = fmt.Sprint(v.B)
		}
	}
	return k + " " + flag
}

// errorClassesProgram: one source stream S read by three rules. Divide is keyed by the optional k and divides by d; Cast
// casts the text tag to an int; Plain is key-less and fires on every accepted event — the witness that an event a
// rule drops still reaches the others (SEMANTICS §10: "one rule's bug can never censor an event for another rule").
const errorClassesProgram = `language cep/0.1;

stream S (k string optional, n int, d int, tag string, ts timestamp)
  time ts watermark bounded 1 min;

stream O1 (k string, q int, ts timestamp);
stream O2 (tag string, ts timestamp);
stream O3 (k string optional, ts timestamp);

rule Divide
  intent 'n over d, per key.'
  partition by k of S ttl 1 hour
  from S[n / d > 0]
  select k, n / d as q
  insert into O1;

rule Cast
  intent 'The tag read as a number.'
  from S[cast(tag, 'int') > 0]
  select tag
  insert into O2;

rule Plain
  intent 'Every accepted event.'
  from S
  select k
  insert into O3;
`

// streamSPayload is an S payload at T0 + at; fields overrides or adds members verbatim (a member written twice keeps its
// last value): streamSPayload(0, `"d":0`) divides by zero.
func streamSPayload(at int64, fields ...string) string {
	base := fmt.Sprintf(`{"k":"a","n":6,"d":2,"tag":"7","ts":%q`, rfc3339Millis(ldT0+at))
	for _, f := range fields {
		base += "," + f
	}
	return base + "}"
}

// TestEachErrorClassMovesOnlyItsOwnCounters: one row per line of the error-semantics table, each in its own
// runtime, through SendPayload (and Send for the last line). Each row names exactly the counters it moves —
// StreamStats of S and Divide's, Cast's and Plain's RuleStats — and how many outputs each rule gives; every other
// counter stays zero.
func TestEachErrorClassMovesOnlyItsOwnCounters(t *testing.T) {
	t.Parallel()
	type ruleWant struct{ KeyErrors, Errored int64 }
	rows := []struct {
		name     string
		payloads []string
		send     *event.Event // a typed Send after the payloads; nil: none
		sendErr  bool         // the Send must be refused (an error to the caller)
		stream   struct{ Late, Rejected, Unknown, FlagOverrides int64 }
		rules    [3]ruleWant // Divide, Cast, Plain
		outs     [3]int      // O1 (Divide), O2 (Cast), O3 (Plain)
	}{
		// Line 1 of the table: rejected payloads — StreamStats.Rejected, dropped for every rule.
		{name: "not JSON", payloads: []string{`this is not json`},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "not one JSON object", payloads: []string{`[1,2,3]`},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "a value of the wrong type", payloads: []string{streamSPayload(0, `"n":"six"`)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "a non-optional attribute missing", payloads: []string{fmt.Sprintf(`{"k":"a","d":2,"tag":"7","ts":%q}`, rfc3339Millis(ldT0))},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "a non-optional attribute null", payloads: []string{streamSPayload(0, `"n":null`)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "the time attribute missing", payloads: []string{`{"k":"a","n":6,"d":2,"tag":"7"}`},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "the time attribute null", payloads: []string{streamSPayload(0, `"ts":null`)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}},
		{name: "a rejected payload between two good ones", payloads: []string{streamSPayload(0), `{"k":`, streamSPayload(ldSec)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Rejected: 1}, outs: [3]int{2, 2, 2}},
		// Line 2: an undeclared key — counted per occurrence, the event goes on.
		{name: "keys the schema does not declare", payloads: []string{streamSPayload(0, `"extra":1`, `"more":"x"`), streamSPayload(ldSec, `"extra":true`)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Unknown: 3}, outs: [3]int{2, 2, 2}},
		// Line 3: a payload's own text_invisibles — counted, whatever its value; the event goes on.
		{name: "a payload's own text_invisibles", payloads: []string{streamSPayload(0, `"text_invisibles":false`), streamSPayload(ldSec, `"text_invisibles":true`)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{FlagOverrides: 2}, outs: [3]int{2, 2, 2}},
		// Line 4: stream-late — StreamStats.Late, dropped for every rule (10:10, then 10:00 behind the 1 min bound).
		{name: "stream-late", payloads: []string{streamSPayload(10 * ldMin), streamSPayload(0)},
			stream: struct{ Late, Rejected, Unknown, FlagOverrides int64 }{Late: 1}, outs: [3]int{1, 1, 1}},
		// Line 5: a null key part — Divide's KeyErrors, dropped for Divide only.
		{name: "a null key", payloads: []string{streamSPayload(0, `"k":null`)},
			rules: [3]ruleWant{{KeyErrors: 1}, {}, {}}, outs: [3]int{0, 1, 1}},
		{name: "an absent optional key", payloads: []string{fmt.Sprintf(`{"n":6,"d":2,"tag":"7","ts":%q}`, rfc3339Millis(ldT0))},
			rules: [3]ruleWant{{KeyErrors: 1}, {}, {}}, outs: [3]int{0, 1, 1}},
		// Line 6: expression errors — the rule's Errored, dropped for that rule only.
		{name: "division by zero", payloads: []string{streamSPayload(0, `"d":0`)},
			rules: [3]ruleWant{{Errored: 1}, {}, {}}, outs: [3]int{0, 1, 1}},
		{name: "a failed cast", payloads: []string{streamSPayload(0, `"tag":"seven"`)},
			rules: [3]ruleWant{{}, {Errored: 1}, {}}, outs: [3]int{1, 0, 1}},
		// Line 7: a malformed typed Send — an error to the caller, nothing counted, nothing emitted.
		{name: "a typed Send with too few values", send: &event.Event{StreamID: 0, Ts: ldT0, Values: []event.Value{ldStr("a")}}, sendErr: true},
		{name: "a typed Send with a null non-optional value", sendErr: true, send: &event.Event{StreamID: 0, Ts: ldT0, Values: []event.Value{
			ldStr("a"), {Kind: event.TInt, Null: true}, {Kind: event.TInt, I: 2}, ldStr("7"), {Kind: event.TTimestamp, T: ldT0}}}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			p := buildProgram(t, "errors.cep", errorClassesProgram)
			s := streamIndex(t, p, "S")
			live := startCounting(t, p, 2, newSteppingClock(ldT0, ldSec).now, outputValues)
			for _, js := range row.payloads {
				live.payload(s, js)
			}
			if row.send != nil {
				err := live.r.Send(live.ctx, 0, *row.send)
				if row.sendErr != (err != nil) {
					t.Fatalf("Send(%v): error %v; want an error: %v", row.send, err, row.sendErr)
				}
			}
			res := live.finish()
			ss := streamStatsOf(t, res.stats, s)
			got := struct{ Late, Rejected, Unknown, FlagOverrides int64 }{ss.Late, ss.Rejected, ss.Unknown, ss.FlagOverrides}
			if got != row.stream {
				t.Errorf("S's StreamStats %+v; want %+v", ss, row.stream)
			}
			for i, name := range []string{"Divide", "Cast", "Plain"} {
				rs := comparableRuleStats(t, res.stats, ruleIndex(t, p, name))
				if (ruleWant{rs.KeyErrors, rs.Errored}) != row.rules[i] {
					t.Errorf("%s's RuleStats %+v; want KeyErrors %d, Errored %d", name, rs, row.rules[i].KeyErrors, row.rules[i].Errored)
				}
			}
			for i, name := range []string{"O1", "O2", "O3"} {
				if n := len(res.outs[streamIndex(t, p, name)]); n != row.outs[i] {
					t.Errorf("%s: %d outputs %v; want %d", name, n, res.outs[streamIndex(t, p, name)], row.outs[i])
				}
			}
		})
	}
}

// TestSendPayloadRefusesAWrongTarget: a wrong app, a derived stream or an unknown stream id is an error
// to the caller, as Send's is; a well-formed payload on a source stream is not.
func TestSendPayloadRefusesAWrongTarget(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "errors.cep", errorClassesProgram)
	live := startCounting(t, p, 1, newSteppingClock(ldT0, ldSec).now, outputValues)
	if err := live.r.SendPayload(live.ctx, 0, streamIndex(t, p, "S"), []byte(streamSPayload(0))); err != nil {
		t.Fatalf("SendPayload on S: %v; want nil", err)
	}
	for _, c := range []struct {
		name   string
		app    int
		stream int
	}{
		{"a wrong app", 1, streamIndex(t, p, "S")},
		{"a derived stream", 0, streamIndex(t, p, "O1")},
		{"an unknown stream id", 0, len(p.Streams)},
		{"a negative stream id", 0, -1},
	} {
		if err := live.r.SendPayload(live.ctx, runtime.AppID(c.app), c.stream, []byte(streamSPayload(0))); err == nil {
			t.Errorf("%s: SendPayload returned nil; want an error to the caller", c.name)
		}
	}
	res := live.finish()
	if n := len(res.outs[streamIndex(t, p, "O3")]); n != 1 {
		t.Errorf("Plain gave %d outputs; want 1 (the one good payload)", n)
	}
}

// invisiblesFlagProgram: S does not declare text_invisibles, SD declares it as a non-optional bool (text_invisibles "can be
// read on every stream"); each rule projects the flag, so every output carries the value the rule read.
const invisiblesFlagProgram = `language cep/0.1;

stream S (k string, note string, ts timestamp)
  time ts watermark bounded 1 min;

stream SD (k string, note string, text_invisibles bool, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, flag bool, ts timestamp);
stream OD (k string, flag bool, ts timestamp);

rule Flag
  intent 'Each event with its invisible-character flag.'
  from S
  select k, text_invisibles as flag
  insert into O;

rule FlagDeclared
  intent 'Each event with its declared invisible-character flag.'
  from SD
  select k, text_invisibles as flag
  insert into OD;
`

// flagCase is one event and the flag its rule must read.
type flagCase struct {
	k, payload string // payload "" → a typed Send
	want       bool
}

// flagCases are the invisible-flag events on stream name, each with a distinct key, 1 s apart.
func flagCases(name string) []flagCase {
	pl := func(at int64, k, note, extra string) string {
		return fmt.Sprintf(`{"k":%q,"note":"%s","ts":%q%s}`, k, note, rfc3339Millis(ldT0+at), extra)
	}
	return []flagCase{
		{"clean", pl(0, "clean", "plain text", ""), false},
		{"computed", pl(ldSec, "computed", "a"+zeroWidthSpaceEscape+"b", ""), true},                                           // no text_invisibles: computed
		{"overridden-false", pl(2*ldSec, "overridden-false", "a"+zeroWidthSpaceEscape+"b", `,"text_invisibles":false`), true}, // a payload's false over a ZWSP → true
		{"overridden-true", pl(3*ldSec, "overridden-true", "plain", `,"text_invisibles":true`), false},                        // a payload's true over clean text → false
		{"typed", "", false}, // a typed Send with Invisibles: true over clean text → false
	}
}

// runFlagCases sends name's cases (the typed one with Invisibles set and, on SD, the declared slot true) and returns
// the flag each key's output carries, and the stream's counters.
func runFlagCases(t *testing.T, src, name, out string) (map[string]string, int64) {
	t.Helper()
	p := buildProgram(t, "flag.cep", src)
	s := streamIndex(t, p, name)
	live := startCounting(t, p, 1, newSteppingClock(ldT0, ldSec).now, keyAndFlag)
	sch := p.Streams[s].Schema
	for _, c := range flagCases(name) {
		if c.payload != "" {
			live.payload(s, c.payload)
			continue
		}
		vals := make([]event.Value, sch.NumAttrs())
		for i := range vals {
			a := sch.Attr(i)
			switch {
			case a.Name == "k":
				vals[i] = ldStr(c.k)
			case a.Name == "note":
				vals[i] = ldStr("plain")
			case a.Name == event.InvisiblesAttr:
				vals[i] = event.Value{Kind: event.TBool, B: true} // a caller's value in the declared slot: overwritten
			case a.Type == event.TTimestamp:
				vals[i] = event.Value{Kind: event.TTimestamp, T: ldT0 + 4*ldSec}
			}
		}
		if err := live.r.Send(live.ctx, 0, event.Event{StreamID: s, Ts: ldT0 + 4*ldSec, Values: vals, Invisibles: true}); err != nil {
			t.Fatalf("typed Send: %v", err)
		}
	}
	res := live.finish()
	flags := map[string]string{}
	for _, line := range res.outs[streamIndex(t, p, out)] {
		k, flag, _ := strings.Cut(line, " ")
		flags[k] = flag
	}
	return flags, streamStatsOf(t, res.stats, s).FlagOverrides
}

// checkFlags asserts the cases' flags and the override count (2: the two payloads carrying text_invisibles; the
// typed Send counts nothing).
func checkFlags(t *testing.T, flags map[string]string, overrides int64) {
	t.Helper()
	for _, c := range flagCases("") {
		if want := fmt.Sprint(c.want); flags[c.k] != want {
			t.Errorf("key %s: the rule read text_invisibles = %s; want %s (the engine's flag, computed in the ingest step)", c.k, flags[c.k], want)
		}
	}
	if overrides != 2 {
		t.Errorf("FlagOverrides %d; want 2 (each payload carrying text_invisibles, whatever its value)", overrides)
	}
}

// TestInvisiblesFlagIsReadableOnEveryStream: the flag computed once in the ingest step, on a stream that does not declare
// text_invisibles (S: the name resolves on every source stream, "text_invisibles can be read on every stream"; the
// expression node reads Row.Invisibles()) and on one that declares it as bool (SD): a payload's own value ignored and
// counted, a caller's Invisibles overwritten, and both rules reading the same engine flag.
func TestInvisiblesFlagIsReadableOnEveryStream(t *testing.T) {
	t.Parallel()
	flags, overrides := runFlagCases(t, invisiblesFlagProgram, "S", "O")
	checkFlags(t, flags, overrides)
	flagsD, overridesD := runFlagCases(t, invisiblesFlagProgram, "SD", "OD")
	checkFlags(t, flagsD, overridesD)
}
