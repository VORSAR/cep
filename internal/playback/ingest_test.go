package playback_test

// runtime.Ingest driven by hand over a log equals playback.Driver's steps. The test lives here, not in internal/runtime,
// because the import rules let playback import runtime and never the reverse.

import (
	"fmt"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// ingestStepView is what one ingest step yields, for comparison.
type ingestStepView struct {
	kind   string
	seq    uint64
	late   bool
	tables any
	adv    []clock.WMAdvance
}

// TestIngestMatchesDriver: the shared ingest step equals the driver's arithmetic on one log, in a fixture
// (virtual) and in a recording (non-virtual, header start, arrival stamps, ticks, stop).
//
// The reference is playback.Driver.Step over the Reader's records. The subject is runtime.NewIngest over the SAME
// table set (d.Tables(): the driver applies the table records; table.Set.Snapshot returns one pointer while nothing
// changed, so equal pointers mean "the same snapshot"), driven by hand: an event record → Event(&e, arrival) with
// arrival = Ts in a fixture and the record's Arrival in a recording; a tick → Tick(time); a stop → Drain(); a
// fixture's end → End(). Per step: Seq, late, the Tables pointer and the advances must be equal; Snapshot() equals
// the step's Tables; at the end, Walk's "seq" holders and the registry's Walk equal the driver's.
func TestIngestMatchesDriver(t *testing.T) {
	app := &playback.App{
		Streams: []playback.Stream{eventTimeStream(t, "S0", 1*ldMin, 30*ldSec), eventTimeStream(t, "S1", 10*ldSec, 0)},
		Tables:  []playback.Table{ldTableT()},
	}
	at := func(s float64) string { return fmt.Sprintf(`,"arrival":%q`, rfc3339Millis(ldAt(s))) }
	fixture := ldLog(
		eventLine("S0", ldAt(0), "a", "", ""),
		`{"table":"T","op":"put","row":{"x":"p"}}`,
		eventLine("S1", ldAt(5), "b", "", ""),
		eventLine("S0", ldAt(70), "a", "", ""),
		eventLine("S0", ldAt(1), "c", "", ""), // stream-late on S0 (1 s < 70 s − 60 s)
		`{"table":"T","op":"delete","row":{"x":"p"}}`,
		eventLine("S1", ldAt(80), "b", "", ""),
	)
	recording := ldLog(
		fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(ldT0)),
		eventLine("S0", ldAt(0), "a", "", at(1)),
		`{"table":"T","op":"put","row":{"x":"p"}}`,
		eventLine("S1", ldAt(5), "b", "", at(6)),
		fmt.Sprintf(`{"tick":%q}`, rfc3339Millis(ldAt(60))),
		eventLine("S0", ldAt(70), "a", "", at(71)),
		eventLine("S0", ldAt(1), "c", "", at(72)),
		`{"stop":true}`,
	)
	for _, tc := range []struct{ name, log string }{{"fixture", fixture}, {"recording", recording}} {
		t.Run(tc.name, func(t *testing.T) {
			recs, err := ldRecords(t, app, tc.log)
			if !ldEOF(err) {
				t.Fatalf("reading the log: %v", err)
			}
			d, err := playback.NewDriver(app)
			if err != nil {
				t.Fatalf("NewDriver: %v", err)
			}
			var specs []clock.StreamSpec
			for _, s := range app.Streams {
				specs = append(specs, clock.StreamSpec{Name: s.Schema.Stream(), Delay: s.Delay, IdleAfter: s.IdleAfter, Derived: s.Derived})
			}
			g := runtime.NewIngest(specs, 0, d.Tables(), true)
			recording := false
			var want, got []ingestStepView
			for _, rec := range recs {
				st := d.Step(rec)
				switch st.Kind {
				case playback.StepHeader:
					recording = true
					g = runtime.NewIngest(specs, rec.Time, d.Tables(), false)
				case playback.StepEvent, playback.StepStreamLate:
					want = append(want, ingestStepView{"event", st.Event.Seq, st.Kind == playback.StepStreamLate, st.Event.Tables, slices.Clone(st.Advances)})
					e := rec.Event
					arrival := e.Ts
					if recording {
						arrival = rec.Arrival
					}
					late, adv := g.Event(&e, arrival, event.Decoded{})
					got = append(got, ingestStepView{"event", e.Seq, late, e.Tables, slices.Clone(adv)})
					if snap := g.Snapshot(); snap != st.Tables {
						t.Errorf("line %d: Snapshot() %p, want the step's %p", rec.Line, snap, st.Tables)
					}
				case playback.StepTick:
					want = append(want, ingestStepView{kind: "tick", adv: slices.Clone(st.Advances)})
					got = append(got, ingestStepView{kind: "tick", adv: slices.Clone(g.Tick(rec.Time))})
				case playback.StepStop:
					want = append(want, ingestStepView{kind: "stop", adv: slices.Clone(st.Advances)})
					got = append(got, ingestStepView{kind: "stop", adv: slices.Clone(g.Drain())})
				}
			}
			end := d.End()
			if !recording {
				want = append(want, ingestStepView{kind: "end", adv: slices.Clone(end.Advances)})
				got = append(got, ingestStepView{kind: "end", adv: slices.Clone(g.End())})
			}
			if len(got) != len(want) {
				t.Fatalf("steps: %d, want %d", len(got), len(want))
			}
			for i := range want {
				w, h := want[i], got[i]
				if w.kind != h.kind || w.seq != h.seq || w.late != h.late || w.tables != h.tables || !slices.Equal(w.adv, h.adv) {
					t.Errorf("step %d: ingest %+v,\nwant driver's %+v", i, h, w)
				}
			}
			var dw, gw []string
			d.Walk(func(c, k string, s any) { dw = append(dw, fmt.Sprintf("%s/%s=%v", c, k, s)) })
			g.Walk(func(c, k string, s any) { gw = append(gw, fmt.Sprintf("%s/%s=%v", c, k, s)) })
			if !slices.Equal(dw, gw) {
				t.Errorf("Walk: ingest %v, want the driver's %v", gw, dw)
			}
			dw, gw = nil, nil
			d.Registry().Walk(func(c, k string, s any) { dw = append(dw, fmt.Sprintf("%s/%s=%+v", c, k, s)) })
			g.Registry().Walk(func(c, k string, s any) { gw = append(gw, fmt.Sprintf("%s/%s=%+v", c, k, s)) })
			if !slices.Equal(dw, gw) {
				t.Errorf("registry: ingest %v,\nwant the driver's %v", gw, dw)
			}
		})
	}
}
