package cep_test

// A stream's input (input.go): SendRow with an expired context sends nothing, and each row's values are the engine's
// own once SendRow returns.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/vorsar/cep"
)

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
