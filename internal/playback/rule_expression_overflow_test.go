package playback_test

// Duration and timestamp overflow, live and replayed: every 64-bit operation — ints, durations and timestamps alike —
// overflows as an expression error, reached here from a stream's duration attribute, in a filter and in a select,
// with four rules on one stream. s3_2c_overflow_test.go covers int × int; this covers timestamp + duration, unary - on a duration and duration
// × int, each overflowing on a different event, so each rule drops a different one.

import (
	"fmt"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/playback"
)

const durationOverflowProgram = `language cep/0.1;

stream S (k string, n int, d duration, ts timestamp)
  time ts watermark bounded 1 min;

stream OL (k string, ts timestamp);
stream OM (k string, nd duration, ts timestamp);
stream OD (k string, dd duration, ts timestamp);
stream OP (k string, ts timestamp);

rule Later
  intent 'The events whose d moves ts forward.'
  from S[ts + d > ts]
  select k
  insert into OL;

rule Flip
  intent 'd negated.'
  from S
  select k, -d as nd
  insert into OM;

rule Twice
  intent 'd times n.'
  from S
  select k, d * n as dd
  insert into OD;

rule Plain
  intent 'Every accepted event.'
  from S
  select k
  insert into OP;
`

// durationOverflowEvents: a fits everywhere; b's ts + d and d * 2 overflow (d is the largest duration), and its -d fits; c's -d
// overflows (d is the smallest duration), its d * 1 fits, and its ts + d fits and is not later than ts.
var durationOverflowEvents = []struct {
	k    string
	n, d int64
}{{"a", 2, 1000}, {"b", 2, 9223372036854775807}, {"c", 1, -9223372036854775808}}

// TestDurationAndTimestampOverflowDropsTheEventForThatRuleOnly: Later drops b (errored 1), Flip drops c
// (errored 1), Twice drops b (errored 1), Plain emits all three; every result that fits is exact; live and replay
// agree byte for byte with the same counters.
func TestDurationAndTimestampOverflowDropsTheEventForThatRuleOnly(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "qa-breakit-overflow.cep", durationOverflowProgram)
	s := streamIndex(t, p, "S")
	w := &rcRec{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, rtSec).now, playback.NewRecorder(w, p))
	for i, ev := range durationOverflowEvents {
		live.payload(s, fmt.Sprintf(`{"k":%q,"n":%d,"d":%d,"ts":%q}`, ev.k, ev.n, ev.d, rfc3339Millis(ldT0+int64(i)*rtSec)))
	}
	res := live.finish()
	log := w.text()

	want := map[string]overflowWant{
		"Later": {1, []string{"a"}, "OL", nil},
		"Flip":  {1, []string{"a", "b"}, "OM", []string{`"nd":-1000`, `"nd":-9223372036854775807`}},
		"Twice": {1, []string{"a", "c"}, "OD", []string{`"dd":2000`, `"dd":-9223372036854775808`}},
		"Plain": {0, []string{"a", "b", "c"}, "OP", nil},
	}
	order := []string{"Later", "Flip", "Twice", "Plain"}
	checkOverflowRun(t, p, "live", res, order, want)
	replay := replayWithOutputs(t, p, log)
	checkOverflowRun(t, p, "replay", replay, order, want)
	for _, name := range []string{"OL", "OM", "OD", "OP"} {
		o := streamIndex(t, p, name)
		if !slices.Equal(res.outs[o], replay.outs[o]) {
			t.Errorf("%s: live %v vs replay %v (MUST 10)\nrecording:\n%s", name, res.outs[o], replay.outs[o], log)
		}
	}
	assertCountersEqual(t, res, replay, len(p.Streams), len(p.Rules))
}
