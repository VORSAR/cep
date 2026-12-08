package playback_test

// The expect sandbox's divergence text (firstDivergence, verdict.go): a large failing block's memory, the drop
// reason in the another-order case, and a timestamp the text cannot write canonically.

import (
	"fmt"
	"math"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/plan"
)

// blockFailingAtItsLastThenRecord is one block of rule R with n given events, keys k0…k(n-1) one second apart, and a then-list naming
// each key in order but the last, which names a key no event carries: the block fails at its last then-record.
func blockFailingAtItsLastThenRecord(n int) plan.Expect {
	evs := make([]plan.GivenEvent, n)
	then := make([]plan.ThenRecord, n)
	for i := range n {
		k := fmt.Sprintf("k%d", i)
		evs[i] = xpEv(k, 1, xpAt(time.Duration(i)*time.Second))
		then[i] = xpK(1, i+1, k)
	}
	then[n-1] = xpK(1, n, "no-such-key")
	return xpBlock(xpR, 1, nil, []plan.GivenList{{Stream: xpS, Events: evs}}, then...)
}

// TestLargeBlockDivergenceIsNotQuadraticInMemory: a block of n events and n then-records that fails at its last
// record reports its divergence without the alignment's full (n+1)×(n+1) table of ints (8 bytes each), which would
// cost about 72 MB at 3,000 events and 3.2 GB at 20,000, so a Deploy of a long but ordinary block cannot exhaust the
// process. The sandbox's own run of 3,000 events costs a few MB; the bound here is 32 MB.
func TestLargeBlockDivergenceIsNotQuadraticInMemory(t *testing.T) {
	const n = 3000
	p := xpPlan(t, blockFailingAtItsLastThenRecord(n))
	var before, after goruntime.MemStats
	goruntime.GC()
	goruntime.ReadMemStats(&before)
	res := xpRun(t, p)
	goruntime.ReadMemStats(&after)
	if res[0].Divergence == "" {
		t.Fatalf("the block passed; want it to fail at then-record %d", n)
	}
	t.Logf("divergence: %.120s", res[0].Divergence)
	const limit = 32 << 20
	if got := after.TotalAlloc - before.TotalAlloc; got > limit {
		t.Errorf("RunExpects allocated %d MB for one block of %d events and %d then-records; want under %d MB "+
			"(the alignment's table is (n+1)*(m+1) ints)", got>>20, n, n, limit>>20)
	}
}

// TestAnotherOrderNamesTheDrops: when a drop count is non-zero the divergence text ends with its reason, in the
// another-order case too: three events, the third's key null (a key error), the then-list naming the two outputs in
// another order.
func TestAnotherOrderNamesTheDrops(t *testing.T) {
	null := plan.GivenEvent{Ts: xpAt(2 * time.Second), Values: []event.Value{xpNull(event.TString), xpInt(1), xpFlt(0.5), xpTs(xpAt(2 * time.Second))}}
	b := xpBlock(xpR, 1, nil, []plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{
		xpEv("a", 1, xpAt(0)), xpEv("b", 1, xpAt(time.Second)), null,
	}}}, xpK(1, 1, "b"), xpK(1, 2, "a"))
	res := xpRun(t, xpPlan(t, b))
	r := res[0]
	if r.Counts.KeyErrors != 1 {
		t.Fatalf("key errors %d; want 1 (the null key)", r.Counts.KeyErrors)
	}
	const want = "the outputs are in another order: then-record 1 matches output 2 (1 dropped by a key error)"
	if r.Divergence != want {
		t.Errorf("divergence %q; want %q", r.Divergence, want)
	}
}

// frFar emits, for each event, an O event stamped at math.MaxInt64 ms (outside the years 0000-9999).
type frFar struct {
	partition.TimerFree
	emit func(event.Event)
}

func (frFar) NewState(*partition.Instance) partition.OpState { return &eqState{} }
func (b frFar) OnEvent(in *partition.Instance, e event.Event) {
	b.emit(event.Event{StreamID: xpO, Ts: math.MaxInt64, Values: []event.Value{e.Values[0], xpInt(1), xpFlt(0), xpTs(math.MaxInt64)}})
}

func TestDivergencePrintsAnOutOfRangeTimestamp(t *testing.T) {
	p := xpPlan(t)
	p.Rules[xpR] = plan.Rule{Name: "Far", Target: xpO, Inputs: []int{xpS}, KeyTypes: []event.Type{event.TString}, OnArrival: true,
		NewBody: func(emit func(event.Event)) partition.Body { return frFar{emit: emit} }}
	p.Expects = []plan.Expect{xpBlock(xpR, 1, nil,
		[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 1, xpAt(0))}}},
		xpThen(11, 20, []int{xpOK, xpOTs}, ldStr("a"), xpTs(xpAt(0))))}
	r := xpRun(t, p)[0]
	if want := "ts is 9223372036854775807 ms (outside the years 0000-9999), expected"; !strings.Contains(r.Divergence, want) {
		t.Errorf("divergence %q; want it to carry %q", r.Divergence, want)
	}
}
