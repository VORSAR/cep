package runtime

// The router's stats cut (stats.go), driven in place: the rows it keeps for an app that is gone, and the reply once
// every shard's part is in.

import (
	"testing"

	"github.com/vorsar/cep/internal/plan"
)

// A stats cut keeps a never-installed slot as an empty row, so the rows stay indexed by AppID.
func TestRouterStatsKeepsANilSlotsRow(t *testing.T) {
	t.Parallel()
	w := newInPlaceRouter(t, 1)
	list := []*appState{nil, w.a}
	w.r.apps.Store(&list)
	w.rt.ingest(item{kind: iStats, reply: make(chan reply, 1)})
	var st Stats
	for _, sw := range w.rt.stats {
		st = sw.stats
	}
	if len(st.Streams) != 2 || st.Streams[0] != nil || st.Rules[0] != nil || st.Recording[0] != (RecordingStats{}) ||
		len(st.Streams[1]) != 2 {
		t.Fatalf("stats rows %+v; want a nil row for slot 0 and the app's rows at 1", st)
	}
}

// A stats cut at 4 shards: the reply waits for every shard's part and sums the rules' counters, but for MatchesHigh, the
// largest of them (5 of 3, 5, 1 and 4); a gone app's sink rows are nil (its slot nil, or its tombstone).
func TestRouterStatsSumsEveryShardsPart(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(w *inPlaceRouter){
		"live":      func(*inPlaceRouter) {},
		"tombstone": goneAppEdits["nil ingest"],
		"nil slot":  goneAppEdits["nil slot"],
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := buildInPlaceRouter(t, 1, 4, nil)
			rep := make(chan reply, 1)
			w.rt.ingest(item{kind: iStats, reply: rep})
			tok := w.rt.token
			set(w)
			for sid := range 4 {
				if len(rep) != 0 {
					t.Fatalf("stats answered after %d of 4 parts; want only after the last", sid)
				}
				part := w.r.shards[sid].stats()
				part.panics[0][0] = int64(sid + 1)
				part.emits[0][0] = plan.Stats{FailedOutputs: uint64(sid + 1), MatchesHigh: []uint64{3, 5, 1, 4}[sid],
					MatchesSkipped: uint64(100 * (sid + 1))}
				part.parks = int64(10 * (sid + 1))
				w.rt.take(handoff{shard: sid, items: []outItem{{kind: oStats, token: tok, stats: part}}})
			}
			var st Stats
			select {
			case res := <-rep:
				st = res.stats
			default:
				t.Fatal("stats gave no reply after the 4th part; want one")
			}
			if st.Rules[0][0].Panics != 10 || len(st.SaturatedParks) != 4 || st.SaturatedParks[3] != 40 {
				t.Fatalf("stats: panics %d parks %v; want 10 and [10 20 30 40]", st.Rules[0][0].Panics, st.SaturatedParks)
			}
			want := RuleStats{Panics: 10, FailedOutputs: 10, MatchesHigh: 5, MatchesSkipped: 1000}
			if st.Rules[0][0] != want {
				t.Fatalf("stats: rule 0 %+v; want %+v", st.Rules[0][0], want)
			}
			if wantRow := name == "live"; (st.SinkErrors[0] != nil) != wantRow || (st.SinkHigh[0] != nil) != wantRow {
				t.Fatalf("stats: sink rows %v %v; want a row %v", st.SinkErrors, st.SinkHigh, wantRow)
			}
		})
	}
}
