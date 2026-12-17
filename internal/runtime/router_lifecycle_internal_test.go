package runtime

// The router's lifecycle items (router_lifecycle.go), driven in place: the add with its install acks and rollback, the
// activation and the drain.

import (
	"errors"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// An add whose every shard fails keeps the first shard error it received, and its rollback replies with that one.
func TestARolledBackAddRepliesWithTheFirstShardsError(t *testing.T) {
	t.Parallel()
	w := buildInPlaceRouter(t, 1, 2, nil)
	first, second := errors.New("the first shard's error"), errors.New("the second shard's error")
	wt := &installWait{app: w.a, reply: make(chan reply, 1)}
	w.rt.installAck(wt, outItem{err: first})
	w.rt.installAck(wt, outItem{err: second})
	rb, ok := w.rt.installs[w.rt.token]
	if !ok || !rb.rollback {
		t.Fatalf("no rollback queued after two failed acks: %+v", rb)
	}
	if !errors.Is(rb.err, first) {
		t.Fatalf("the rollback's error: %v; want the first ack's", rb.err)
	}
	w.rt.installAck(rb, outItem{token: w.rt.token})
	w.rt.installAck(rb, outItem{token: w.rt.token})
	select {
	case rep := <-wt.reply:
		if !errors.Is(rep.err, first) {
			t.Errorf("the add's reply error: %v; want the first ack's", rep.err)
		}
	default:
		t.Fatal("the rollback did not reply after its two acks")
	}
}

func TestRouterActivateAnswersByTheAppsState(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		set  func(w *inPlaceRouter)
		want error
	}{
		"nil slot":   {goneAppEdits["nil slot"], ErrRemoved},
		"nil ingest": {goneAppEdits["nil ingest"], ErrRemoved},
		"removing":   {func(w *inPlaceRouter) { w.a.activated = false; w.a.removing = true }, ErrRemoved},
		"activated":  {func(*inPlaceRouter) {}, ErrStarted},
		"inactive":   {func(w *inPlaceRouter) { w.a.activated = false }, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, 1)
			c.set(w)
			if rep := w.req(t, item{kind: iActivate, app: 0}); !errors.Is(rep.err, c.want) || (c.want == nil) != (rep.err == nil) {
				t.Fatalf("iActivate: %v; want %v", rep.err, c.want)
			}
			if c.want == nil && (!w.a.activated || !w.a.started.Load()) {
				t.Fatal("an accepted iActivate left the app unactivated; want activated and started")
			}
		})
	}
}

// A drained app's Activate is ErrDrained, whether it was activated before its drain or never (the drained check comes
// before the activated one).
func TestRouterRefusesToActivateADrainedApp(t *testing.T) {
	t.Parallel()
	for name, activated := range map[string]bool{"activated": true, "never activated": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newInPlaceRouter(t, 1)
			w.a.activated, w.a.drained = activated, true
			w.a.started.Store(activated) // build starts every app it builds
			if rep := w.req(t, item{kind: iActivate, app: 0}); !errors.Is(rep.err, ErrDrained) {
				t.Fatalf("iActivate of a drained app: %v; want ErrDrained", rep.err)
			}
			if w.a.activated != activated || w.a.started.Load() != activated {
				t.Fatal("a refused iActivate changed the app; want it left as it was")
			}
		})
	}
}

// An add completes on the last shard's install ack: the router answers with the new id and makes the app reachable;
// an earlier ack only counts. Driven in place, so a misrouted ack fails here, on the test goroutine.
func TestRouterCompletesAnAddOnItsInstallAck(t *testing.T) {
	t.Parallel()
	w := buildInPlaceRouter(t, 1, 2, nil)
	app := passThroughApp(t, func(event.Event) error { return nil })
	rep := make(chan reply, 2)
	w.rt.ingest(item{kind: iAdd, add: &app, reply: rep})
	tok := w.rt.token
	if w.rt.installs[tok] == nil || len(w.rt.pending) != 2 {
		t.Fatalf("an add: install wait %v, %d sends pending; want a wait under token %d and one mAdd per shard",
			w.rt.installs[tok], len(w.rt.pending), tok)
	}
	added := w.r.appList()[1]
	w.rt.take(handoff{shard: 0, items: []outItem{{kind: oAck, app: 1, token: tok}}})
	if len(rep) != 0 || len(added.byStream[0]) != 0 {
		t.Fatalf("after 1 of 2 install acks: %d replies, %d routes; want none yet", len(rep), len(added.byStream[0]))
	}
	w.rt.take(handoff{shard: 1, items: []outItem{{kind: oAck, app: 1, token: tok}}})
	if n := len(rep); n != 1 {
		t.Fatalf("after the last install ack: %d replies; want exactly one", n)
	}
	if res := <-rep; res.err != nil || res.id != 1 || len(added.byStream[0]) != 1 || w.rt.installs[tok] != nil {
		t.Fatalf("the add's reply %+v, %d routes; want id 1, the app's route installed, the wait removed", res,
			len(added.byStream[0]))
	}
}

// A repeated Drain waits for the first one's flush and starts no second barrier: while it is in flight it joins the
// first's replies; once the result is in, it is answered with that result at once.
func TestRouterRepeatedDrainJoinsTheFirstBarrier(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, 1)
	first, second := make(chan reply, 1), make(chan reply, 1)
	w.rt.ingest(item{kind: iDrain, app: 0, reply: first})
	if w.msgs != 1 || w.rt.token != 1 {
		t.Fatalf("the first drain: msgs %d token %d; want the barrier to the one shard under token 1", w.msgs, w.rt.token)
	}
	w.rt.ingest(item{kind: iDrain, app: 0, reply: second})
	if w.msgs != 1 || w.rt.token != 1 || len(w.rt.drains[1].replies) != 2 {
		t.Fatalf("a drain in flight: msgs %d token %d replies %d; want no second barrier, the call joined",
			w.msgs, w.rt.token, len(w.rt.drains[1].replies))
	}
	w.a.drainRes = &reply{pending: 7}
	if rep := w.req(t, item{kind: iDrain, app: 0}); rep.pending != 7 || w.msgs != 1 || w.rt.token != 1 {
		t.Fatalf("a drain after the result: pending %d msgs %d token %d; want the first result, no barrier",
			rep.pending, w.msgs, w.rt.token)
	}
}

// A never-activated app's drain is answered at once with an empty result: nothing was delivered, so no barrier goes to
// the shards.
func TestRouterDrainsANeverActivatedAppWithoutABarrier(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, 1)
	w.a.activated = false
	if rep := w.req(t, item{kind: iDrain, app: 0}); rep.err != nil || rep.pending != 0 || rep.markers != nil {
		t.Fatalf("a never-activated app's drain: %+v; want an empty result", rep)
	}
	if w.msgs != 0 || w.rt.token != 0 || !w.a.drained || w.a.drainRes == nil || len(w.rt.drains) != 0 {
		t.Fatalf("a never-activated app's drain: msgs %d token %d drained %v; want no barrier, the app drained with its "+
			"result kept", w.msgs, w.rt.token, w.a.drained)
	}
}
