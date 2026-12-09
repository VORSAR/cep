package runtime

// The hot path's performance nets: the path benchmarks gate/bench/compare.py runs in a test binary built before a
// change and one built after, and routeKey's leaf benchmark. Their names and their worlds stay fixed: compare.py
// matches the two binaries' benchmarks by name, so a renamed benchmark or a changed world leaves nothing to compare.
// Each reaches only its own path. Prefix: hp.
//
// The world: stream s (k string, ts timestamp, event time) and passThroughApp's derived stream out; one on-arrival rule keyed
// by k (KeyAttrs [[0]], TTL 60 s) whose body emits nothing (emitting: one output per event, to out's one sink); five
// resident keys (ka to ke, in turn); 2,000 warm events through the benchmark's own entry point; b.N events prebuilt
// before the timer starts, ts ascending in 1 ms steps; a Stats cut after the loop, inside the timed region, so every
// event has been through the router and its shard. The counters the cut returns are checked once the timer stops: an
// event that took a side path (late, a key error, a reject where none is meant) fails the benchmark.
//
// The path loops run for b.N, not b.Loop: the events are prebuilt for b.N before the timer starts, and the Stats cut
// after the loop must be timed, which b.Loop's timer (stopped when it returns false) would leave out.

import (
	"testing"

	"github.com/vorsar/cep/internal/partition"
)

// BenchmarkSendPath is Send's path: the Go boundary's checks, the intake, ingest, route, the shard's process and,
// emitting, take and the sink's queue.
func BenchmarkSendPath(b *testing.B) {
	for _, c := range []struct {
		name               string
		shards             int
		recorded, emitting bool
	}{
		{"shards=1", 1, false, false},
		{"shards=4", 4, false, false},
		{"shards=1/recorded", 1, true, false},
		{"emitting", 1, false, true},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			w := hpStart(b, c.shards, c.recorded, c.emitting)
			ctx := ceilingCtx(b)
			for _, e := range hpEvents(0, hpWarm) {
				if err := w.r.Send(ctx, 0, e); err != nil {
					b.Fatalf("warm Send: %v", err)
				}
			}
			evs := hpEvents(hpWarm, b.N)
			b.ResetTimer()
			for i := range b.N {
				if err := w.r.Send(ctx, 0, evs[i]); err != nil {
					b.Fatalf("Send: %v", err)
				}
			}
			emitted := int64(-1)
			if c.emitting {
				emitted = int64(hpWarm + b.N)
			}
			w.assertRejectedAndEmitted(b, 0, emitted)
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
			b.ResetTimer()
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
