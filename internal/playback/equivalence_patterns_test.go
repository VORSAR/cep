package playback_test

// Live equals replay for rules with a pattern. A recording runs live on one and on four shards and in both replays, as
// in equivalence_test.go, whose helpers these tests use: per key the outputs are the same, and so is the whole of the
// rule's statistics, with no panic. A fault that both runs share is no difference between them, so the fixed recordings
// also have their alerts worked out by hand.

import (
	"testing"
)

// twoLeads is a recording for the kill switch: one agent, two sessions, and two records dated ahead of their arrival,
// a read by twenty minutes and a send by eighteen. In minutes after 10:00:
//
//	arrives 0   r1, a read in s2, dated 20
//	arrives 1   r2, a read in s1, dated 1
//	arrives 2   e1, a send in s1, dated 2
//	arrives 3   e2, a send in s2, dated 21
//	ticks at 4 and 5, then the stop
//
// The stream allows two minutes of delay and counts as quiet after one. A record takes its stream's time to its arrival
// at most, so that time stands at 3 after e2, and r2 and e1 are not late. The ticks find the stream quiet: at 4 the
// clock is at 2, which lets r2 go; at 5 it is at 3, which lets e1 go and completes the first match, dated 2. The stop
// takes the clock past 21, the largest date, and so past 17, where the key has been silent for its fifteen minutes: the
// key is purged, r1 starts a new life of it, and e2 completes the second match, dated 21.
//
// By dates alone r1 would take the stream to 20 and the clock to 18: r2 and e1 would be late, and the first alert lost.
func twoLeads(t testing.TB) (run patternRun, beforeStop patternCounters) {
	t.Helper()
	program := replacedOnce(t, exampleSource(t, "01-agent-kill-switch.cep"), "output first every 10 min", "")
	actions := []agentAction{
		{id: "r1", at: 20 * ldMin, session: "s2"}, {id: "r2", at: ldMin},
		{id: "e1", at: 2 * ldMin}, {id: "e2", at: 21 * ldMin, session: "s2"},
	}
	run = killSwitchRun(t, program, actions, []caught{{2 * ldMin, "r2 e1"}, {21 * ldMin, "r1 e2"}},
		patternCounters{Purged: 1, OutboxHigh: 1, MatchesHigh: 1})
	lines := make([]string, len(actions))
	for minute, a := range actions {
		lines[minute] = arriving(int64(minute)*ldMin, a.record())
	}
	run.log = killSwitchRecording(append(lines, tickAt(4*ldMin), tickAt(5*ldMin))...)
	return run, patternCounters{OutboxHigh: 1, MatchesHigh: 1}
}

// TestLiveEqualsReplayOnRecordsDatedAhead: a record dated ahead of its arrival makes no other late, so the match that
// is complete before the stop alerts before it, and the one dated ahead alerts at the stop, each dated at its last
// event, live and in the replay alike.
func TestLiveEqualsReplayOnRecordsDatedAhead(t *testing.T) {
	t.Parallel()
	run, beforeStop := twoLeads(t)
	for _, d := range patternDifferences(run.want, replayForPatternResult(t, run.program, run.log)) {
		t.Errorf("replay: %s", d)
	}
	for _, shards := range []int{1, 4} {
		checkLivePatternRun(t, &run, beforeStop, shards)
	}
}
