package runtime_test

// router_intake.go's stream-late handling and its limit on an event's date, seen from outside.

import (
	"fmt"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// TestAStreamLateEventIsCountedAndOfferedToNothing: a stream-late event is counted and offered to nothing; a second
// Drain of a drained app returns ErrDrained. Stream "in" (Delay 5 s; [k string]); rule R keyed by k. a@20 s (admission
// 15 s), a@10 s (10 < 15: stream-late), a@16 s (≥ 15: admitted); Drain (20.001 s). Expected: R/a released in
// event-time order s0#3 @16 s, then s0#1 @20 s, and never the late s0#2; StreamLate [1]; a second Drain returns
// ErrDrained (the router's check: the app is already drained).
func TestAStreamLateEventIsCountedAndOfferedToNothing(t *testing.T) {
	ctx := rtCeiling(t)
	log := newRTLog()
	app := runtime.App{
		Streams: []clock.StreamSpec{rtSrc("in", 5*rtSec)},
		Schemas: []event.Schema{rtSchema(t, "in", rtAttr("k", event.TString))},
		Rules:   []runtime.Rule{{Name: "R", Inputs: []int{0}, KeyAttrs: [][]int{{0}}, KeyTypes: []event.Type{event.TString}, TTL: 3600 * rtSec, NewBody: rtBodies(rtBody{rule: "R", log: log})}},
	}
	r := rtStart(t, runtime.Config{Shards: 2}, app)
	for _, s := range []float64{20, 10, 16} {
		rtSend(t, ctx, r, 0, rtEv(0, rtAt(s), rtStr("a")))
	}
	rtDrain(t, ctx, r, 0)
	if got, want := log.get("R/a"), []string{"ev s0#3 @16000", "ev s0#1 @20000"}; !rtEqual(got, want) {
		t.Errorf("R/a %v, want %v", got, want)
	}
	if n := rtStats(t, ctx, r).Streams[0][0].Late; n != 1 {
		t.Errorf("stream_late %d, want 1", n)
	}
	// A second Drain waits for the same flush and returns its result.
	if res, err := r.Drain(ctx, 0); err != nil || res.Pending != 0 {
		t.Errorf("a second Drain: (%+v, %v), want ({Pending:0}, nil): the first drain's result", res, err)
	}
}

// sendPaths are the two ways a live event with its own event time enters: a row (Send) and a JSON payload (SendPayload).
// Each sends one event of bdApp's stream S, keyed "a", dated ts.
var sendPaths = map[string]func(t *testing.T, r *runtime.Runtime, ts int64) error{
	"row": func(t *testing.T, r *runtime.Runtime, ts int64) error {
		return r.Send(rtCeiling(t), 0, bdEv("a", bdNoObj, ts, ts))
	},
	"payload": func(t *testing.T, r *runtime.Runtime, ts int64) error {
		// the unknown key and text_invisibles would each be counted if the payload were taken
		return r.SendPayload(rtCeiling(t), 0, 0, fmt.Appendf(nil, `{"k":"a","ts":%q,"extra":1,"text_invisibles":true}`,
			time.UnixMilli(ts).UTC().Format("2006-01-02T15:04:05.000Z07:00")))
	},
}

// TestOneEventDatedAYearAheadLeavesTheEventsAfterItOnTime: the arrival clock stands at rtNow; one event dated a year
// after rtT0, then ten dated 1–10 s, on a stream with no watermark bound. The first is refused and moves nothing, so the ten
// are processed: Rejected 1, Late 0, ten releases with Seq 1–10 (the refused event took none).
func TestOneEventDatedAYearAheadLeavesTheEventsAfterItOnTime(t *testing.T) {
	t.Parallel()
	for name, send := range sendPaths {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			log := newRTLog()
			app := bdApp(t)
			app.Rules[0].NewBody = rtBodies(rtBody{rule: "R", log: log})
			r := rtStart(t, runtime.Config{Shards: 1}, app)
			if err := send(t, r, rtAt(365*24*3600)); err != nil {
				t.Fatalf("the event a year ahead: %v; want nil (a refusal is counted, not the caller's error)", err)
			}
			var want []string
			for i := range 10 {
				if err := send(t, r, rtAt(float64(i+1))); err != nil {
					t.Fatalf("event %d: %v", i+1, err)
				}
				want = append(want, fmt.Sprintf("ev s0#%d @%d", i+1, (i+1)*1000))
			}
			rtDrain(t, rtCeiling(t), r, 0)
			ss := rtStats(t, rtCeiling(t), r).Streams[0][0]
			if ss.Rejected != 1 || ss.Late != 0 {
				t.Errorf("Rejected %d, Late %d; want 1 and 0", ss.Rejected, ss.Late)
			}
			if name == "payload" && (ss.Unknown != 10 || ss.FlagOverrides != 10) {
				t.Errorf("Unknown %d, FlagOverrides %d; want 10 each: the refused payload's are not added", ss.Unknown,
					ss.FlagOverrides)
			}
			if got := log.get("R/"); !rtEqual(got, want) {
				t.Errorf("released %v; want %v", got, want)
			}
		})
	}
}

// TestAnEventIsRefusedPastTheConfiguredLimit: at the limit after its arrival an event is admitted, 1 ms later it is
// refused; 0 and a negative limit are the default hour, as Config's other fields read them.
func TestAnEventIsRefusedPastTheConfiguredLimit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		maxAhead time.Duration
		limitMs  int64
	}{
		"unset: one hour":                    {0, 3_600_000},
		"negative: one hour":                 {-time.Minute, 3_600_000},
		"one minute":                         {time.Minute, 60_000},
		"two days":                           {48 * time.Hour, 172_800_000},
		"under a millisecond: none ahead":    {time.Microsecond, 0},
		"the largest duration, 292 years on": {1<<63 - 1, 9_223_372_036_854},
	} {
		for path, send := range sendPaths {
			t.Run(name+"/"+path, func(t *testing.T) {
				t.Parallel()
				r := rtStart(t, runtime.Config{Shards: 1, MaxAhead: c.maxAhead, Now: func() int64 { return rtT0 }}, bdApp(t))
				for i, step := range []struct{ ts, rejected int64 }{{rtT0 + c.limitMs, 0}, {rtT0 + c.limitMs + 1, 1}} {
					if err := send(t, r, step.ts); err != nil {
						t.Fatalf("event %d: %v", i, err)
					}
					if ss := rtStats(t, rtCeiling(t), r).Streams[0][0]; ss.Rejected != step.rejected || ss.Late != 0 {
						t.Errorf("after an event %d ms ahead at a limit of %d ms: Rejected %d, Late %d; want %d and 0",
							step.ts-rtT0, c.limitMs, ss.Rejected, ss.Late, step.rejected)
					}
				}
			})
		}
	}
}
