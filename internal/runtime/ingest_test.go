package runtime_test

// Ingest (ingest.go) in fixture mode.

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
)

// TestIngestInFixtureModeEndsEveryStreamAtInfinity: the shared ingest step in playback's fixture mode, driven directly. Streams A (Delay 5 s) and B (Delay 10 s), start 0, no tables (nil set), virtual.
//   - A@100 s: Seq 1, not late. Own advance: A's admission 95 s → [A 95 s]. Virtual floor at 100 s: A − 5 = 95 s (no
//     rise), B − 10 = 90 s → [B 90 s]. Advances [A 95 s, B 90 s]. Tables: a non-nil snapshot.
//   - A@80 s: Seq 2, stream-late (80 < 95): no advances.
//   - B@99 s: Seq 1 on B; B's admission 89 s < its contribution 90 s → no own advance; the virtual floor stays at
//     100 s → none. Advances [].
//   - End: every contribution to +∞ → [A +∞, B +∞]; Registry().Contribution is +∞ for both.
//   - Walk: seq A = 2, seq B = 1, in declaration order.
func TestIngestInFixtureModeEndsEveryStreamAtInfinity(t *testing.T) {
	const s = rtSec
	g := runtime.NewIngest([]clock.StreamSpec{{Name: "A", Delay: 5 * s}, {Name: "B", Delay: 10 * s}}, 0, nil, true)
	step := func(sid int, ts int64, wantSeq uint64, wantLate bool, want []clock.WMAdvance) {
		t.Helper()
		e := event.Event{StreamID: sid, Ts: ts}
		late, adv := g.Event(&e, ts, event.Decoded{})
		if e.Seq != wantSeq || late != wantLate || !slices.Equal(adv, want) {
			t.Errorf("Event(s%d @%d): Seq %d, late %v, advances %v; want %d, %v, %v", sid, ts, e.Seq, late, adv, wantSeq, wantLate, want)
		}
		if snap, ok := e.Tables.(*table.Snapshot); !ok || snap == nil || snap != g.Snapshot() {
			t.Errorf("Event(s%d @%d): Tables %T(%v), want the current snapshot %p", sid, ts, e.Tables, e.Tables, g.Snapshot())
		}
	}
	step(0, 100*s, 1, false, []clock.WMAdvance{{StreamID: 0, Contribution: 95 * s, Moved: true}, {StreamID: 1, Contribution: 90 * s, Moved: true}})
	step(0, 80*s, 2, true, []clock.WMAdvance{})
	step(1, 99*s, 1, false, []clock.WMAdvance{})
	end := g.End()
	if want := []clock.WMAdvance{{StreamID: 0, Contribution: math.MaxInt64, Moved: true}, {StreamID: 1, Contribution: math.MaxInt64, Moved: true}}; !slices.Equal(end, want) {
		t.Errorf("End: %v, want %v", end, want)
	}
	for sid := 0; sid < 2; sid++ {
		if c := g.Registry().Contribution(sid); c != math.MaxInt64 {
			t.Errorf("Registry().Contribution(%d) = %d after End, want +∞", sid, c)
		}
	}
	var walk []string
	g.Walk(func(c, k string, st any) { walk = append(walk, fmt.Sprintf("%s/%s=%v", c, k, st)) })
	if want := []string{"seq/A=2", "seq/B=1"}; !slices.Equal(walk, want) {
		t.Errorf("Walk %v, want %v", walk, want)
	}
}
