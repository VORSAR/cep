// Package clock is the engine's one clock service (ADR-0004 as annotated): the per-app stream registry,
// written by ingest or the playback driver, and the per-rule construct clock, shared by the rule's keys on one
// shard, with each key's release buffer and timers. RuleClock.Advance walks pending work forward in event time —
// the only place that order exists. All times are int64 milliseconds; no time.Time and no clock read appear here.
package clock

import (
	"math"

	"github.com/vorsar/cep/internal/event"
)

// StreamSpec describes one stream to the registry; its id is its index (SPEC §6.4's declaration order).
type StreamSpec struct {
	Name      string
	Delay     int64 // d_s, ms: the watermark bound; an event that arrives within it of its own time is never late
	IdleAfter int64 // ms without the stream's time moving forward; 0: it declares no idleness and never goes quiet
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
	spec    StreamSpec
	maxTs   int64 // the largest event time admitted, dated ahead of its arrival or not; −∞ before any. The drain passes it
	adm     int64 // admission watermark: lastTs − d; −∞ before any event
	lastTs  int64 // the stream's time: the largest min(event time, arrival) admitted (the start before any event)
	movedAt int64 // the intake stamp of the event that last moved lastTs forward (the start before any event)
	floor   int64 // live: the quiet floor
	vfloor  int64 // playback: the virtual floor
	punct   int64 // derived: the latest punctuation
	drain   int64 // Stop's drain: one past the largest admitted event time
	ended   bool
	contrib int64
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
			spec: sp, maxTs: math.MinInt64, adm: math.MinInt64, lastTs: start, movedAt: start,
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

// ObserveEvent judges an event's stream lateness and moves its stream's time and watermark; arrival is its intake
// stamp. An event reaches its own time and at most its arrival, so one dated ahead takes the stream no further than an
// event on time would: an event that arrives within d of its own time is never late, whatever date another carries.
// Only an admitted event that reaches further than every one before it moves anything; a stream's first always does. A
// stream-late event (ts < the admission watermark before it, strictly) and one that reaches no further leave the stream
// as it was, its quiet period included: a source stuck on one timestamp, or replaying old records, still goes quiet.
// What is compared is how far each event reaches and not its date: by date, every correct event after one dated ahead
// would count as moving nothing, and the stream would go quiet although its source is sending.
func (r *StreamRegistry) ObserveEvent(sid int, ts, arrival int64) (streamLate bool, advance WMAdvance) {
	s := &r.streams[sid]
	if ts < s.adm {
		return true, WMAdvance{}
	}
	first := s.maxTs == math.MinInt64
	s.maxTs = max(s.maxTs, ts)
	reached := min(ts, arrival)
	if !first && reached <= s.lastTs {
		return false, WMAdvance{}
	}
	s.lastTs, s.movedAt = reached, arrival
	s.adm = saturatingSub(reached, s.spec.Delay)
	return false, r.raise(sid)
}

// ObserveTick moves every quiet stream's floor (live) to an estimate of its source's time, minus its bound. The
// estimate is the stream's own time plus the wall time since the event that reached it arrived: a source behind real
// time keeps its lag, so its next events are not late. A stream's time is never past the arrival that reached it, so
// the estimate is never past now: a source ahead of real time keeps no lead, and its floor does not pass the events
// that follow on time. A stream is quiet once nothing has moved its time forward for IdleAfter, whatever else has
// arrived.
func (r *StreamRegistry) ObserveTick(now int64, buf []WMAdvance) []WMAdvance {
	for sid := range r.streams {
		s := &r.streams[sid]
		if s.spec.Derived || s.spec.IdleAfter <= 0 {
			continue
		}
		elapsed := saturatingSub(now, s.movedAt)
		if elapsed < s.spec.IdleAfter {
			continue
		}
		estimate := s.lastTs + elapsed // at most now, so it cannot overflow
		s.floor = max(s.floor, saturatingSub(estimate, s.spec.Delay))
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

// Admission is a stream's admission watermark: the largest min(event time, arrival) of its own admitted events, less d,
// moved by nothing else (SEMANTICS §2.1). An on-arrival rule's keys expire on it.
func (r *StreamRegistry) Admission(sid int) int64 { return r.streams[sid].adm }

// Drain raises every stream's contribution to one past the largest event time admitted on any of the app's streams
// (ADR-0012 §3's Stop: the largest admitted instant is complete once the sources are stopped, and the clock one past
// it finalizes it; any deadline after it stays unfired). An event dated ahead of its arrival counts with its own date,
// so its rules are given it before the app stops. Nothing admitted: no advance.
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

// StreamState is one stream's registry state, as Walk yields it (ADR-0006 §2(b)).
type StreamState struct {
	MaxTs        int64 // the largest admitted event time, dated ahead of its arrival or not
	Admission    int64 // the admission watermark: LastTs less the stream's bound (−∞ before any event)
	LastTs       int64 // the stream's time: the largest min(event time, arrival) admitted (the start before any event)
	LastArrival  int64 // the intake stamp of the event that last moved LastTs forward, not of every arrival
	Floor        int64 // live: the quiet floor
	VirtualFloor int64 // playback: the virtual floor
	Punctuation  int64 // derived: the latest punctuation
	Drain        int64 // Stop's drain level
	Contribution int64
	Ended        bool
}

// Walk yields each stream's state, component "stream" and key its name, in declaration order: the registry is a
// state holder (ADR-0006 §2(b)).
func (r *StreamRegistry) Walk(fn func(component, key string, state any)) {
	for i := range r.streams {
		s := &r.streams[i]
		fn("stream", s.spec.Name, StreamState{
			MaxTs: s.maxTs, Admission: s.adm, LastTs: s.lastTs, LastArrival: s.movedAt, Floor: s.floor,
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
