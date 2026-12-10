package cep_test

// The value boundary: SendRow's checks, the row writer and reader, and the values the engine keeps once sent.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// TestSendRowChecks: one sub-test per check; each returns an error naming the attribute (or the index),
// nothing reaches the sink and the stream's stats stay unchanged.
func TestSendRowChecks(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	good := fcRow("ok", 1, fcAt(1))
	// afterGood fills the good row, then makes set's one bad write; good's own error, if any, is the fill's.
	afterGood := func(set func(cepio.RowWriter)) func(cepio.RowWriter) error {
		return func(w cepio.RowWriter) error {
			if err := good(w); err != nil {
				return err
			}
			set(w)
			return nil
		}
	}
	rows := []struct {
		name string
		fill func(cepio.RowWriter) error
		want string // in the error's text
	}{
		{"index out of range", afterGood(func(w cepio.RowWriter) { w.SetString(99, "x") }), "index 99"},
		{"wrong type", afterGood(func(w cepio.RowWriter) { w.SetInt(w.AttrIndex("s"), 1) }), "\"s\""},
		{"NaN", afterGood(func(w cepio.RowWriter) { w.SetFloat(w.AttrIndex("f"), math.NaN()) }), "\"f\""},
		{"+Inf", afterGood(func(w cepio.RowWriter) { w.SetFloat(w.AttrIndex("f"), math.Inf(1)) }), "\"f\""},
		{"malformed UTF-8", afterGood(func(w cepio.RowWriter) { w.SetString(w.AttrIndex("s"), "\xff") }), "\"s\""},
		{"object not compact", afterGood(func(w cepio.RowWriter) { w.SetObject(w.AttrIndex("o"), "{ \"a\": 1 }") }), "\"o\""},
		{"object not JSON", afterGood(func(w cepio.RowWriter) { w.SetObject(w.AttrIndex("o"), "[1,") }), "\"o\""},
		{"timestamp out of range", afterGood(func(w cepio.RowWriter) { w.SetTimestamp(w.AttrIndex("t"), 253402300800001) }), "\"t\""},
		{"s unset", func(w cepio.RowWriter) error {
			w.SetInt(w.AttrIndex("i"), 1)
			w.SetTimestamp(w.AttrIndex("t"), fcAt(1))
			return nil
		}, "\"s\""},
		{"t unset", func(w cepio.RowWriter) error {
			w.SetString(w.AttrIndex("s"), "x")
			w.SetInt(w.AttrIndex("i"), 1)
			return nil
		}, "\"t\""},
		{"SetNull on a non-optional attribute", afterGood(func(w cepio.RowWriter) { w.SetNull(w.AttrIndex("s")) }), "\"s\""},
		{"fill's error", func(w cepio.RowWriter) error {
			if err := good(w); err != nil {
				return err
			}
			return errors.New("the caller's own error")
		}, "the caller's own error"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			before := fcStats(t, ctx, h).Streams["S"]
			err := in.SendRow(ctx, "", row.fill)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Errorf("SendRow: %v; want an error naming %q", err, row.want)
			}
			if n := len(sink.Received()); n != 0 {
				t.Errorf("%d outputs; want none", n)
			}
			if after := fcStats(t, ctx, h).Streams["S"]; after != before {
				t.Errorf("StreamStats changed %+v → %+v; want unchanged", before, after)
			}
		})
	}
	fcSend(t, ctx, in, good)
	fcStop(t, ctx, h)
	if n := len(sink.Received()); n != 1 {
		t.Errorf("%d outputs from the good row; want 1", n)
	}
}

// TestRowWriterKeptPastFillPanics: a Set on a writer kept past its fill panics with ErrRowUsedAfterFill.
func TestRowWriterKeptPastFillPanics(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	var kept cepio.RowWriter
	fcSend(t, ctx, fcInput(t, h, "S"), func(w cepio.RowWriter) error { kept = w; return fcRow("a", 1, fcAt(1))(w) })
	defer func() {
		p := recover()
		err, _ := p.(error)
		if !errors.Is(err, cep.ErrRowUsedAfterFill) {
			t.Errorf("Set after fill: panic %v; want ErrRowUsedAfterFill", p)
		}
	}()
	kept.SetString(0, "late")
}

// TestWriterFromAPanickingFillIsDisarmed: a writer kept past its fill cannot write, even when the fill
// panicked: a later Set on it panics with ErrRowUsedAfterFill.
func TestWriterFromAPanickingFillIsDisarmed(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "p", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	var kept cepio.RowWriter
	func() {
		defer func() { _ = recover() }()
		_ = in.SendRow(ctx, "", func(w cepio.RowWriter) error { kept = w; panic("the caller's fill fails") }) //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}()
	if kept == nil {
		t.Fatal("the fill never ran")
	}
	var got any
	func() {
		defer func() { got = recover() }()
		kept.SetInt(kept.AttrIndex("i"), 1)
	}()
	if err, ok := got.(error); !ok || !errors.Is(err, cep.ErrRowUsedAfterFill) {
		t.Errorf("Set on a writer kept from a fill that panicked: recovered %v; want a panic with ErrRowUsedAfterFill", got)
	}
}

// TestSendRowValuesAreTheEnginesOnceSent: 10,000 rows in order, each its own values; the sink sees
// exactly 0…9999 in order (a reused slice would corrupt them, and -race would see it).
func TestSendRowValuesAreTheEnginesOnceSent(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	const n = 10000
	for i := 0; i < n; i++ {
		fcSend(t, ctx, in, fcRow(fmt.Sprint(i), int64(i), fcAt(float64(i))))
	}
	fcStop(t, ctx, h)
	recs := sink.Received()
	if len(recs) != n {
		t.Fatalf("%d outputs; want %d", len(recs), n)
	}
	for i, rec := range recs {
		if rec.Values[0] != fmt.Sprint(i) {
			t.Fatalf("output %d is %v; want %d", i, rec.Values[0], i)
		}
	}
}

// TestObjectRoundTripsAsText: an object enters and leaves as its JSON text.
func TestObjectRoundTripsAsText(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var got string
	var isNull bool
	var mu sync.Mutex
	sink := &fcFuncSink{mode: cepio.Append, write: func(_ context.Context, e cepio.OutEvent) error {
		mu.Lock()
		defer mu.Unlock()
		o := e.Row.AttrIndex("o")
		got, _ = e.Row.Object(o)
		isNull = e.Row.IsNull(o)
		return nil
	}}
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, cep.WithSink("O", sink))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "S"), func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("s"), "a")
		w.SetInt(w.AttrIndex("i"), 1)
		w.SetNull(w.AttrIndex("f"))
		w.SetObject(w.AttrIndex("o"), `{"a":[1,2]}`)
		w.SetTimestamp(w.AttrIndex("t"), fcAt(1))
		return nil
	})
	fcStop(t, ctx, h)
	mu.Lock()
	defer mu.Unlock()
	if got != `{"a":[1,2]}` || isNull {
		t.Errorf("Object(o) = %q, IsNull %v; want the JSON text, false", got, isNull)
	}
}

// TestRowReaderNullsAndTypes: a null reads as (zero, false) and IsNull; a wrong type is false; Len is
// the schema's; an unknown name is -1; outside the schema is Invalid and null.
func TestRowReaderNullsAndTypes(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var mu sync.Mutex
	var fails []string
	var writes int
	sink := &fcFuncSink{mode: cepio.Append, write: func(_ context.Context, e cepio.OutEvent) error {
		mu.Lock()
		defer mu.Unlock()
		writes++
		row := e.Row
		f, s, i := row.AttrIndex("f"), row.AttrIndex("s"), row.AttrIndex("i")
		if v, ok := row.Float(f); v != 0 || ok {
			fails = append(fails, fmt.Sprintf("Float(f) = %v, %v; want 0, false", v, ok))
		}
		if !row.IsNull(f) {
			fails = append(fails, "IsNull(f) false; want true")
		}
		if v, ok := row.Int(s); v != 0 || ok {
			fails = append(fails, fmt.Sprintf("Int(s) = %v, %v; want 0, false (wrong type)", v, ok))
		}
		if v, ok := row.String(s); v != "a" || !ok {
			fails = append(fails, fmt.Sprintf("String(s) = %q, %v; want a, true", v, ok))
		}
		if v, ok := row.Int(i); v != 7 || !ok {
			fails = append(fails, fmt.Sprintf("Int(i) = %v, %v; want 7, true", v, ok))
		}
		if row.Len() != 5 {
			fails = append(fails, fmt.Sprintf("Len() = %d; want 5", row.Len()))
		}
		if row.AttrIndex("zzz") != -1 {
			fails = append(fails, "AttrIndex(zzz) != -1")
		}
		if row.AttrType(s) != cepio.String || row.AttrType(f) != cepio.Float || row.AttrType(99) != cepio.Invalid {
			fails = append(fails, "AttrType wrong for s, f or 99")
		}
		if !row.IsNull(99) {
			fails = append(fails, "IsNull(99) false; want true outside the schema")
		}
		if v, ok := row.Timestamp(row.AttrIndex("ts")); v != fcAt(1) || !ok {
			fails = append(fails, fmt.Sprintf("Timestamp(ts) = %v, %v; want %d, true", v, ok, fcAt(1)))
		}
		return nil
	}}
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, cep.WithSink("O", sink))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "S"), fcRow("a", 7, fcAt(1)))
	fcStop(t, ctx, h)
	mu.Lock()
	defer mu.Unlock()
	if writes != 1 {
		t.Errorf("the sink's Write ran %d times; want 1 (every check runs inside it)", writes)
	}
	for _, f := range fails {
		t.Error(f)
	}
	if st := fcStats(t, ctx, h); st.Sinks["O"][0].Errors != 0 {
		t.Errorf("sink errors %d; want 0", st.Sinks["O"][0].Errors)
	}
	_ = inmemory.Sink{}
}

// TestNullTimeAttributeIsRefused: an event-time stream whose time attribute is declared optional is refused at Deploy,
// or a row whose time attribute is SetNull is refused by SendRow; it never enters with a null stamp read as 0.
func TestNullTimeAttributeIsRefused(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src := strings.Replace(fcFwdSrc, "t timestamp)", "t timestamp optional)", 1)
	sink, bind := fcSink("O")
	h, err := r.Deploy(ctx, "nt", src, bind)
	if err != nil {
		return // refused at Deploy: holds
	}
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	err = in.SendRow(ctx, "", func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("s"), "x")
		w.SetInt(w.AttrIndex("i"), 1)
		w.SetNull(w.AttrIndex("t"))
		return nil
	})
	fcStop(t, ctx, h)
	if err == nil {
		t.Errorf("SendRow with the time attribute SetNull was accepted (outputs %d); want an error naming t", len(sink.Received()))
	}
}

// TestExtremeValuesCrossUnchanged (guard): the smallest and largest int, timestamps at year 0000 and at the last
// millisecond of 9999, and every optional attribute null cross SendRow into the sink unchanged.
func TestExtremeValuesCrossUnchanged(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "x", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	const year0, year9999 = int64(-62167219200000), int64(253402300799999)
	fcSend(t, ctx, in, fcRow("lo", math.MinInt64, year0))
	fcSend(t, ctx, in, fcRow("hi", math.MaxInt64, year9999))
	fcStop(t, ctx, h)
	out := sink.Received()
	if len(out) != 2 {
		t.Fatalf("%d outputs; want 2", len(out))
	}
	for i, want := range []struct {
		i  int64
		ts int64
	}{{math.MinInt64, year0}, {math.MaxInt64, year9999}} {
		got := out[i]
		if len(got.Values) < 4 || got.Values[1] != want.i || got.Timestamp != want.ts || got.Values[2] != nil || got.Values[3] != nil {
			t.Errorf("output %d: values %v, ts %d, canonical %s; want i %d, ts %d, f and o null", i, got.Values, got.Timestamp, got.Canonical, want.i, want.ts)
		}
	}
}

// TestBoolDurationAndObjectCrossTheBoundary: bool, duration and object values cross the writer and the reader; the writer's
// AttrType; EndBatch through the handler; Undeploy of a never-started app.
func TestBoolDurationAndObjectCrossTheBoundary(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "types", fcTypesSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	err := in.SendRow(ctx, "b1", func(w cepio.RowWriter) error {
		if w.AttrType(w.AttrIndex("b")) != cepio.Bool || w.AttrType(w.AttrIndex("d")) != cepio.Duration || w.AttrType(99) != cepio.Invalid {
			t.Error("RowWriter.AttrType")
		}
		w.SetBool(w.AttrIndex("b"), true)
		w.SetDuration(w.AttrIndex("d"), 1500)
		w.SetObject(w.AttrIndex("o"), `{"a":1}`)
		w.SetTimestamp(w.AttrIndex("ts"), fcAt(1))
		return nil
	})
	if err != nil {
		t.Fatalf("SendRow: %v", err)
	}
	if err := in.EndBatch(ctx, "b1"); err != nil {
		t.Fatalf("EndBatch: %v", err)
	}
	fcStop(t, ctx, h)
	recs := sink.Received()
	if len(recs) != 1 || recs[0].Values[0] != true || recs[0].Values[1] != int64(1500) || recs[0].Values[2] != `{"a":1}` {
		t.Fatalf("records %+v; want b true, d 1500, o {\"a\":1}", recs)
	}
	st, err := h.Stats(ctx)
	if err != nil || st.Streams["S"].Batches != 1 {
		t.Errorf("Stats %+v, %v; want Batches 1", st, err)
	}
	h2 := fcDeploy(t, ctx, r, "types2", fcTypesSrc, bind)
	if err := h2.Undeploy(ctx); err != nil {
		t.Errorf("Undeploy of a never-started app: %v; want nil", err)
	}
}

// TestSendRowWithAnExpiredContextSendsNothing: an expired ctx on SendRow is its error, nothing sent.
func TestSendRowWithAnExpiredContextSendsNothing(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{Intake: 1, SinkQueue: 1})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	expired, cancel := context.WithDeadline(ctx, time.Unix(0, 0))
	defer cancel()
	if err := fcInput(t, h, "S").SendRow(expired, "", fcRow("a", 1, fcAt(1))); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("SendRow with an expired ctx: %v; want DeadlineExceeded", err)
	}
	fcStop(t, ctx, h)
	if n := len(sink.Received()); n != 0 {
		t.Errorf("%d outputs; want 0", n)
	}
}
