package playback_test

// Rules with a pattern in a live run, and what becomes of an open match when the run is stopped.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// arriving is r as a line of a recording: it arrives at at, in ms after 10:00, whatever its date is.
func arriving(at int64, r patternRecord) string {
	return fmt.Sprintf(`{"stream":"%s","arrival":"%s","attrs":{%s}}`, r.stream, rfc3339Millis(ldT0+at), r.attrs)
}

// tickAt is a recording's tick at at, in ms after 10:00.
func tickAt(at int64) string { return fmt.Sprintf(`{"tick":"%s"}`, rfc3339Millis(ldT0+at)) }

// killSwitchRecording is a recording of the kill switch that starts at 10:00 with the policy's tables, goes on with
// lines and ends with a stop.
func killSwitchRecording(lines ...string) string {
	return ldLog(recordingHeaderLine(ldT0)) + killSwitchPolicy + ldLog(append(lines, `{"stop":true}`)...)
}

// livePatternRun is what a live run of one rule with a pattern gave.
type livePatternRun struct {
	beforeStop    patternCounters // the rule's counters once everything before the stop was handled
	result        patternResult   // the whole run's, its alerts in the order the sink had them
	unfiredTimers int64           // what the stop reported as still waiting for time
}

// runPatternLive runs a recording, which ends with a stop, live on shards shards: program's one rule, its clock the
// recording's stamps and its ticks the recording's. The counters before the stop are a cut that every shard answers
// after all it was sent earlier, so no wait stands behind them; the alerts are read once the runtime is closed, when
// none can follow.
func runPatternLive(t testing.TB, program, recording string, shards int) livePatternRun {
	t.Helper()
	p := buildProgram(t, "case.cep", program)
	recs := readAllRecords(t, playbackAppOf(p), recording)
	stop := len(recs) - 1
	if recs[stop].Kind != playback.RecStop || len(p.Rules) != 1 {
		t.Fatalf("want a recording that ends with a stop, and one rule; got %d rules and\n%s", len(p.Rules), recording)
	}
	var mu sync.Mutex
	var outputs []event.Event
	target := p.Rules[0].Target
	sink := runtime.SinkBinding{Stream: target, Sink: func(e event.Event) error {
		mu.Lock()
		defer mu.Unlock()
		outputs = append(outputs, e)
		return nil
	}}
	clk := newStampQueueClock(recs)
	r, err := runtime.Start(runtime.Config{Shards: shards, Now: clk.now, TickEvery: 0},
		[]runtime.App{runtime.FromPlan(p, freshTables(t, p), []runtime.SinkBinding{sink})})
	if err != nil {
		t.Fatalf("runtime.Start on %d shards: %v", shards, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // only breaks a hang
	defer cancel()
	defer func() { _ = r.Close(ctx) }() // for a test that fails on the way: a second Close changes nothing
	countersAfter := func(records []playback.Record) (st runtime.Stats, unfiredTimers int64) {
		drained, err := feedRecords(ctx, r, records)
		if err != nil {
			t.Fatalf("%d shards: %v", shards, err)
		}
		if st, err = r.Stats(ctx); err != nil {
			t.Fatalf("%d shards: Stats: %v (state: every shard answering the cut)", shards, err)
		}
		return st, drained.Pending
	}
	before, _ := countersAfter(recs[:stop])
	after, unfiredTimers := countersAfter(recs[stop:])
	if err := r.Close(ctx); err != nil {
		t.Fatalf("%d shards: Close: %v", shards, err)
	}
	if err := clk.misread(); err != nil {
		t.Error(err)
	}
	run := livePatternRun{
		beforeStop: patternCountersOf(before.Rules[0][0]), unfiredTimers: unfiredTimers,
		result: patternResult{Counters: patternCountersOf(after.Rules[0][0]), StreamLate: streamLateOf(after)},
	}
	mu.Lock()
	defer mu.Unlock()
	for _, e := range outputs {
		run.result.Alerts = append(run.result.Alerts, patternAlertOf(t, p.Streams[target].Schema, e))
	}
	return run
}

// checkLivePatternRun compares a live run with want, the counters before the stop with beforeStop, and the alerts that
// still waited for time at the stop with none: no match of these rules completes by time.
func checkLivePatternRun(t *testing.T, r *patternRun, beforeStop patternCounters, shards int) {
	t.Helper()
	live := runPatternLive(t, r.program, r.log, shards)
	for _, d := range fieldDifferences("before the stop: ", beforeStop, live.beforeStop) {
		t.Errorf("%d shards, %s", shards, d)
	}
	for _, d := range patternDifferences(r.want, live.result) {
		t.Errorf("%d shards: %s", shards, d)
	}
	if live.unfiredTimers != 0 {
		t.Errorf("%d shards: %d alerts still waited for time at the stop, want 0", shards, live.unfiredTimers)
	}
	if t.Failed() {
		t.Logf("the recording:\n%sthe result: %+v", r.log, live.result)
	}
}

// TestPatternLiveStop: a stop gives out what its records complete, once, and leaves nothing waiting for time. The kill
// switch as it is shipped, its clock two minutes behind the newest record; times are minutes after 10:00.
//
//	a send still waits: R 0, E 3, stop. The clock stands at 1, so R has started a match and E is still held back: no
//	alert before the stop. The stop takes the clock past 3, and E completes the match: one alert, dated 3.
//	a harmless read: R 0, stop. The stop starts a match that waits for a send, which is no alert waiting for time.
func TestPatternLiveStop(t *testing.T) {
	t.Parallel()
	program := exampleSource(t, "01-agent-kill-switch.cep")
	read, send := agentAction{id: "r1"}, agentAction{id: "e1", at: 3 * ldMin}
	for _, c := range []struct {
		name       string
		actions    []agentAction // each arrives at its date
		alerts     []caught
		beforeStop patternCounters
		afterStop  patternCounters
	}{
		{
			name: "a send still waits", actions: []agentAction{read, send}, alerts: []caught{{3 * ldMin, "r1 e1"}},
			beforeStop: patternCounters{MatchesHigh: 1}, afterStop: patternCounters{OutboxHigh: 1, MatchesHigh: 1},
		},
		{name: "a harmless read", actions: []agentAction{read}, afterStop: patternCounters{MatchesHigh: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			run := killSwitchRun(t, program, c.actions, c.alerts, c.afterStop)
			lines := make([]string, len(c.actions))
			for i, a := range c.actions {
				lines[i] = arriving(a.at, a.record())
			}
			run.log = killSwitchRecording(lines...)
			for _, shards := range []int{1, 4} {
				checkLivePatternRun(t, &run, c.beforeStop, shards)
			}
		})
	}
}
