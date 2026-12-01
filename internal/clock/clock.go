// Package clock is the engine's one clock service (ADR-0004 as annotated at S3.1-1): the per-app stream registry,
// written by ingest or the playback driver, and the per-rule construct clock, shared by the rule's keys on one
// shard, with each key's release buffer and timers. RuleClock.Advance walks pending work forward in event time —
// the only place that order exists. All times are int64 milliseconds; no time.Time and no clock read appear here.
// Design: docs/sprints/s3-1-1-design.md (v2).
package clock

import (
	"math"

	"github.com/vorsar/cep/internal/event"
)

// StreamSpec describes one stream to the registry; its id is its index (SPEC §6.4's declaration order).
type StreamSpec struct {
	Name      string
	Delay     int64 // d_s, ms: the watermark bound
	IdleAfter int64 // ms; 0: the stream declares no idleness and never goes quiet
	Derived   bool  // a rule's output: punctuations only (v0.1 routes none)
}

// WMAdvance is one stream's new contribution to the rule clocks that read it. The zero value is no advance.
type WMAdvance struct {
	StreamID     int
	Contribution int64
	Moved        bool
}

// saturatingSub is a − b, saturating at the int64 bounds.
func saturatingSub(a, b int64) int64 {
	if b > 0 && a < math.MinInt64+b {
		return math.MinInt64
	}
	if b < 0 && a > math.MaxInt64+b {
		return math.MaxInt64
	}
	return a - b
}

// saturatingAdd is a + b, saturating at the int64 bounds.
func saturatingAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

type stream struct {
	spec        StreamSpec
	maxTs       int64 // the largest event time admitted
	adm         int64 // admission watermark: maxTs − d
	lastTs      int64 // own last event time (the deployment's start before any event)
	lastArrival int64 // that event's intake stamp
	floor       int64 // live: the quiet floor
	vfloor      int64 // playback: the virtual floor
	punct       int64 // derived: the latest punctuation
	drain       int64 // Stop's drain: one past the largest admitted event time (owner D1 of S3.2a-1)
	ended       bool
	contrib     int64
}

// StreamRegistry holds every stream's admission watermark, floors and contribution. Every quantity only rises, so a
// contribution never falls.
type StreamRegistry struct {
	streams []stream
}

// NewStreamRegistry registers the streams in declaration order; start is the deployment's start (wall ms).
func NewStreamRegistry(specs []StreamSpec, start int64) *StreamRegistry {
	r := &StreamRegistry{streams: make([]stream, len(specs))}
	for i, sp := range specs {
		r.streams[i] = stream{
			spec: sp, maxTs: math.MinInt64, adm: math.MinInt64, lastTs: start, lastArrival: start,
			floor: math.MinInt64, vfloor: math.MinInt64, punct: math.MinInt64, drain: math.MinInt64,
			contrib: math.MinInt64,
		}
	}
	return r
}

// raise recomputes a stream's contribution and reports the advance when it rose.
func (r *StreamRegistry) raise(sid int) WMAdvance {
	s := &r.streams[sid]
	c := max(s.adm, s.floor, s.vfloor, s.punct, s.drain)
	if s.ended {
		c = math.MaxInt64
	}
	if c <= s.contrib {
		return WMAdvance{}
	}
	s.contrib = c
	return WMAdvance{StreamID: sid, Contribution: c, Moved: true}
}

// ObserveEvent judges an event's stream lateness and moves its stream's watermark; arrival is its intake stamp.
// A stream-late event (ts < the admission watermark before it, strictly) moves nothing but its arrival time.
func (r *StreamRegistry) ObserveEvent(sid int, ts, arrival int64) (streamLate bool, advance WMAdvance) {
	s := &r.streams[sid]
	s.lastArrival = arrival
	if ts < s.adm {
		return true, WMAdvance{}
	}
	s.maxTs = max(s.maxTs, ts)
	s.lastTs = s.maxTs
	s.adm = max(s.adm, saturatingSub(s.maxTs, s.spec.Delay))
	return false, r.raise(sid)
}

// ObserveTick moves every quiet stream's floor to its own last event time plus the wall time since that event
// arrived, minus its bound (live; owner D3, D5). A stream is quiet once IdleAfter has elapsed since its last arrival.
func (r *StreamRegistry) ObserveTick(now int64, buf []WMAdvance) []WMAdvance {
	for sid := range r.streams {
		s := &r.streams[sid]
		if s.spec.Derived || s.spec.IdleAfter <= 0 {
			continue
		}
		elapsed := saturatingSub(now, s.lastArrival)
		if elapsed < s.spec.IdleAfter {
			continue
		}
		s.floor = max(s.floor, saturatingSub(saturatingAdd(s.lastTs, elapsed), s.spec.Delay))
		if a := r.raise(sid); a.Moved {
			buf = append(buf, a)
		}
	}
	return buf
}

// ObserveVirtual raises every source stream's virtual floor to now − d_s (playback; ADR-0004: every stream).
func (r *StreamRegistry) ObserveVirtual(now int64, buf []WMAdvance) []WMAdvance {
	for sid := range r.streams {
		s := &r.streams[sid]
		if s.spec.Derived {
			continue
		}
		s.vfloor = max(s.vfloor, saturatingSub(now, s.spec.Delay))
		if a := r.raise(sid); a.Moved {
			buf = append(buf, a)
		}
	}
	return buf
}

// ObservePunctuation records a derived stream's punctuation.
func (r *StreamRegistry) ObservePunctuation(sid int, w int64) WMAdvance {
	s := &r.streams[sid]
	s.punct = max(s.punct, w)
	return r.raise(sid)
}

// EndOfInput raises every contribution to +∞.
func (r *StreamRegistry) EndOfInput(buf []WMAdvance) []WMAdvance {
	for sid := range r.streams {
		r.streams[sid].ended = true
		if a := r.raise(sid); a.Moved {
			buf = append(buf, a)
		}
	}
	return buf
}

// Contribution is a stream's current contribution.
func (r *StreamRegistry) Contribution(sid int) int64 { return r.streams[sid].contrib }

// Admission is a stream's admission watermark: max(own admitted event times) − d, moved by nothing else (SEMANTICS
// §2.1). An on-arrival rule's keys expire on it (owner D1 of S3.2b-1).
func (r *StreamRegistry) Admission(sid int) int64 { return r.streams[sid].adm }

// Drain raises every stream's contribution to one past the largest event time admitted on any of the app's streams
// (ADR-0012 §3's Stop under owner D1 of S3.2a-1: that instant is complete once the sources are stopped, so it
// finalizes; any deadline after it stays unfired). Nothing admitted: no advance.
func (r *StreamRegistry) Drain(buf []WMAdvance) []WMAdvance {
	m := int64(math.MinInt64)
	for i := range r.streams {
		m = max(m, r.streams[i].maxTs)
	}
	if m == math.MinInt64 {
		return buf
	}
	to := saturatingAdd(m, 1)
	for sid := range r.streams {
		r.streams[sid].drain = max(r.streams[sid].drain, to)
		if a := r.raise(sid); a.Moved {
			buf = append(buf, a)
		}
	}
	return buf
}

// StreamState is one stream's registry state, as Walk yields it (ADR-0006 §2(b); design note s3-2a-1 §4.2).
type StreamState struct {
	MaxTs        int64 // the largest admitted event time
	Admission    int64 // the admission watermark
	LastTs       int64 // its own last event time (the deployment's start before any)
	LastArrival  int64 // that event's intake stamp
	Floor        int64 // live: the quiet floor
	VirtualFloor int64 // playback: the virtual floor
	Punctuation  int64 // derived: the latest punctuation
	Drain        int64 // Stop's drain level
	Contribution int64
	Ended        bool
}

// Walk yields each stream's state, component "stream" and key its name, in declaration order: the registry is a
// state holder (ADR-0006 §2(b); design note s3-2a-1 §4.2).
func (r *StreamRegistry) Walk(fn func(component, key string, state any)) {
	for i := range r.streams {
		s := &r.streams[i]
		fn("stream", s.spec.Name, StreamState{
			MaxTs: s.maxTs, Admission: s.adm, LastTs: s.lastTs, LastArrival: s.lastArrival, Floor: s.floor,
			VirtualFloor: s.vfloor, Punctuation: s.punct, Drain: s.drain, Contribution: s.contrib, Ended: s.ended,
		})
	}
}

// TimerKind names a timer; for one key at one instant the inclusive kinds fire in this order.
type TimerKind uint8

// The timer kinds. TTLPurge and Discard are strict: they fire once the clock is past their due.
const (
	Completion TimerKind = iota + 1
	CronClose
	DelayDue
	BatchClose
	TTLPurge
	Discard
)

func (k TimerKind) strict() bool { return k == TTLPurge || k == Discard }

// Timer is one timer that fired.
type Timer struct {
	Due  int64
	Kind TimerKind
	Ref  uint64
}

// Callbacks receive the walk's items in order. A nil callback ignores its items.
type Callbacks struct {
	OnEvent   func(in *Instance, e event.Event)
	OnTimers  func(in *Instance, fires []Timer)
	OnDiscard func(in *Instance, refs []uint64)
}
