package runtime_test

// Close seen from outside (shutdown.go): what a held flusher delivers after Close, and Close during traffic.

import (
	"errors"
	"fmt"
	goruntime "runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
)

// Once Close has stopped the runtime, each flusher finishes its current Sink call and drops the outputs queued behind
// it. Each of 12 tries holds a sink in its first call with the rest of its outputs queued, runs Close under an expired
// context, releases the hold and closes again: the held sink must have been called exactly once. The flusher checks
// for the stop again after taking an item, so a select that picks its queue over the stop signal still delivers
// nothing after stop.
func TestCloseStopsAHeldFlusherFromDeliveringQueuedOutputs(t *testing.T) {
	const tries = 12
	extra := 0
	for try := 0; try < tries; try++ {
		ctx := rtCeiling(t)
		hold := newRTHold()
		hold.arm()
		var held atomic.Int64
		var free atomic.Int64
		freeAll := make(chan struct{})
		const n = 20 // n events release n-1 outputs
		r, err := runtime.Start(runtime.Config{Shards: 1, SinkQueue: 64, Now: rtNow}, []runtime.App{keyedEchoApp(t, 0, 1,
			func(event.Event) error { held.Add(1); hold.at(); return nil },
			func(event.Event) error {
				if free.Add(1) == n-1 {
					close(freeAll)
				}
				return nil
			})})
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < n; i++ {
			rtSend(t, ctx, r, 0, rtEv(0, rtAt(float64(i)), rtStr("a")))
		}
		rtWait(t, ctx, hold.entered, "the held sink's first call")
		rtWait(t, ctx, freeAll, "the free sink receiving every output (so the held sink's queue holds the rest)")
		expired, cancel := expiredCtx()
		if err := r.Close(expired); err == nil {
			t.Fatalf("try %d: Close with a held sink and an expired context: nil, want the context's error", try)
		}
		cancel()
		hold.free()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("try %d: second Close: %v", try, err)
		}
		if got := held.Load(); got != 1 {
			extra += int(got - 1)
		}
	}
	if extra != 0 {
		t.Fatalf("over %d tries, the held sink was called %d more times after Close had stopped the runtime; want none: the flusher finishes its current call and drops the rest", tries, extra)
	}
}

// Close during traffic: a Send racing it is refused, Close twice is nil, every entry point of either app is then
// ErrClosed, and no goroutine is left. The runtime has 4 shards and a ticker, two Send loops and a Drain race Close,
// 20 times: the state a Close leaves after it raced traffic is checked, beside the quiet runtime's
// (TestEveryEntryPointOfAClosedRuntimeIsErrClosed).
func TestCloseDuringTrafficReturnsNilAndLeaksNoGoroutine(t *testing.T) {
	ctx := rtCeiling(t)
	base := goruntime.NumGoroutine()
	for try := 0; try < 20; try++ {
		r, err := runtime.Start(runtime.Config{Shards: 4, Mailbox: 1, Intake: 1, SinkQueue: 1, TickEvery: time.Millisecond, Now: rtNow},
			[]runtime.App{keyedEchoApp(t, 0, 1, func(event.Event) error { return nil }), keyedEchoApp(t, 0, 1, func(event.Event) error { return nil })})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for a := 0; a < 2; a++ {
			wg.Add(1)
			go func(a int) {
				defer wg.Done()
				for i := 0; ; i++ {
					if err := r.Send(ctx, runtime.AppID(a), rtEv(0, rtAt(float64(i)), rtStr(fmt.Sprint(i%7)))); err != nil {
						// Close drains and removes each app before it stops, so a Send during Close
						// sees ErrDrained, then ErrRemoved, for either app before ErrClosed.
						if !errors.Is(err, runtime.ErrClosed) && !errors.Is(err, runtime.ErrDrained) && !errors.Is(err, runtime.ErrRemoved) {
							t.Errorf("Send during Close: %v, want ErrClosed, ErrDrained or ErrRemoved", err)
						}
						if errors.Is(err, runtime.ErrDrained) || errors.Is(err, runtime.ErrRemoved) {
							continue // drained or removed by Close: keep calling until Close
						}
						return
					}
				}
			}(a)
		}
		go func() { _, _ = r.Drain(ctx, 1) }()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("Close during traffic: %v", err)
		}
		wg.Wait()
		if err := r.Close(ctx); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		for a := range 2 {
			if err := checkEveryEntryPointErrClosed(ctx, r, runtime.AppID(a)); err != nil {
				t.Fatalf("try %d, app %d, closed during traffic:\n%v", try, a, err)
			}
		}
	}
	awaitGoroutinesAtMost(t, base+2, "after 20 runtimes closed during traffic") // +2: a Drain goroutine may still be returning
}
