package cep

import "github.com/vorsar/cep/internal/runtime"

// Stats is one app's counters, keyed by name.
type Stats struct {
	Streams   map[string]StreamStats // per source stream
	Rules     map[string]RuleStats
	Sinks     map[string][]SinkStats // per derived stream, its bindings in binding order (the program's sink first)
	Recording RecordingStats
}

// StreamStats are one source stream's counters. Late counts the events that no rule got because they came later than
// the stream's `watermark` bound allows, measured against the newest event before them. An event within the bound can
// still be too late for a rule with a pattern, when the stream had been quiet: RuleStats.ConstructLate counts it, and
// Late does not. Rejected counts the inputs refused at intake: payloads that failed the stream's schema, and events
// dated more than Config.MaxAhead past their arrival.
type StreamStats struct{ Late, AfterDrain, Rejected, Unknown, FlagOverrides, Batches int64 }

// RuleStats are one rule's counters. MatchesHigh and MatchesSkipped count the matches of a rule with a pattern; they
// are 0 for every other rule.
type RuleStats struct {
	// ConstructLate counts the events that their stream took and this rule dropped, because its clock had passed them.
	// The clock of a rule with a pattern goes on while a stream is quiet (`idle after`); an event dated before it is
	// lost for this rule, and so is an alert that needed the event. A rule without a pattern takes each event as it
	// arrives and never counts one.
	//
	// Purged counts the keys forgotten because none of their events came for longer than the rule's `ttl`. A `ttl` is
	// never shorter than a pattern's `within`, so no match that could still complete is lost with its key.
	//
	// KeyErrors counts the events this rule did not get because a part of their partition key was null or not a number.
	//
	// Panics counts faults of the engine itself in this rule: any number but 0 is a bug to report. The key it was
	// handling starts afresh, so a pattern loses the open matches of that key, and only of that key.
	//
	// Suppressed counts the outputs held back by `output first every`. An alert of a pattern that is held back still
	// ends its match and drops others, as one that is sent does.
	//
	// Errored counts, for a rule without a pattern, the events it dropped because its filter or its select failed, for
	// example on a division by zero. For a pattern it counts the events on which a step's condition failed at least
	// once. Such an event is not dropped: it can still start a match or complete another one. An alert lost in a
	// pattern's select is not counted here but in FailedOutputs.
	//
	// OutboxHigh is the most outputs that one event, or one move of the clock, made the rule send on one shard. One
	// move of the clock can complete matches of many keys.
	ConstructLate, Purged, KeyErrors, Panics, Suppressed, Errored, OutboxHigh int64
	// FailedOutputs counts the outputs that were due and could not be made, for example because of a division by zero in
	// the select. For a rule without a pattern, the event that lost its output is counted in Errored too. For a pattern,
	// the match is lost with its alert, and Errored does not count it.
	FailedOutputs int64
	// MatchesHigh is the most matches that any one key has had open at once since the start. It is a number per key and
	// not the size of the rule's state: a million keys with one open match each give 1.
	MatchesHigh int64
	// MatchesSkipped counts the matches that were dropped because another match of their key was accepted first.
	MatchesSkipped int64
}

// SinkStats are one sink binding's counters.
type SinkStats struct {
	Errors    int64
	QueueHigh int
}

// RecordingStats is the app's recording.
type RecordingStats struct {
	Records    int64
	Failed     bool
	FailReason string
}

// statsFrom is the app's slice of the engine's counters, by name; a removed app's rows are zero.
func (a *AppHandle) statsFrom(st runtime.Stats) Stats {
	out := Stats{Streams: map[string]StreamStats{}, Rules: map[string]RuleStats{}, Sinks: map[string][]SinkStats{}}
	id := int(a.id)
	if id < len(st.Streams) {
		for sid, s := range st.Streams[id] {
			if a.plan.Streams[sid].Derived {
				continue
			}
			out.Streams[a.plan.Streams[sid].Schema.Stream()] = StreamStats{Late: s.Late, AfterDrain: s.AfterDrain,
				Rejected: s.Rejected, Unknown: s.Unknown, FlagOverrides: s.FlagOverrides, Batches: s.Batches}
		}
	}
	if id < len(st.Rules) {
		for ri, r := range st.Rules[id] {
			out.Rules[a.plan.Rules[ri].Name] = RuleStats{ConstructLate: r.ConstructLate, Purged: r.Purged,
				KeyErrors: r.KeyErrors, Panics: r.Panics, Suppressed: r.Suppressed, Errored: r.Errored, OutboxHigh: r.OutboxHigh,
				FailedOutputs: r.FailedOutputs, MatchesHigh: r.MatchesHigh, MatchesSkipped: r.MatchesSkipped}
		}
	}
	if id < len(st.Recording) {
		rs := st.Recording[id]
		out.Recording = RecordingStats{Records: rs.Records, Failed: rs.Failed, FailReason: rs.Err}
	}
	for stream, idxs := range a.sinkRows {
		rows := make([]SinkStats, len(idxs))
		for i, bi := range idxs {
			if id < len(st.SinkErrors) && bi < len(st.SinkErrors[id]) {
				rows[i].Errors = st.SinkErrors[id][bi]
			}
			if id < len(st.SinkHigh) && bi < len(st.SinkHigh[id]) {
				rows[i].QueueHigh = st.SinkHigh[id][bi]
			}
		}
		out.Sinks[stream] = rows
	}
	return out
}
