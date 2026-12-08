package runtime_test

// The boundary's refusals through the public API: Send refuses a non-finite float, and Tick a time a recording
// cannot write.

import (
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestSendRefusesNonFiniteFloat: NaN and ±Inf are never values; Send refuses them in any float attribute, key or not.
func TestSendRefusesNonFiniteFloat(t *testing.T) {
	ctx := rtCeiling(t)
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 0), rtDerived("out")},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString), rtAttr("f", event.TFloat)), rtSchema(t, "out", rtAttr("what", event.TString))},
		Rules: []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec,
			NewBody: rtBodies(rtBody{rule: "R"})}},
		Sinks: []runtime.SinkBinding{{Stream: 1, Sink: func(event.Event) error { return nil }}},
	}
	r := rtStart(t, runtime.Config{Shards: 1}, app)
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		e := rtEv(0, rtAt(1), rtStr("a"), event.Value{Kind: event.TFloat, F: f})
		if err := r.Send(ctx, 0, e); err == nil || !strings.Contains(err.Error(), "NaN and infinities are never values") {
			t.Errorf("Send of the float %v: %v; want the non-finite refusal", f, err)
		}
	}
}

// TestTickRefusesATimeARecordingCannotWrite: the Go entry points refuse every value a recording cannot copy, and a tick
// is an entry point too; a time outside the years 0000-9999 is refused with an error to the caller.
func TestTickRefusesATimeARecordingCannotWrite(t *testing.T) {
	t.Parallel()
	ctx := rtCeiling(t)
	r := rtStart(t, runtime.Config{Shards: 1}, twApp(t, 0, func(event.Event) error { return nil }))
	for _, at := range []int64{253402300800000, -62167219200001} {
		if err := r.Tick(ctx, at); err == nil {
			t.Errorf("Tick(%d) accepted; want an error", at)
		}
	}
	if err := r.Tick(ctx, rtAt(5)); err != nil {
		t.Errorf("Tick at an ordinary time: %v", err)
	}
}
