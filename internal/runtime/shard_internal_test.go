package runtime

// A shard's handling of one message (shard.go), driven in place: applyMessage called on the test goroutine on a built
// runtime's shard.

import (
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// A drain for a slot this shard freed (a remove raced the drain's last advances) is acked with nothing pending, so the
// barrier still completes.
func TestShardAcksADrainForAFreedSlot(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, 1)
	sh := w.r.shards[0]
	sh.uninstall(0)
	sh.applyMessage(message{kind: mDrain, app: 0, token: 7, admStream: -1, final: true,
		adv: []clock.WMAdvance{{StreamID: 0, Contribution: fixedStartMs, Moved: true}}})
	if len(sh.outbox) != 1 || sh.outbox[0].kind != oAck || sh.outbox[0].token != 7 || sh.outbox[0].pending != 0 {
		t.Fatalf("a drain for a freed slot: outbox %+v; want one ack of token 7, nothing pending", sh.outbox)
	}
}

// A walk for a slot this shard freed walks nothing and answers nothing; an offer in it would index the freed slot.
func TestShardSkipsAWalkForAFreedSlot(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, 1)
	sh := w.r.shards[0]
	sh.uninstall(0)
	sh.applyMessage(message{kind: mWalk, app: 0, admStream: 0, adm: fixedStartMs, ev: sourceEvent(1), offers: []offer{{rule: 0}},
		adv: []clock.WMAdvance{{StreamID: 0, Contribution: fixedStartMs, Moved: true}}})
	if len(sh.outbox) != 0 {
		t.Fatalf("a walk for a freed slot: outbox %+v; want nothing", sh.outbox)
	}
	sh.applyMessage(message{kind: mDrain, app: 0, token: 3, admStream: -1}) // the witness: the slot is still answered
	if len(sh.outbox) != 1 || sh.outbox[0].token != 3 {
		t.Fatalf("the drain after the walk: outbox %+v; want its ack", sh.outbox)
	}
}

// A walk's advances reach a rule unless it is on-arrival and the message is not final (applyMessage's !arrival || final).
func TestShardAppliesAWalksAdvancesByTheRulesKind(t *testing.T) {
	t.Parallel()
	c := fixedStartMs + 5_000
	for name, row := range map[string]struct {
		onArrival, final, want bool
	}{
		"not on-arrival":    {false, false, true},
		"on-arrival":        {true, false, false},
		"on-arrival, final": {true, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := buildInPlaceRouter(t, 1, 1, func(app *App) { app.Rules[0].OnArrival = row.onArrival })
			sh := w.r.shards[0]
			sh.applyMessage(message{kind: mWalk, app: 0, admStream: -1, final: row.final,
				adv: []clock.WMAdvance{{StreamID: 0, Contribution: c, Moved: true}}})
			if got := sh.rules[0][0].Clock() == c; got != row.want {
				t.Fatalf("the rule's clock %d after an advance to %d; want applied %v", sh.rules[0][0].Clock(), c, row.want)
			}
		})
	}
}

// A walk's admission reaches an on-arrival rule only with a stream (admStream >= 0) and a value (not MinInt64), and
// only to on-arrival rules: a rule that is not on-arrival waits for the watermark.
func TestShardAppliesAnAdmissionOnlyWithAStreamAndAValue(t *testing.T) {
	t.Parallel()
	c := fixedStartMs + 5_000
	for name, row := range map[string]struct {
		stream    int
		adm       int64
		onArrival bool
		want      bool
	}{
		"no stream":      {-1, c, true, false},
		"both":           {0, c, true, true},
		"not on-arrival": {0, c, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := buildInPlaceRouter(t, 1, 1, func(app *App) { app.Rules[0].OnArrival = row.onArrival })
			sh := w.r.shards[0]
			sh.applyMessage(message{kind: mWalk, app: 0, admStream: row.stream, adm: row.adm})
			if got := sh.rules[0][0].Clock() == c; got != row.want {
				t.Fatalf("the on-arrival rule's clock %d after admission %d of stream %d; want applied %v",
					sh.rules[0][0].Clock(), row.adm, row.stream, row.want)
			}
		})
	}
}

// rgCount is an on-arrival body whose state counts the key's events since its birth.
type rgCount struct {
	partition.TimerFree
	births *int
}

type rgState struct {
	cgState
	n int
}

func (b *rgCount) NewState(*partition.Instance) partition.OpState { *b.births++; return &rgState{} }
func (b *rgCount) OnEvent(in *partition.Instance, _ event.Event)  { in.Op.(*rgState).n++ }

// A key whose TTL purge fell due before its next event is purged first: the event starts a fresh state. Offered first,
// the event would land in the stale state and re-arm its TTL, and the purge would never fire.
func TestShardPurgesADueKeyBeforeItsNextEvent(t *testing.T) {
	t.Parallel()
	const ttl = 1_000
	births := 0
	w := buildInPlaceRouter(t, 1, 1, func(app *App) {
		app.Rules[0].KeyAttrs, app.Rules[0].TTL = [][]int{{0}}, ttl
		app.Rules[0].NewBody = func(func(event.Event)) partition.Body { return &rgCount{births: &births} }
	})
	sh := w.r.shards[0]
	walk := func(i int) {
		ev := sourceEvent(i)
		key, ok := routeKey([]int{0}, ev.Values)
		if !ok {
			t.Fatal("the fixture's key")
		}
		sh.applyMessage(message{kind: mWalk, app: 0, admStream: 0, adm: ev.Ts, ev: ev, offers: []offer{{rule: 0, key: key}}})
	}
	walk(0)
	rule := sh.rules[0][0]
	if rule.Stats().Purged != 0 || rule.Len() != 1 || births != 1 {
		t.Fatalf("the first event: purged %d, %d keys, %d births; want none purged, one key born once",
			rule.Stats().Purged, rule.Len(), births)
	}
	walk(ttl + 1) // its admission passes the key's TTL timer (due at fixedStartMs+ttl)
	if rule.Stats().Purged != 1 || births != 2 || rule.Len() != 1 {
		t.Fatalf("an event after the key's TTL: purged %d, %d births, %d keys; want the purge first, then a fresh birth",
			rule.Stats().Purged, births, rule.Len())
	}
}
