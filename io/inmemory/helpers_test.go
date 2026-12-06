package inmemory_test

// The helpers the inmemory tests share: a forwarding program deployed through the facade only (the import law: cep
// and io, never internal/*).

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
