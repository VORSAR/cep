package playback_test

// `output first every D` when events arrive with dates ahead of their arrival. The interval runs from the earlier of an
// event's date and its arrival, both when an output is compared and when an emitted one starts the next interval, and an
// output keeps its event's date. Each case runs live on one shard (one order) with a clock that moves, and is recorded;
// its recording replays to the same outputs and the same counters. Times in the cases are ms after 10:00.

import (
	"fmt"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// firstEveryProgram is one plain rule over S that gives at most one output in 5 minutes: per key with a partition clause,
// over every key without one. timeClause is S's. v = 0 is a filter miss, d = 0 an error of the projection.
func firstEveryProgram(timeClause, partitionClause string) string {
	ts := ", ts timestamp"
	if timeClause == "time arrival" {
		ts = ""
	}
	return fmt.Sprintf(`language cep/0.1;

stream S (k string, v int, d int%s)
  %s;

stream O (k string, q int, ts timestamp);

rule Limited
  intent 'At most one alert in 5 minutes.'
  %s
  from S[v > 0]
  select k, 100 / d as q
  output first every 5 min
  insert into O;
`, ts, timeClause, partitionClause)
}

// datedArrival is one event of S: its date and what the engine's clock reads when it arrives; v and d are 1 unless it
// is a miss or a fault.
type datedArrival struct {
	k             string
	date, arrival int64
	miss, fault   bool
}

// record is a as a recording holds it, with no value for ts on a `time arrival` stream.
func (a datedArrival) record(sch event.Schema) playback.Record {
	number := func(zero bool) event.Value {
		if zero {
			return event.Value{Kind: event.TInt}
		}
		return event.Value{Kind: event.TInt, I: 1}
	}
	e := event.Event{Ts: ldT0 + a.date, Values: []event.Value{ldStr(a.k), number(a.miss), number(a.fault)}}
	if sch.TimeAttr() != event.ArrivalTime {
		e.Values = append(e.Values, event.Value{Kind: event.TTimestamp, T: e.Ts})
	}
	return playback.Record{Kind: playback.RecEvent, Event: e, Arrival: ldT0 + a.arrival}
}

// onTime is one correct event of key a at each of the minutes from 0 through 60.
func onTime() []datedArrival {
	var in []datedArrival
	for m := range int64(61) {
		in = append(in, datedArrival{k: "a", date: m * ldMin, arrival: m * ldMin})
	}
	return in
}

// alertOf is an output of key k dated ms after 10:00, as limitedAlerts renders it.
func alertOf(k string, ms int64) string { return k + "@" + rfc3339Millis(ldT0+ms) }

// alertsOf are outputs of key a dated at the given times.
func alertsOf(dates ...int64) []string {
	var out []string
	for _, d := range dates {
		out = append(out, alertOf("a", d))
	}
	return out
}

// limitedAlerts are a run's outputs of stream O, each as its key and its date.
func limitedAlerts(lines []string) []string {
	var out []string
	for _, l := range lines {
		out = append(out, attrOf(l, "k")+"@"+attrOf(l, "ts"))
	}
	return out
}

// TestRateLimitCountsAnEventAtItsDateOrItsArrivalWhicheverIsEarlier: SEMANTICS §8 for a plain rule, live and in the
// replay of the live run's recording.
func TestRateLimitCountsAnEventAtItsDateOrItsArrivalWhicheverIsEarlier(t *testing.T) {
	t.Parallel()
	const perKey = "partition by k of S ttl 10 min"
	bounded := func(b string) string { return "time ts watermark bounded " + b }
	everyAheadToTheHour, secondSenderAhead := []datedArrival{}, []datedArrival{}
	for _, e := range onTime() {
		everyAheadToTheHour = append(everyAheadToTheHour, datedArrival{k: "a", date: 60 * ldMin, arrival: e.arrival})
		half := e.arrival + 30*ldSec
		secondSenderAhead = append(secondSenderAhead, e, datedArrival{k: "a", date: half + 10*ldMin, arrival: half})
	}
	for _, c := range []struct {
		name       string
		program    string
		in         []datedArrival
		want       []string
		suppressed int64
		errored    int64
		purged     int64
	}{
		{
			// The first alert starts its interval at 10:01, its arrival, so 10:06:00.000 is its last instant. An anchor
			// at the date 10:51 would hold back both correct events; comparing the date 10:52 would let it through.
			name:    "a first event dated ahead holds its key for the interval after its arrival and no longer",
			program: firstEveryProgram(bounded("1 min"), perKey),
			in: []datedArrival{
				{k: "a", date: 51 * ldMin, arrival: 1 * ldMin}, {k: "a", date: 52 * ldMin, arrival: 2 * ldMin},
				{k: "a", date: 6 * ldMin, arrival: 6 * ldMin}, {k: "a", date: 6*ldMin + 1, arrival: 6*ldMin + 1},
			},
			want: alertsOf(51*ldMin, 6*ldMin+1), suppressed: 2,
		},
		{
			name:    "one event dated ahead in an hour of correct ones costs no alert",
			program: firstEveryProgram(bounded("1 min"), perKey),
			in:      slices.Insert(onTime(), 2, datedArrival{k: "a", date: 51 * ldMin, arrival: 1 * ldMin}),
			want: alertsOf(0, 6*ldMin, 12*ldMin, 18*ldMin, 24*ldMin, 30*ldMin, 36*ldMin, 42*ldMin, 48*ldMin, 54*ldMin,
				60*ldMin), suppressed: 51,
		},
		{
			name:    "an hour of events that all carry its end as their date",
			program: firstEveryProgram(bounded("1 min"), perKey),
			in:      everyAheadToTheHour,
			want:    slices.Repeat(alertsOf(60*ldMin), 11), suppressed: 50,
		},
		{
			// Emitted at arrivals 5.5 minutes apart, on time and ahead in turn: dates can go back.
			name:    "a second sender 10 minutes ahead shares the key's one limit",
			program: firstEveryProgram(bounded("1 min"), perKey),
			in:      secondSenderAhead,
			want: alertsOf(0, 15*ldMin+30*ldSec, 11*ldMin, 26*ldMin+30*ldSec, 22*ldMin, 37*ldMin+30*ldSec, 33*ldMin,
				48*ldMin+30*ldSec, 44*ldMin, 59*ldMin+30*ldSec, 55*ldMin, 70*ldMin+30*ldSec), suppressed: 110,
		},
		{
			// a's 10:04 arrives after b took the stream to 10:09: it counts at 10:04, inside a's interval.
			name:    "another key's progress does not count for this one",
			program: firstEveryProgram(bounded("10 min"), perKey),
			in: []datedArrival{
				{k: "a", date: 0, arrival: 0}, {k: "b", date: 9 * ldMin, arrival: 9 * ldMin},
				{k: "a", date: 4 * ldMin, arrival: 10 * ldMin},
			},
			want: []string{alertOf("a", 0), alertOf("b", 9*ldMin)}, suppressed: 1,
		},
		{
			// a's ttl runs from its largest date, 10:20: b at 10:08 purges nothing, b at 10:28 purges a and b. The one
			// suppressed event is inside the interval by its arrival, 10:08:20, and outside it by its date.
			name:    "a key is purged by its largest date and starts afresh",
			program: firstEveryProgram(bounded("2 min"), "partition by k of S ttl 5 min"),
			in: []datedArrival{
				{k: "a", date: 20 * ldMin, arrival: 0}, {k: "b", date: 8 * ldMin, arrival: 8 * ldMin},
				{k: "a", date: 8*ldMin + 10*ldSec, arrival: 8*ldMin + 10*ldSec},
				{k: "a", date: 14 * ldMin, arrival: 8*ldMin + 20*ldSec},
				{k: "b", date: 28 * ldMin, arrival: 28 * ldMin},
				{k: "a", date: 28*ldMin + 10*ldSec, arrival: 28*ldMin + 10*ldSec},
			},
			want: []string{alertOf("a", 20*ldMin), alertOf("b", 8*ldMin), alertOf("a", 8*ldMin+10*ldSec),
				alertOf("b", 28*ldMin), alertOf("a", 28*ldMin+10*ldSec)}, suppressed: 1, purged: 2,
		},
		{
			name:    "a rule with no partition has one interval for every key",
			program: firstEveryProgram(bounded("1 min"), ""),
			in: []datedArrival{
				{k: "a", date: 51 * ldMin, arrival: 1 * ldMin}, {k: "b", date: 3 * ldMin, arrival: 3 * ldMin},
				{k: "c", date: 6*ldMin + 1, arrival: 6*ldMin + 1},
			},
			want: []string{alertOf("a", 51*ldMin), alertOf("c", 6*ldMin+1)}, suppressed: 1,
		},
		{
			// Neither a miss nor a failed projection starts an interval: not 10:00 and 10:01 before the first alert, nor
			// 10:05 and 10:06 after it. The suppressed 10:04 starts no new one either.
			name:    "only an emitted output starts an interval",
			program: firstEveryProgram(bounded("1 min"), perKey),
			in: []datedArrival{
				{k: "a", date: 30 * ldMin, arrival: 0, miss: true}, {k: "a", date: 30 * ldMin, arrival: 1 * ldMin, fault: true},
				{k: "a", date: 30 * ldMin, arrival: 2 * ldMin}, {k: "a", date: 30 * ldMin, arrival: 4 * ldMin},
				{k: "a", date: 30 * ldMin, arrival: 5 * ldMin, miss: true}, {k: "a", date: 30 * ldMin, arrival: 6 * ldMin, fault: true},
				{k: "a", date: 7*ldMin + 1, arrival: 7*ldMin + 1},
			},
			want: alertsOf(30*ldMin, 7*ldMin+1), suppressed: 1, errored: 2,
		},
		{
			// The clock reads 10:01 after b's 10:10: a arrives at 10:10, the largest reading so far, and its interval runs
			// to 10:15. Counted at the reading, it would end at 10:06 and let 10:12 through.
			name:    "an engine clock that is set back does not end an interval early",
			program: firstEveryProgram(bounded("1 min"), perKey),
			in: []datedArrival{
				{k: "b", date: 10 * ldMin, arrival: 10 * ldMin}, {k: "a", date: 19 * ldMin, arrival: 1 * ldMin},
				{k: "a", date: 12 * ldMin, arrival: 12 * ldMin}, {k: "a", date: 15*ldMin + 1, arrival: 15*ldMin + 1},
			},
			want: []string{alertOf("b", 10*ldMin), alertOf("a", 19*ldMin), alertOf("a", 15*ldMin+1)}, suppressed: 1,
		},
		{
			// The date a caller sets on a `time arrival` stream is overwritten with the arrival: nothing is ahead of it.
			name:    "a stream dated by its arrivals",
			program: firstEveryProgram("time arrival", perKey),
			in: []datedArrival{
				{k: "a", date: 50 * ldMin, arrival: 0}, {k: "a", date: 0, arrival: 5 * ldMin},
				{k: "a", date: 0, arrival: 5*ldMin + 1},
			},
			want: alertsOf(0, 5*ldMin+1), suppressed: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := buildProgram(t, "limited.cep", c.program)
			recs := []playback.Record{{Kind: playback.RecHeader, Time: ldT0}}
			for _, a := range c.in {
				recs = append(recs, a.record(p.Streams[0].Schema))
			}
			clk, w := newStampQueueClock(recs), &memoryRecording{}
			live := startLive(t, p, 1, clk.now, playback.NewRecorder(w, p))
			if _, err := feedRecords(live.ctx, live.r, recs); err != nil {
				t.Fatal(err)
			}
			res := live.finish()
			if err := clk.misread(); err != nil {
				t.Fatal(err)
			}
			replay := replayWithOutputs(t, p, w.text())
			o := streamIndex(t, p, "O")
			if got := limitedAlerts(res.outs[o]); !slices.Equal(got, c.want) {
				t.Errorf("live alerts %v\nwant        %v", got, c.want)
			}
			if !slices.Equal(replay.outs[o], res.outs[o]) {
				t.Errorf("replayed %v\nlive     %v\nrecording:\n%s", replay.outs[o], res.outs[o], w.text())
			}
			for _, run := range []struct {
				name string
				got  *runOutputs
			}{{"live", res}, {"replay", replay}} {
				rs := comparableRuleStats(t, run.got.stats, 0)
				if rs.Suppressed != c.suppressed || rs.Errored != c.errored || rs.Purged != c.purged {
					t.Errorf("%s: suppressed %d, errored %d, purged %d; want %d, %d, %d", run.name, rs.Suppressed, rs.Errored,
						rs.Purged, c.suppressed, c.errored, c.purged)
				}
				if st := streamStatsOf(t, run.got.stats, 0); st.Late != 0 || st.Rejected != 0 {
					t.Errorf("%s: S's stats %+v; want no event late or rejected", run.name, st)
				}
			}
		})
	}
}
