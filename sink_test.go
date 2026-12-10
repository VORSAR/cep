package cep_test

// Sinks and emitters, and the row reader a sink reads each output through.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// TestEmitIsSafeForConcurrentUse: 8 goroutines × 1000 Emit inside one Open; 8000 outputs.
func TestEmitIsSafeForConcurrentUse(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	emitted := make(chan struct{}) // the test waits for the emits before stopping (a row emitted after Stop began is
	// refused)
	src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
		var wg sync.WaitGroup
		var first atomic.Value
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func(g int) {
				defer wg.Done()
				for i := 0; i < 1000; i++ {
					// One timestamp for every row: interleaved times from 8 goroutines are stream-late on a bounded
					// watermark (SEMANTICS §2), which is the language's rule, not the Emitter's.
					if err := emit.Emit(sctx, "", fcRow(fmt.Sprint(g), int64(i), fcAt(1))); err != nil {
						first.CompareAndSwap(nil, err)
						return
					}
				}
			}(g)
		}
		wg.Wait()
		close(emitted)
		if err, _ := first.Load().(error); err != nil {
			return err
		}
		<-sctx.Done()
		return nil
	})
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithSource("S", src))
	fcStart(t, ctx, h)
	select {
	case <-emitted:
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the source's emits: %v", ctx.Err())
	}
	rep := fcStop(t, ctx, h)
	if len(rep.SourceErrors) != 0 {
		t.Errorf("SourceErrors %v; want none", rep.SourceErrors)
	}
	if n := len(sink.Received()); n != 8000 {
		t.Errorf("%d outputs; want 8000", n)
	}
}

// TestWriteIsSerialInOrderAndCounted: two sinks on one stream; Write is never re-entered, the
// seqs ascend with no gap, every output is written exactly once, the failing binding's errors are counted per binding.
func TestWriteIsSerialInOrderAndCounted(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	const n = 300
	var busy atomic.Bool
	var calls, reentered atomic.Int64
	var mu sync.Mutex
	var seqs []int64
	failing := &fcFuncSink{mode: cepio.Append, write: func(_ context.Context, e cepio.OutEvent) error {
		if !busy.CompareAndSwap(false, true) {
			reentered.Add(1)
		}
		defer busy.Store(false)
		c := calls.Add(1)
		v, _ := e.Row.Int(e.Row.AttrIndex("i"))
		mu.Lock()
		seqs = append(seqs, v)
		mu.Unlock()
		if c%3 == 0 {
			return errors.New("every third write fails")
		}
		return nil
	}}
	good, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithSink("O", failing))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i := 0; i < n; i++ {
		fcSend(t, ctx, in, fcRow("a", int64(i), fcAt(float64(i))))
	}
	fcStop(t, ctx, h)
	if reentered.Load() != 0 {
		t.Errorf("Write re-entered %d times; want 0", reentered.Load())
	}
	if calls.Load() != n {
		t.Errorf("%d Write calls; want %d (each output once, no retry)", calls.Load(), n)
	}
	mu.Lock()
	for i, s := range seqs {
		if s != int64(i) {
			t.Errorf("seq %d at %d; want ascending with no gap", s, i)
			break
		}
	}
	mu.Unlock()
	if m := len(good.Received()); m != n {
		t.Errorf("the good sink has %d; want %d", m, n)
	}
	st := fcStats(t, ctx, h)
	if s := st.Sinks["O"]; len(s) != 2 || s[0].Errors != 0 || s[1].Errors != n/3 {
		t.Errorf("Sinks[O] %+v; want [{0 …} {%d …}] in WithSink order", s, n/3)
	}
}

// TestCanonicalIsTheRecordingsText: Canonical equals playback.AppendEvent over the output's schema and values.
func TestCanonicalIsTheRecordingsText(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "S"), fcRow("a", 7, fcAt(1)))
	fcStop(t, ctx, h)
	recs := sink.Received()
	if len(recs) != 1 {
		t.Fatalf("%d outputs; want 1", len(recs))
	}
	sch, err := event.NewSchema("O", []event.Attr{
		{Name: "s", Type: event.TString}, {Name: "i", Type: event.TInt}, {Name: "f", Type: event.TFloat, Optional: true},
		{Name: "o", Type: event.TObject, Optional: true}, {Name: "ts", Type: event.TTimestamp}}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	e := event.Event{StreamID: 1, Ts: fcAt(1), Values: []event.Value{
		{Kind: event.TString, Str: "a"}, {Kind: event.TInt, I: 7}, {Kind: event.TFloat, Null: true},
		{Kind: event.TObject, Null: true}, {Kind: event.TTimestamp, T: fcAt(1)}}}
	want, err := playback.AppendEvent(nil, sch, e)
	if err != nil {
		t.Fatal(err)
	}
	if string(recs[0].Canonical) != string(want) || recs[0].Stream != "O" || recs[0].Timestamp != fcAt(1) {
		t.Errorf("Canonical %q (stream %s, ts %d); want %q, O, %d", recs[0].Canonical, recs[0].Stream, recs[0].Timestamp, want, fcAt(1))
	}
}

// TestKeptCanonicalSurvivesTheNextWrite: Canonical is a fresh slice per output.
func TestKeptCanonicalSurvivesTheNextWrite(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var mu sync.Mutex
	var kept []byte
	var keptText string
	sink := &fcFuncSink{mode: cepio.Append, write: func(_ context.Context, e cepio.OutEvent) error {
		mu.Lock()
		defer mu.Unlock()
		if kept == nil {
			kept, keptText = e.Canonical, string(e.Canonical)
		}
		return nil
	}}
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, cep.WithSink("O", sink))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	fcSend(t, ctx, in, fcRow("first", 1, fcAt(1)))
	fcSend(t, ctx, in, fcRow("second-and-longer", 2, fcAt(2)))
	fcStop(t, ctx, h)
	mu.Lock()
	defer mu.Unlock()
	if string(kept) != keptText {
		t.Errorf("the kept Canonical changed to %q; want %q unchanged", kept, keptText)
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
