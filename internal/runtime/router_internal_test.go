package runtime

// The router's broadcast (router.go), driven in place through each of its callers.

import (
	"math"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
)

// broadcast's messages carry no admission (admStream -1), so applyMessage applies none: a zero admStream would be stream
// 0's admission at 0 (a message's adm is 0 unless set), which the on-arrival rule's clock would take. Reached only
// through broadcast's callers, never called directly (so broadcast's signature is free to change): ingest's iTick
// (tickApp) and iDrain (drainApp) here, and Sync.End in TestSyncEndBroadcastsAWalkWithNoAdmission, at 4 shards, each
// message processed in place by its shard. Both the messages'
// field and its effect on every shard's rule are checked, and the effect alone catches a zero admission in each
// subtest: no event is admitted, so the rule's clock stays MinInt64 unless an admission lands. The tick's one
// advance (stream 0 quiet 60 s past IdleAfter 1 s: its floor, start fixedStartMs plus the 60 000 ms elapsed, delay 0) is a
// walk's, which an on-arrival rule does not take; the drain has no advance (nothing admitted: clock's Drain). A drain
// after an admitted event would hide the zero admission behind its final advance (one past that event's time).
func TestBroadcastCarriesNoAdmission(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		it    item
		kind  msgKind
		adv   []clock.WMAdvance
		final bool
	}{
		"tick": {item{kind: iTick, now: fixedStartMs + 60_000}, mWalk,
			[]clock.WMAdvance{{StreamID: 0, Contribution: fixedStartMs + 60_000, Moved: true}}, false},
		"drain": {item{kind: iDrain, app: 0, reply: make(chan reply, 1)}, mDrain, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := buildInPlaceRouter(t, 1, 4, func(app *App) { app.Streams[0].IdleAfter = 1_000 })
			var got []int // the shards delivered to, in order
			w.rt.deliver = func(sid int, m message) {
				got = append(got, sid)
				if m.admStream != -1 || m.kind != c.kind || m.app != 0 || m.final != c.final ||
					!slices.Equal(m.adv, c.adv) {
					t.Errorf("a %s's message to shard %d: %+v; want kind %d of app 0, final %v, advances %v and "+
						"admStream -1", name, sid, m, c.kind, c.final, c.adv)
				}
				w.r.shards[sid].applyMessage(m)
			}
			w.rt.ingest(c.it)
			if !slices.Equal(got, []int{0, 1, 2, 3}) { // the witness: the caller broadcast once to every shard
				t.Fatalf("a %s at 4 shards delivered to shards %v; want 0, 1, 2, 3", name, got)
			}
			for sid, sh := range w.r.shards {
				if clk := sh.rules[0][0].Clock(); clk != math.MinInt64 {
					t.Errorf("a %s: shard %d's on-arrival rule's clock %d; want MinInt64, no admission taken", name,
						sid, clk)
				}
			}
		})
	}
}

// Sync.End, replay's final walk, is broadcast's third caller: its one shard's message carries no admission either
// (admStream -1). The final walk itself reaches the on-arrival rule, so its clock is at the end
// whatever the admission was, and only the message's field shows a missing admission.
func TestSyncEndBroadcastsAWalkWithNoAdmission(t *testing.T) {
	t.Parallel()
	w := buildInPlaceRouter(t, 1, 1, nil)
	s, err := NewSync(w.a.app, fixedStartMs, false, func(event.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	var adm []int
	deliver := s.rt.deliver
	s.rt.deliver = func(sid int, m message) { adm = append(adm, m.admStream); deliver(sid, m) }
	if adv := s.End(); len(adv) == 0 {
		t.Fatal("End advanced nothing: no walk to check")
	}
	if !slices.Equal(adm, []int{-1}) {
		t.Errorf("End's messages' admStream %v; want [-1]", adm)
	}
}
