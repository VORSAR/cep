package runtime

// router_lifecycle.go's add, install and rollback.

import (
	"errors"
	"testing"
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
