package playback_test

// The expect sandbox's divergence text (firstDivergence and sameValue, verdict.go): each divergence case's text and
// position, the aligned report on a rate limit's traps, a missing output that names its drop, -0 against 0, a large
// failing block's memory, the drop reason in the another-order case, and a timestamp the text cannot write
// canonically.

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

// TestEachDivergenceCaseGivesItsTextAndPosition: the six divergence cases, each its text and its position.
func TestEachDivergenceCaseGivesItsTextAndPosition(t *testing.T) {
	a0 := xpEv("a", 1, xpAt(0))
	b1 := xpEv("b", 1, xpAt(time.Minute))
	at0, at1s := xpTs(xpAt(0)), xpTs(xpAt(time.Second))
	list := func(evs ...plan.GivenEvent) []plan.GivenList {
		return []plan.GivenList{{Stream: xpS, Events: evs}}
	}
	out := func(k string, ts int64) string { // an output in schema order
		return "{k: " + xpCanon(t, ldStr(k)) + ", v: 1, f: 0.5, ts: " + xpCanon(t, xpTs(ts)) + "}"
	}
	cases := []struct {
		name      string
		block     plan.Expect
		text      string
		line, col int
	}{
		{"wrong value", xpBlock(xpR, 1, nil, list(a0), xpThen(11, 20, []int{xpOK, xpOV}, ldStr("a"), xpInt(2))),
			`then-record 1 has no output: expected {k: "a", v: 2}; the nearest output is 1: v is 1, expected 2`, 11, 20},
		{"missing output", xpBlock(xpR, 1, nil, list(a0), xpK(1, 1, "a"), xpK(1, 2, "b")),
			`then-record 2 has no output: expected {k: "b"}; the rule emitted 1`, 11, 40},
		{"extra output", xpBlock(xpR, 1, nil, list(a0, b1), xpK(1, 1, "a")),
			"output 2 was not expected: " + out("b", xpAt(time.Minute)) + "; the then-list has 1", 11, 10},
		{"wrong order", xpBlock(xpR, 1, nil, list(a0, b1), xpK(1, 1, "b"), xpK(1, 2, "a")),
			"the outputs are in another order: then-record 1 matches output 2", 11, 20},
		{"an output under an empty then", xpBlock(xpR, 1, nil, list(a0)),
			"output 1 was not expected: " + out("a", xpAt(0)) + "; the then-list is empty", 11, 10},
		{"wrong timestamp", xpBlock(xpR, 1, nil, list(a0), xpThen(11, 20, []int{xpOK, xpOTs}, ldStr("a"), at1s)),
			"then-record 1 has no output: expected {k: \"a\", ts: " + xpCanon(t, at1s) + "}; the nearest output is 1: ts is " + xpCanon(t, at0) + ", expected " + xpCanon(t, at1s), 11, 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := xpRun(t, xpPlan(t, c.block))[0]
			if r.Divergence != c.text || r.Line != c.line || r.Col != c.col {
				t.Errorf("got  %q at %d:%d\nwant %q at %d:%d", r.Divergence, r.Line, r.Col, c.text, c.line, c.col)
			}
		})
	}
}

// TestAlertsARateLimitWouldSuppressReadAsExtraOutputs, the extra-output case over the corpus: example 10 without its rate limit — the
// suppressed alerts read as extra outputs, at `then`, never as wrong values.
func TestAlertsARateLimitWouldSuppressReadAsExtraOutputs(t *testing.T) {
	src := exampleSource(t, "10-grouped-keys.cep")
	cut := strings.Replace(src, "  output first every 5 min\n", "", 1)
	if cut == src {
		t.Fatal("10 has no `output first every 5 min` line")
	}
	res := xpRun(t, xpCorpus(t, "10 without its rate limit", cut, 5))
	for _, c := range []struct {
		block     int
		prefix    string
		line, col int
	}{{3, "output 3 was not expected: ", 36, 10}, {5, "output 2 was not expected: ", 44, 10}} {
		r := res[c.block-1]
		if !strings.HasPrefix(r.Divergence, c.prefix) || r.Line != c.line || r.Col != c.col {
			t.Errorf("block %d: %q at %d:%d; want %q… at %d:%d (then)", c.block, r.Divergence, r.Line, r.Col, c.prefix, c.line, c.col)
		}
	}
}

// TestMissingOutputNamesTheDrop: a missing output names the drop that explains it.
func TestMissingOutputNamesTheDrop(t *testing.T) {
	t.Run("a key error (10's block 4 expecting one alert)", func(t *testing.T) {
		p := xpCorpus(t, "10-grouped-keys.cep", exampleSource(t, "10-grouped-keys.cep"), 5)
		p.Expects[3].Then = []plan.ThenRecord{{Line: 40, Col: 28, Attrs: []int{0}, Values: []event.Value{ldStr("t1")}}}
		r := xpRun(t, p)[3]
		if r.Counts.KeyErrors != 1 || !strings.HasSuffix(r.Divergence, "; the rule emitted 0 (1 dropped by a key error)") {
			t.Errorf("block 4: %q, %+v; want … the rule emitted 0 (1 dropped by a key error)", r.Divergence, r.Counts)
		}
	})
	t.Run("a stream-late given event", func(t *testing.T) {
		p := xpPlan(t, xpBlock(xpR, 1, nil,
			[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 1, xpAt(0)), xpEv("b", 1, xpAt(-2*time.Minute))}}},
			xpK(1, 1, "a"), xpK(1, 2, "b")))
		r := xpRun(t, p)[0]
		want := `then-record 2 has no output: expected {k: "b"}; the rule emitted 1 (1 given event(s) dropped as stream-late)`
		if r.Divergence != want || r.Counts.Late != 1 {
			t.Errorf("got  %q, %+v\nwant %q, 1 late", r.Divergence, r.Counts, want)
		}
	})
	t.Run("an expression error", func(t *testing.T) {
		p := xpPlan(t, xpBlock(xpDiv, 1, nil,
			[]plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{xpEv("a", 0, xpAt(0))}}},
			xpThen(11, 20, []int{0}, ldStr("a"))))
		r := xpRun(t, p)[0]
		want := `then-record 1 has no output: expected {k: "a"}; the rule emitted 0 (1 dropped by an expression error)`
		if r.Divergence != want || r.Counts.Errored != 1 {
			t.Errorf("got  %q, %+v\nwant %q, 1 errored", r.Divergence, r.Counts, want)
		}
	})
}

// TestNegativeZeroIsNotZero: −0.0 and +0.0 differ (the canonical encoding writes them differently).
func TestNegativeZeroIsNotZero(t *testing.T) {
	neg := math.Copysign(0, -1)
	ev := plan.GivenEvent{Ts: xpAt(0), Values: []event.Value{ldStr("a"), xpInt(1), xpFlt(neg), xpTs(xpAt(0))}}
	list := []plan.GivenList{{Stream: xpS, Events: []plan.GivenEvent{ev}}}
	res := xpRun(t, xpPlan(t,
		xpBlock(xpR, 1, nil, list, xpThen(11, 20, []int{xpOF}, xpFlt(0))),
		xpBlock(xpR, 2, nil, list, xpThen(21, 20, []int{xpOF}, xpFlt(neg))),
	))
	if want := "then-record 1 has no output: expected {f: 0}; the nearest output is 1: f is -0, expected 0"; res[0].Divergence != want {
		t.Errorf("-0.0 against 0.0: %q; want %q", res[0].Divergence, want)
	}
	if res[1].Divergence != "" {
		t.Errorf("-0.0 against -0.0: %q; want a pass", res[1].Divergence)
	}
}
