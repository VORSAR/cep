package runtime

import (
	"math"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/table"
	"github.com/vorsar/cep/internal/text"
)

// Ingest is one app's ingest arithmetic, used by one goroutine: the live router, or the playback driver (owner,
// S3.2a-2's plan check; design §1). It is pure: no goroutines, no clock reads.
type Ingest struct {
	specs   []clock.StreamSpec
	reg     *clock.StreamRegistry
	set     *table.Set
	seq     []uint64
	vnow    int64
	virtual bool
	stamp   int64 // the monotone wall stamp of arrivals and ticks (design s3-2b-1 v2 §4, review F7)
	buf     []clock.WMAdvance
	counts  []streamCounts // per stream (design s3-2b-2 §6)
	flags   []int          // per stream: its declared text_invisibles slot, or -1; nil: none known (break-it B1)
}

// streamCounts are one stream's intake counters the ingest step keeps, live and in replay alike.
type streamCounts struct {
	rejected, unknown, overrides int64
}

// NewIngest: start is the deployment's start (wall ms); virtual is playback's fixture mode (the virtual floor after
// every admitted event). A nil set means no tables. The set may be shared with its owner: Ingest only takes snapshots.
// Live and in a recording the stamp starts at start, so no arrival or tick falls below it (review F5, MUST 15); a
// fixture's stamps are its events' times.
func NewIngest(specs []clock.StreamSpec, start int64, set *table.Set, virtual bool) *Ingest {
	if set == nil {
		set = table.NewSet(nil)
	}
	stamp := start
	if virtual {
		stamp = math.MinInt64
	}
	return &Ingest{
		specs: specs, reg: clock.NewStreamRegistry(specs, start), set: set, seq: make([]uint64, len(specs)),
		vnow: math.MinInt64, virtual: virtual, stamp: stamp, counts: make([]streamCounts, len(specs)),
	}
}

// Event stamps e (Seq per stream from 1, a stream-late event included; Tables = the current snapshot; the
// invisible-character flag, computed here and nowhere else: design s3-2b-2 §5, MUST 7), counts its decode report (an
// unknown key, a payload's own text_invisibles: §6), then judges it with the registry; arrival is first raised to the
// last stamp, as the router's is. The advances are its own stream's, then (virtual) the virtual floors; valid until
// the next call.
func (ig *Ingest) Event(e *event.Event, arrival int64, info event.Decoded) (late bool, advances []clock.WMAdvance) {
	ig.stamp = max(ig.stamp, arrival)
	arrival = ig.stamp
	c := &ig.counts[e.StreamID]
	c.unknown += int64(info.Unknown)
	if info.Reserved {
		c.overrides++
	}
	e.Invisibles = text.IngestFlags(e.Values)
	// a declared slot holds the engine's flag, so a key on it is the flag
	if ig.flags != nil && ig.flags[e.StreamID] >= 0 {
		e.Values[ig.flags[e.StreamID]] = event.Value{Kind: event.TBool, B: e.Invisibles}
	}
	ig.seq[e.StreamID]++
	e.Seq = ig.seq[e.StreamID]
	e.Tables = ig.set.Snapshot()
	late, a := ig.reg.ObserveEvent(e.StreamID, e.Ts, arrival)
	ig.buf = ig.buf[:0]
	if late {
		return true, ig.buf
	}
	if a.Moved {
		ig.buf = append(ig.buf, a)
	}
	if ig.virtual {
		ig.vnow = max(ig.vnow, e.Ts)
		ig.buf = ig.reg.ObserveVirtual(ig.vnow, ig.buf)
	}
	return false, ig.buf
}

// Reject is a payload that failed its stream's schema (owner Q1 of S3.2b-2; design §6, MUST 8): it raises the stamp,
// as an arrival does, and is counted; it takes no Seq, reaches no clock and no rule.
func (ig *Ingest) Reject(stream int, arrival int64) {
	ig.stamp = max(ig.stamp, arrival)
	ig.counts[stream].rejected++
}

// Tick is a live idle tick (ObserveTick).
func (ig *Ingest) Tick(now int64) []clock.WMAdvance {
	ig.stamp = max(ig.stamp, now)
	ig.buf = ig.reg.ObserveTick(ig.stamp, ig.buf[:0])
	return ig.buf
}

// Drain is the registry's Drain: one past the largest admitted event time.
func (ig *Ingest) Drain() []clock.WMAdvance {
	ig.buf = ig.reg.Drain(ig.buf[:0])
	return ig.buf
}

// End is the end of input: every contribution to +∞.
func (ig *Ingest) End() []clock.WMAdvance {
	ig.buf = ig.reg.EndOfInput(ig.buf[:0])
	return ig.buf
}

// Snapshot is the current table snapshot: what a walk this step triggers reads (owner D5 of S3.2a-1).
func (ig *Ingest) Snapshot() *table.Snapshot { return ig.set.Snapshot() }

// Registry is the app's stream registry.
func (ig *Ingest) Registry() *clock.StreamRegistry { return ig.reg }

// Walk yields the Seq counters (component "seq", key the stream name), in declaration order: a state holder.
func (ig *Ingest) Walk(fn func(component, key string, state any)) {
	for i, s := range ig.specs {
		fn("seq", s.Name, ig.seq[i])
	}
}

// withFlagSlots records each stream's declared text_invisibles slot (break-it B1): the ingest step writes the engine's
// flag there, so whatever reads the slot — a partition key, the recording's omission — sees the one flag, live and in
// replay alike.
func (ig *Ingest) withFlagSlots(schemas []event.Schema) *Ingest {
	ig.flags = make([]int, len(schemas))
	for sid, sch := range schemas {
		ig.flags[sid] = -1
		for i := range sch.NumAttrs() {
			if sch.Attr(i).Name == event.InvisiblesAttr {
				ig.flags[sid] = i
			}
		}
	}
	return ig
}
