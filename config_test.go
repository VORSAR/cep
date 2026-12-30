package cep_test

// Config's fields as the engine takes them: Now is its clock, so a `time arrival` stream's events carry its stamp, and
// MaxAhead is how far past it an event may be dated.

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
)

func TestArrivalStreamIsStampedByTheFacadesClock(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	fixed := time.Date(2031, 7, 4, 12, 0, 0, 0, time.UTC)
	r := fcNew(t, cep.Config{Now: func() time.Time { return fixed }})
	var mu sync.Mutex
	var stamps []int64
	sink := &fcFuncSink{mode: cepio.Append, write: func(_ context.Context, e cepio.OutEvent) error {
		mu.Lock()
		stamps = append(stamps, e.Timestamp)
		mu.Unlock()
		return nil
	}}
	h := fcDeploy(t, ctx, r, "arrival", fcArrivalSrc, cep.WithSink("O", sink))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "R"), func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("k"), "a")
		w.SetNull(w.AttrIndex("x"))
		return nil
	})
	fcStop(t, ctx, h)
	mu.Lock()
	defer mu.Unlock()
	if len(stamps) != 1 || stamps[0] != fixed.UnixMilli() {
		t.Errorf("output stamps %v; want [%d] (Config.Now's)", stamps, fixed.UnixMilli())
	}
}

// tickWriter is a recording writer that says when the recording holds a tick.
type tickWriter struct {
	once   sync.Once
	ticked chan struct{}
}

func (w *tickWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(`"tick":`)) {
		w.once.Do(func() { close(w.ticked) })
	}
	return len(p), nil
}

// TestAnAppTicksWithTheDefaultConfig: a runtime started with no TickEvery ticks a started app, which its recording
// shows. The test waits for the first tick, which comes a second after the start.
func TestAnAppTicksWithTheDefaultConfig(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r, err := cep.New(cep.Config{})
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	defer func() {
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	w := &tickWriter{ticked: make(chan struct{})}
	_, bind := fcSink("O")
	fcStart(t, ctx, fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithRecording(w)))
	select {
	case <-w.ticked:
	case <-ctx.Done():
		t.Fatalf("no tick in the recording of an app that runs with the default configuration: %v", ctx.Err())
	}
}

// TestMaxAheadIsTheEnginesLimitOnAnEventsDate: an event dated MaxAhead past Config.Now is taken and one dated 1 ms later
// is rejected; unset, MaxAhead is one hour.
func TestMaxAheadIsTheEnginesLimitOnAnEventsDate(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		maxAhead time.Duration
		limitMs  int64
	}{"unset": {0, 3_600_000}, "five minutes": {5 * time.Minute, 300_000}, "a day": {24 * time.Hour, 86_400_000}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := fcCeiling(t)
			r := fcNew(t, cep.Config{MaxAhead: c.maxAhead})
			sink, bind := fcSink("O")
			h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
			fcStart(t, ctx, h)
			in := fcInput(t, h, "S")
			fcSend(t, ctx, in, fcRow("at the limit", 1, fcNow().UnixMilli()+c.limitMs))
			fcSend(t, ctx, in, fcRow("past it", 2, fcNow().UnixMilli()+c.limitMs+1))
			fcStop(t, ctx, h)
			if n := fcStats(t, ctx, h).Streams["S"].Rejected; n != 1 {
				t.Errorf("Rejected %d; want 1, the event dated %d ms ahead", n, c.limitMs+1)
			}
			recs := sink.Received()
			if len(recs) != 1 || recs[0].Values[0] != "at the limit" {
				t.Errorf("outputs %+v; want one, the event at the limit", recs)
			}
		})
	}
}
