package playback_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
)

// TestOnArrivalKeysPurgeAtDrainAndEnd: an on-arrival rule's clock takes a drain's and a fixture end's advances, so its due keys purge there too. laggingStreamSrc: S
// (bounded 60 min), T (ascending), PerKey on S keyed by k, TTL 10 min. S{a}@10:00 leaves S's admission at 09:00, so
// a's TTL (due 10:10) never falls due on S alone.
//   - Fixture: End raises everything to +∞: a purges (Purged 1).
//   - Recording: T@10:20, then the stop: the drain level is 10:20 + 1 ms, past a's due: a purges (Purged 1).
func TestOnArrivalKeysPurgeAtDrainAndEnd(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "lagging.cep", laggingStreamSrc)
	for _, c := range []struct{ name, log string }{
		{"fixture end", ldLog(laggingStreamLine("S", 0, "a"))},
		{"recording stop", ldLog(
			fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(ldT0)),
			fmt.Sprintf(`{"stream":"S","attrs":{"k":"a","ts":%q},"arrival":%q}`, rfc3339Millis(ldT0), rfc3339Millis(ldT0)),
			fmt.Sprintf(`{"stream":"T","attrs":{"k":"x","ts":%q},"arrival":%q}`, rfc3339Millis(ldT0+20*ldMin), rfc3339Millis(ldT0+20*ldMin)),
			`{"stop":true}`)},
	} {
		d := newSilentDriver(t, p)
		replayLog(t, d, p, c.log)
		if rs := d.Stats().Rules[0][0]; rs.Purged != 1 {
			t.Errorf("%s: PerKey's stats %+v; want Purged 1 (the drain's or the end's advance reaches on-arrival keys)", c.name, rs)
		}
	}
}

// newSilentDriver is a NewDriverWithOutputs for p whose outputs are dropped.
func newSilentDriver(t testing.TB, p *plan.App) *playback.Driver {
	t.Helper()
	d, err := playback.NewDriverWithOutputs(p, func(event.Event) {})
	if err != nil {
		t.Fatalf("NewDriverWithOutputs: %v", err)
	}
	return d
}

// replayLog steps log through d, then its End, as playback.Replay does.
func replayLog(t testing.TB, d *playback.Driver, p *plan.App, log string) {
	t.Helper()
	if err := playback.Replay(ldReader(t, playbackAppOf(p), log), d, func(*playback.Step) error { return nil }); err != nil {
		t.Fatalf("Replay: %v", err)
	}
}

// laggingStreamSrc: S lags far behind T in a fixture (S bounded 60 min, T ascending), and one plain rule on S, keyed by k,
// TTL 10 min, `output first every 5 min`. T running ahead lifts S's contribution (the virtual floor) far above S's
// admission watermark, so S accepts events behind the rule clock.
const laggingStreamSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 60 min;

stream T (k string, ts timestamp)
  time ts watermark ascending;

stream O (k string, ts timestamp);

rule PerKey
  intent 'Alert per key at most once per 5 min.'
  partition by k of S ttl 10 min
  from S
  select k
  output first every 5 min
  insert into O;
`

func laggingStreamLine(stream string, at int64, k string) string {
	return fmt.Sprintf(`{"stream":%q,"attrs":{"k":%q,"ts":%q}}`, stream, k, rfc3339Millis(ldT0+at))
}

// TestOnArrivalPurgesOnItsStreamsAdmission: a plain rule forgets a key on its own stream's
// admission watermark, never on the floors the virtual clock or idleness raise, so a purge never re-opens a
// suppression. The scenario (10:00 is 0): T@10:00, then S{a}@08:30 → alert; S{a}@08:32 → suppressed (inside 5 min).
// On the rule clock (the virtual floor, 09:00 here) the key would be purged at once and 08:32 would alert again. Then
// T@10:20 and S{a}@08:33 → still suppressed; S{a}@10:00 → alert (S's admission 09:00 is past 08:33 + 10 min: purged,
// and 10:00 is past the interval anyway). Exactly the written rule's alerts: 08:30 and 10:00.
func TestOnArrivalPurgesOnItsStreamsAdmission(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "lagging.cep", laggingStreamSrc)
	log := ldLog(
		laggingStreamLine("T", 0, "x"),
		laggingStreamLine("S", -90*ldMin, "a"),
		laggingStreamLine("S", -88*ldMin, "a"),
		laggingStreamLine("T", 20*ldMin, "x"),
		laggingStreamLine("S", -87*ldMin, "a"),
		laggingStreamLine("S", 0, "a"),
	)
	outs, _ := replayWithLines(t, p, log)
	var got []string
	for _, o := range outs {
		got = append(got, rfc3339Millis(o.Ev.Ts))
	}
	want := []string{rfc3339Millis(ldT0 - 90*ldMin), rfc3339Millis(ldT0)}
	if !slices.Equal(got, want) {
		t.Errorf("alerts %v, want %v (one per 5 min per key, by the written rule)", got, want)
	}
}
