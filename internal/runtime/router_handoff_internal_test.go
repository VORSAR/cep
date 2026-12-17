package runtime

// The router's side of a shard's hand-off (router_handoff.go), driven in place: take called on the test goroutine with
// what a shard would hand it.

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// An output of an app that is gone (its slot nil, or the removed app's tombstone) is dropped; a live app's goes to
// each of its stream's sinks (the witness).
func TestRouterDropsAnOutputOfARemovedApp(t *testing.T) {
	t.Parallel()
	out := event.Event{StreamID: 1, Ts: fixedStartMs, Values: sourceEvent(0).Values}
	cases := map[string]struct {
		set  func(w *inPlaceRouter)
		want int
	}{
		"tombstone": {goneAppEdits["nil ingest"], 0},
		"nil slot":  {goneAppEdits["nil slot"], 0},
		"live":      {func(*inPlaceRouter) {}, 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, 1)
			c.set(w)
			w.rt.take(handoff{shard: 0, items: []outItem{{kind: oEvent, app: 0, ev: out}}})
			if len(w.rt.pending) != c.want {
				t.Fatalf("an output: %d sink sends pending; want %d", len(w.rt.pending), c.want)
			}
		})
	}
}

// The drain barrier at 4 shards: the reply waits for every shard's ack and carries the sum of their pending counts.
func TestRouterDrainBarrierWaitsForEveryShard(t *testing.T) {
	t.Parallel()
	w := buildInPlaceRouter(t, 1, 4, nil)
	rep := make(chan reply, 1)
	w.rt.ingest(item{kind: iDrain, app: 0, reply: rep})
	if w.msgs != 4 {
		t.Fatalf("the drain barrier: %d messages; want one per shard, 4", w.msgs)
	}
	tok := w.a.drainTok
	for sid := range 4 {
		if len(rep) != 0 {
			t.Fatalf("the drain answered after %d of 4 acks; want only after the last", sid)
		}
		w.rt.take(handoff{shard: sid, items: []outItem{{kind: oAck, app: 0, token: tok, pending: int64(sid + 1)}}})
	}
	select {
	case res := <-rep:
		if res.pending != 1+2+3+4 || len(res.markers) != 1 || w.a.drainRes == nil {
			t.Fatalf("the drain's reply: pending %d markers %d; want 10 and one sink marker", res.pending, len(res.markers))
		}
	default:
		t.Fatal("the drain gave no reply after the 4th ack; want one")
	}
	if _, ok := w.rt.drains[tok]; ok {
		t.Fatal("the completed barrier is still waiting; want it removed")
	}
}
