package inmemory_test

// The helpers the inmemory tests share: a forwarding program deployed through the facade only (the import law: cep
// and io, never internal/*). The fc* helpers deploy the five-attribute program fcFwdSrc and send its rows, as the
// root package's facade tests do.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

const forwardProgram = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, ts timestamp);

rule Fwd
  intent 'Forward every row.'
  from S
  select k
  insert into O;
`

// errEmit is the error a refusing emitter returns.
var errEmit = errors.New("emit refused")

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()

func testCtx(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func keyRow(k string, i int) func(cepio.RowWriter) error {
	return func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("k"), k)
		w.SetTimestamp(w.AttrIndex("ts"), t0+int64(i)*1000)
		return nil
	}
}

// deployForward deploys forwardProgram with src bound to S and a fresh sink on O, started; the runtime closes at the test's end.
func deployForward(t testing.TB, ctx context.Context, src *inmemory.Source) (*cep.AppHandle, *inmemory.Sink) {
	t.Helper()
	r, err := cep.New(cep.Config{Now: func() time.Time { return time.UnixMilli(t0).UTC() }})
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := r.Close(cctx); err != nil {
			t.Errorf("Close at cleanup: %v", err)
		}
	})
	sink := &inmemory.Sink{}
	h, err := r.Deploy(ctx, "im", forwardProgram, cep.WithSource("S", src), cep.WithSink("O", sink))
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	if err := h.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return h, sink
}

const fcCeilingDur = 60 * time.Second

// fcT0 is 2026-01-01T00:00:00Z in ms.
var fcT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()

func fcAt(s float64) int64 { return fcT0 + int64(s*1000) }

// fcNow is the injected wall clock: a fixed instant.
func fcNow() time.Time { return time.UnixMilli(fcT0).UTC() }

// fcCeiling is the test's deadline context (testing.md rule 4).
func fcCeiling(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), fcCeilingDur)
	t.Cleanup(cancel)
	return ctx
}

// fcNew starts a runtime (Now injected when nil) and closes it at the test's end.
func fcNew(t testing.TB, cfg cep.Config) *cep.Runtime {
	t.Helper()
	if cfg.Now == nil {
		cfg.Now = fcNow
	}
	r, err := cep.New(cfg)
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), fcCeilingDur)
		defer cancel()
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close at cleanup: %v (state: every app stopped and removed)", err)
		}
	})
	return r
}

// fcDeploy deploys src, failing the test on an error.
func fcDeploy(t testing.TB, ctx context.Context, r *cep.Runtime, name, src string, opts ...cep.DeployOption) *cep.AppHandle {
	t.Helper()
	h, err := r.Deploy(ctx, name, src, opts...)
	if err != nil {
		t.Fatalf("Deploy(%s): %v", name, err)
	}
	return h
}

// fcStart starts h, failing the test on an error.
func fcStart(t testing.TB, ctx context.Context, h *cep.AppHandle) {
	t.Helper()
	if err := h.Start(ctx); err != nil {
		t.Fatalf("Start(%s): %v", h.Name(), err)
	}
}

// fcStop stops h, failing the test on an error.
func fcStop(t testing.TB, ctx context.Context, h *cep.AppHandle) cep.StopReport {
	t.Helper()
	rep, err := h.Stop(ctx)
	if err != nil {
		t.Fatalf("Stop(%s): %v (state: the drain barrier completing)", h.Name(), err)
	}
	return rep
}

// fcInput is h's input for stream, failing the test on an error.
func fcInput(t testing.TB, h *cep.AppHandle, stream string) *cep.StreamInput {
	t.Helper()
	in, err := h.Input(stream)
	if err != nil {
		t.Fatalf("Input(%s): %v", stream, err)
	}
	return in
}

// fcSend sends one row, failing the test on an error.
func fcSend(t testing.TB, ctx context.Context, in *cep.StreamInput, fill func(cepio.RowWriter) error) {
	t.Helper()
	if err := in.SendRow(ctx, "", fill); err != nil {
		t.Fatalf("SendRow: %v", err)
	}
}

// fcFwdSrc: S (s string, i int, f float optional, o object optional, t timestamp), event-time on t; Fwd forwards
// every row to O. The boundary tests' program.
const fcFwdSrc = `language cep/0.1;

stream S (s string, i int, f float optional, o object optional, t timestamp)
  time t watermark bounded 1 min;

stream O (s string, i int, f float optional, o object optional, ts timestamp);

rule Fwd
  intent 'Forward every row.'
  from S
  select s, i, f, o
  insert into O;
`

// fcRow fills S's five attributes (f and o null when the flags say so).
func fcRow(s string, i int64, ts int64) func(cepio.RowWriter) error {
	return func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("s"), s)
		w.SetInt(w.AttrIndex("i"), i)
		w.SetNull(w.AttrIndex("f"))
		w.SetNull(w.AttrIndex("o"))
		w.SetTimestamp(w.AttrIndex("t"), ts)
		return nil
	}
}

// fcSink is an inmemory sink bound to stream.
func fcSink(stream string) (*inmemory.Sink, cep.DeployOption) {
	s := &inmemory.Sink{}
	return s, cep.WithSink(stream, s)
}
