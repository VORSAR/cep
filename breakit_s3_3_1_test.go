package cep_test

// The facade under hostile inputs and interleavings: the binding, the boundary at Deploy, the order of the starting
// table rows, the lifecycle under interleavings, and the second Close.

import (
	"errors"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
)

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
