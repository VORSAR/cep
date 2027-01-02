package runtime

// The hot path's performance nets: the path benchmarks gate/bench/compare.py runs in a test binary built before a
// change and one built after, and routeKey's leaf benchmark. Their names and their worlds stay fixed: compare.py
// matches the two binaries' benchmarks by name, so a renamed benchmark or a changed world leaves nothing to compare.
// Each reaches only its own path. Prefix: hp.
//
// The world: stream s (k string, ts timestamp, event time) and passThroughApp's derived stream out; one on-arrival rule keyed
// by k (KeyAttrs [[0]], TTL 60 s) whose body emits nothing (emitting: one output per event, to out's one sink); five
// resident keys (ka to ke, in turn); 2,000 warm events through the benchmark's own entry point; b.N events prebuilt
// before the timer starts, ts ascending in 1 ms steps; a Stats cut before the timer starts, so that the warm events'
// work is over, and one after the loop, inside the timed region, so that every event has been through the router and
// its shard. What the cut returns is checked once the timer stops: an event that took a side path (late, a key error,
// a reject where none is meant) fails the benchmark, and so does one that never reached the rule.
//
// Where a benchmark's world differs, its own comment says how: senders side by side hand in events of one date, batch
// ends stand in for events, the intake holds one item, a ticker runs.
//
// The path loops run for b.N, not b.Loop: the events are prebuilt for b.N before the timer starts, and the Stats cut
// after the loop must be timed, which b.Loop's timer (stopped when it returns false) would leave out.

import (
	"fmt"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/partition"
)

// BenchmarkSendPath is Send's path: the Go boundary's checks, the intake, ingest, route, the shard's process and,
// emitting, take and the sink's queue. ticking: the runtime's own ticker hands in a tick every hpTickEvery beside the
// sender; the ticks move no clock, as stream s has no idle time.
func BenchmarkSendPath(b *testing.B) {
	for _, c := range []struct {
		name               string
		shards             int
		recorded, emitting bool
		tickEvery          time.Duration
	}{
		{"shards=1", 1, false, false, 0},
		{"shards=4", 4, false, false, 0},
		{"shards=1/recorded", 1, true, false, 0},
		{"shards=1/ticking", 1, false, false, hpTickEvery},
		{"emitting", 1, false, true, 0},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			w := hpStartWith(b, Config{Shards: c.shards, TickEvery: c.tickEvery}, c.recorded, c.emitting)
			reads := hpSendAll(b, w)
			emitted := int64(-1)
			if c.emitting {
				emitted = int64(hpWarm + b.N)
			}
			w.assertRejectedAndEmitted(b, 0, emitted)
			if c.tickEvery > 0 {
				reportTicks(b, reads)
			}
		})
	}
}

// hpWarmUp sends the world's warm events.
func hpWarmUp(b *testing.B, w *hpWorld) {
	b.Helper()
	ctx := ceilingCtx(b)
	for _, e := range hpEvents(0, hpWarm) {
		if err := w.r.Send(ctx, 0, e); err != nil {
			b.Fatalf("warm Send: %v", err)
		}
	}
	w.events += hpWarm
}

// hpSendAll warms w and sends b.N events in turn from one goroutine; the timer runs from the first of them on. It
// returns how often the world's clock, if it counts, was read while it sent them.
func hpSendAll(b *testing.B, w *hpWorld) int64 {
	b.Helper()
	hpWarmUp(b, w)
	ctx, evs := ceilingCtx(b), hpEvents(hpWarm, b.N)
	w.events += int64(b.N)
	w.startTimer(b)
	for i := range b.N {
		if err := w.r.Send(ctx, 0, evs[i]); err != nil {
			b.Fatalf("Send: %v", err)
		}
	}
	return w.clockReads.Load()
}

// BenchmarkSendPathWaitingForRoom is Send's path with an intake of one item, where some of the sends, about every third
// with one sender, find the intake full and park until the router has taken an item. The others do not wait: one goes
// straight to the router, which waits by then, and the next fills the intake. The scheduler decides the share, so the
// figure is of this mixture, and what a change adds to the wait alone cannot be worked out from it.
func BenchmarkSendPathWaitingForRoom(b *testing.B) {
	b.ReportAllocs()
	w := hpStartWith(b, Config{Shards: 1, Intake: 1}, false, false)
	hpSendAll(b, w)
	w.assertRejectedAndEmitted(b, 0, -1)
}

// BenchmarkSendPathParallel is Send's path with a sender on every CPU, all of them on stream s of one app. Their events
// carry one date, one event per resident key, sent over and over: side by side they reach the intake in any order, so
// of two dates the older could come second and be late, and the scheduler would decide how many events move the clock,
// each of which costs every shard a message. With one date the first event moves the clock and no other does, so every
// run does the same work and allocates the same.
func BenchmarkSendPathParallel(b *testing.B) {
	for _, shards := range []int{1, 4} {
		b.Run(fmt.Sprintf("shards=%d", shards), func(b *testing.B) {
			b.ReportAllocs()
			w := hpStart(b, shards, false, false)
			hpWarmUp(b, w)
			ctx, evs := ceilingCtx(b), hpEventsOfOneDate()
			w.events += int64(b.N)
			w.startTimer(b)
			b.RunParallel(func(pb *testing.PB) {
				for i := 0; pb.Next(); i++ {
					if err := w.r.Send(ctx, 0, evs[i%len(evs)]); err != nil {
						b.Errorf("Send: %v", err)
						return
					}
				}
			})
			w.assertRejectedAndEmitted(b, 0, -1)
		})
	}
}

// BenchmarkSendPayloadPath is SendPayload's path: the length, the decoder, the cleaned length and the depth, then
// Send's from the intake on (plain, recorded: the payload kept as the record's), or the reject item's (rejected).
func BenchmarkSendPayloadPath(b *testing.B) {
	for _, c := range []struct {
		name               string
		recorded, rejected bool
	}{
		{"plain", false, false},
		{"recorded", true, false},
		{"rejected", false, true},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			w := hpStart(b, 1, c.recorded, false)
			ctx := ceilingCtx(b)
			for _, p := range hpPayloads(0, hpWarm, false) {
				if err := w.r.SendPayload(ctx, 0, 0, p); err != nil {
					b.Fatalf("warm SendPayload: %v", err)
				}
			}
			ps := hpPayloads(hpWarm, b.N, c.rejected)
			w.events = int64(hpWarm + b.N)
			w.startTimer(b)
			for i := range b.N {
				if err := w.r.SendPayload(ctx, 0, 0, ps[i]); err != nil {
					b.Fatalf("SendPayload: %v", err)
				}
			}
			rejected := int64(0)
			if c.rejected {
				rejected = int64(b.N)
			}
			w.assertRejectedAndEmitted(b, rejected, -1)
		})
	}
}

// BenchmarkSendPayloadPathParallel is SendPayload's path with a sender on every CPU, on payloads of one date as
// BenchmarkSendPathParallel's events are.
func BenchmarkSendPayloadPathParallel(b *testing.B) {
	for _, shards := range []int{1, 4} {
		b.Run(fmt.Sprintf("shards=%d", shards), func(b *testing.B) {
			b.ReportAllocs()
			w := hpStart(b, shards, false, false)
			ctx := ceilingCtx(b)
			for _, p := range hpPayloads(0, hpWarm, false) {
				if err := w.r.SendPayload(ctx, 0, 0, p); err != nil {
					b.Fatalf("warm SendPayload: %v", err)
				}
			}
			ps := hpPayloadsOfOneDate()
			w.events = int64(hpWarm + b.N)
			w.startTimer(b)
			b.RunParallel(func(pb *testing.PB) {
				for i := 0; pb.Next(); i++ {
					if err := w.r.SendPayload(ctx, 0, 0, ps[i%len(ps)]); err != nil {
						b.Errorf("SendPayload: %v", err)
						return
					}
				}
			})
			w.assertRejectedAndEmitted(b, 0, -1)
		})
	}
}

// BenchmarkBatchEndPath is BatchEnd's path: the boundary's checks of the stream and the id, the intake, and the
// router's count of the batch end. It ends at the router: a batch end reaches no shard.
func BenchmarkBatchEndPath(b *testing.B) {
	b.ReportAllocs()
	w := hpStart(b, 1, false, false)
	ctx := ceilingCtx(b)
	for _, id := range hpBatchIDs(0, hpWarm) {
		if err := w.r.BatchEnd(ctx, 0, 0, id); err != nil {
			b.Fatalf("warm BatchEnd: %v", err)
		}
	}
	ids := hpBatchIDs(hpWarm, b.N)
	w.batches = int64(hpWarm + b.N)
	w.startTimer(b)
	for i := range b.N {
		if err := w.r.BatchEnd(ctx, 0, 0, ids[i]); err != nil {
			b.Fatalf("BatchEnd: %v", err)
		}
	}
	w.assertRejectedAndEmitted(b, 0, -1)
}

// BenchmarkRouteKey is routeKey alone, by its cases.
func BenchmarkRouteKey(b *testing.B) {
	values := hpKeyValues()
	for _, c := range hpKeyCases() {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			var (
				key partition.Key
				ok  bool
			)
			for b.Loop() {
				key, ok = routeKey(c.attrs, values)
			}
			if !ok || key.NumParts() != max(1, len(c.attrs)) {
				b.Fatalf("routeKey(%v) = %+v, %v; want a key of %d parts", c.attrs, key, ok, max(1, len(c.attrs)))
			}
		})
	}
}
