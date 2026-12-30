// Package partition holds one rule's per-key state on one shard (ADR-0006 §2, §3): its instances, the TTL purge and
// its re-arm, the state registry and the timer-derivability invariant. It drives the clock's walk for its rule and
// hands each key's items to the rule body. Pure: no goroutines, no locks, no I/O; one goroutine uses a Rule.
package partition

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
)

// Timer is the clock's timer under this package's name: a package that implements Body but may not import clock writes
// OnTimers with it, and hands the timers on without reading them.
type Timer = clock.Timer

// OpState is a rule body's state for one key (ADR-0006 §2, extended for the derivability invariant).
type OpState interface {
	// Walk yields the state's parts: the Phase-2 snapshot seam.
	Walk(fn func(component, key string, state any))
	// Timers appends every timer this state implies, in any order (ADR-0006 §2(c)).
	Timers(dst []clock.Timer) []clock.Timer
}

// NoTimers is embedded by an OpState that implies no timers (a plain body's): its Timers returns dst unchanged, so a
// package that may not import clock can still implement OpState.
type NoTimers struct{}

// Timers implies nothing.
func (NoTimers) Timers(dst []clock.Timer) []clock.Timer { return dst }

// TimerFree is embedded by a Body whose states imply no timers (a plain body's): OnDiscard and OnPurge do nothing,
// and OnTimers panics, since no timer is scheduled for such a body. A package that may not import clock can still
// implement Body.
type TimerFree struct{}

// OnTimers is a fault: no timer is ever scheduled for such a body, so one reaching it panics, which partition counts
// as the body's panic and resets the key — never dropped in silence.
func (TimerFree) OnTimers(*Instance, []clock.Timer, any) {
	panic("partition: a timer reached a body that holds none") //nolint:forbidigo,lll // PERMANENT reason="a timer reaching a TimerFree body is a fault partition recovers as the body's panic, resetting the key" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
}

// OnDiscard does nothing.
func (TimerFree) OnDiscard(*Instance, []uint64) {}

// OnPurge does nothing: such a body's state has nothing to retract.
func (TimerFree) OnPurge(*Instance) {}

// Body is a rule body's per-key logic. A Body MUST NOT schedule
// clock.TTLPurge, and MUST NOT keep an Instance's clock past OnPurge.
type Body interface {
	// NewState is the key's state at its birth: its first released event, and again after a purge.
	NewState(in *Instance) OpState
	// OnEvent is a released event, after LastActivity and the TTL re-arm.
	OnEvent(in *Instance, e event.Event)
	// OnTimers is a group of inclusive timers, never TTLPurge; tables is the snapshot of the arrival whose walk
	// fired them.
	OnTimers(in *Instance, fires []clock.Timer, tables any)
	// OnDiscard is a group of within-overrun discards.
	OnDiscard(in *Instance, refs []uint64)
	// OnPurge comes just before a TTL purge resets the key (where a changelog window retracts).
	OnPurge(in *Instance)
}

// Key is a partition key (SPEC §4.4): one value per part, in the clause's order. First holds part 1 inline, so
// a single-part key is a plain value and costs no allocation; Rest holds parts 2..n, nil for a single-part key. Rest
// is read-only here: one event's Rest may be shared by several rules' offers, and normalising a float zero part is
// the router's alone.
type Key struct {
	First event.Value
	Rest  []event.Value
}

// Single is the single-part key v.
func Single(v event.Value) Key { return Key{First: v} }

// NumParts is the key's number of parts.
func (k Key) NumParts() int { return 1 + len(k.Rest) }

// Part is part i of the key, from 0.
func (k Key) Part(i int) event.Value {
	if i == 0 {
		return k.First
	}
	return k.Rest[i-1]
}

// Instance is one key of one rule on one shard.
type Instance struct {
	Key   Key             // the first event's key; a float zero part is stored as +0.0
	Clock *clock.Instance // the key's release buffer and timers
	Op    OpState         // nil until birth, and from a purge until rebirth
	// the event time of the key's last released event (on arrival: the largest seen); math.MinInt64 before any
	LastActivity int64
	// how far the event in Body.OnEvent reaches, and meaningful only there. On arrival it is what Offer was given: the
	// earlier of the event's date and its arrival. An event the clock released has waited for its date, so it reaches
	// that date.
	Reached int64

	pending bool // listed for freeing after a purge (once)
}

// Config describes one rule to its partitions.
type Config struct {
	Inputs []int // the stream ids the rule reads
	// per part, the one type of that position (E-PART-003); a key-less rule: {TString}, the pseudo-key ""
	KeyTypes []event.Type
	TTL      int64 // ms, > 0; 0 only for a key-less rule, which is never purged
	Body     Body
	// OnArrival: the body sees each event at Offer, never buffered and never construct-late; exactly one input.
	// Its clock is fed its stream's admission watermark: the runtime's.
	OnArrival bool
}

// Stats are a rule's plain counters on its shard; the runtime sums them on scrape.
type Stats struct {
	ConstructLate uint64
	Purged        uint64
	Panics        uint64 // a body's panics, each of which reset its key
}

// InstanceState is what Rule.Walk yields, as a value, for one instance (component "instance", key its Ordinal in
// decimal), before the instance's OpState parts. Rule.Walk yields the rule clock first (component "clock", key "",
// a clock.RuleState).
type InstanceState struct {
	Key          Key
	LastActivity int64
	Birth        uint64        // the key's place in the walk's order across keys at one instant (clock.Instance.Birth)
	Born         bool          // false before its first released event or timer, and again after a purge
	Events       []event.Event // buffered, in event.Compare order
	Timers       []clock.Timer // pending, in walk order
}

// Rule is one rule's instances on one shard, under one construct clock.
type Rule struct {
	clock    *clock.RuleClock
	keyTypes []event.Type
	ttl      int64
	body     Body
	byKey    map[keyT]*Instance
	byClock  map[*clock.Instance]*Instance
	pending  []*Instance // purged in a walk; freed after it once they hold nothing
	stats    Stats
	tables   any // the snapshot of the walk in progress: what its timers read
	cb       clock.Callbacks
	arrival  bool // Config.OnArrival
}

// keyT is a key as a map key: part 1 in the type's own field, so a single-part lookup allocates nothing, and float keys
// compare with ==, the expression engine's equality: -0.0 and +0.0 are one key. m encodes parts 2..n: per part its kind
// byte, then a string's uvarint length and bytes, an int, timestamp or duration's 8 bytes little-endian, a float's 8
// bits after -0.0 → +0.0, a bool's byte. Injective per rule: each position has one type and strings are
// length-prefixed. A multi-part key allocates its m.
type keyT struct {
	s string
	n int64
	f float64
	b bool
	m string
}

func keyOf(k Key) keyT {
	t := valueKey(k.First)
	if len(k.Rest) > 0 {
		var buf []byte
		for _, v := range k.Rest {
			buf = append(buf, byte(v.Kind))
			switch v.Kind {
			case event.TString:
				buf = binary.AppendUvarint(buf, uint64(len(v.Str)))
				buf = append(buf, v.Str...)
			case event.TInt:
				buf = binary.LittleEndian.AppendUint64(buf, uint64(v.I))
			case event.TTimestamp:
				buf = binary.LittleEndian.AppendUint64(buf, uint64(v.T))
			case event.TDuration:
				buf = binary.LittleEndian.AppendUint64(buf, uint64(v.D))
			case event.TFloat:
				f := v.F
				if f == 0 {
					f = 0 // -0.0 is +0.0
				}
				buf = binary.LittleEndian.AppendUint64(buf, math.Float64bits(f))
			case event.TBool:
				if v.B {
					buf = append(buf, 1)
				} else {
					buf = append(buf, 0)
				}
			}
		}
		t.m = string(buf)
	}
	return t
}

func valueKey(v event.Value) keyT {
	switch v.Kind {
	case event.TString:
		return keyT{s: v.Str}
	case event.TInt:
		return keyT{n: v.I}
	case event.TTimestamp:
		return keyT{n: v.T}
	case event.TDuration:
		return keyT{n: v.D}
	case event.TFloat:
		return keyT{f: v.F}
	case event.TBool:
		return keyT{b: v.B}
	}
	return keyT{}
}

// addSat is a + b for b ≥ 0, saturating at MaxInt64.
func addSat(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

var (
	errNoInputs   = errors.New("partition: a rule reads at least one stream")
	errNoKeyTypes = errors.New("partition: a rule's key has at least one part (a key-less rule: one TString part)")
	errNilBody    = errors.New("partition: a rule needs a body")
	errNegTTL     = errors.New("partition: negative TTL")
)

// NewRule rejects an empty Inputs, an empty KeyTypes or a part type of TInvalid or TObject, a negative TTL and a nil
// Body. A TTL of 0 is
// accepted: the validator guarantees a keyed rule carries one (E-TTL-001), and a key-less rule is never purged.
func NewRule(cfg Config) (*Rule, error) {
	switch {
	case len(cfg.Inputs) == 0:
		return nil, errNoInputs
	case len(cfg.KeyTypes) == 0:
		return nil, errNoKeyTypes
	case slices.ContainsFunc(cfg.KeyTypes, func(t event.Type) bool { return t < event.TString || t >= event.TObject }):
		return nil, fmt.Errorf("partition: key types %v: a part of these types cannot key a partition", cfg.KeyTypes)
	case cfg.TTL < 0:
		return nil, errNegTTL
	case cfg.Body == nil:
		return nil, errNilBody
	case cfg.OnArrival && len(cfg.Inputs) != 1:
		return nil, fmt.Errorf("partition: an on-arrival rule reads exactly one stream, not %d (design s3-2b-1 v2 §3)", len(
			cfg.Inputs))
	}
	r := &Rule{
		clock: clock.NewRuleClock(cfg.Inputs), keyTypes: slices.Clone(cfg.KeyTypes), ttl: cfg.TTL, body: cfg.Body,
		byKey: map[keyT]*Instance{}, byClock: map[*clock.Instance]*Instance{}, arrival: cfg.OnArrival,
	}
	r.cb = clock.Callbacks{OnEvent: r.onEvent, OnTimers: r.onTimers, OnDiscard: r.onDiscard}
	return r, nil
}

// Apply takes one stream's advance without walking; advanced says the rule's construct
// clock moved.
func (r *Rule) Apply(a clock.WMAdvance) (advanced bool) {
	_, advanced = r.clock.ApplyAdvance(a)
	return advanced
}

// Offer buffers e under key, creating the key's instance when it has none. reached is the earlier of e's date and its
// arrival: the body of an on-arrival rule sees it as Instance.Reached, and a rule that buffers its events does not use
// it. It panics on a part count other than the rule's, a null part, a part of another type or a NaN part: the router
// checks first.
func (r *Rule) Offer(key Key, e event.Event, reached int64) (constructLate bool) {
	if key.NumParts() != len(r.keyTypes) {
		panic(fmt.Sprintf("partition: Offer: a key of %d parts for a rule keyed by %d", key.NumParts(), len(r.keyTypes))) //nolint:forbidigo,lll // PERMANENT reason="the router checks the key's part count before Offer; a mismatch is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
	for i, t := range r.keyTypes {
		switch p := key.Part(i); {
		case p.Null:
			panic("partition: Offer: a null key part (the router makes it a per-rule event error)") //nolint:forbidigo,lll // PERMANENT reason="the router makes a null key part a per-rule event error before Offer; one here is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		case p.Kind != t:
			panic(fmt.Sprintf("partition: Offer: a %v key part %d for a rule keyed by %v", p.Kind, i+1, r.keyTypes)) //nolint:forbidigo,lll // PERMANENT reason="the router checks each key part's type before Offer; a mismatch is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		case p.Kind == event.TFloat && p.F != p.F:
			panic("partition: Offer: a NaN key part") //nolint:forbidigo,lll // PERMANENT reason="the router refuses a NaN key part before Offer; one here is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
	}
	k := keyOf(key)
	in, resident := r.byKey[k]
	if !resident {
		if key.First.Kind == event.TFloat && key.First.F == 0 {
			// -0.0 and +0.0 are one key, stored as +0.0, whichever arrives first; Rest is the router's
			key.First.F = 0
		}
		in = &Instance{Key: key, Clock: r.clock.NewInstance(), LastActivity: math.MinInt64}
	}
	if r.arrival {
		if !resident { // in both maps before the body runs, so a panic's reset and free find it
			r.byKey[k] = in
			r.byClock[in.Clock] = in
		}
		r.arrive(in, e, reached)
		return false
	}
	if in.Clock.Buffer(e) {
		r.stats.ConstructLate++
		if !resident {
			r.clock.Free(in.Clock)
		}
		return true
	}
	if !resident {
		r.byKey[k] = in
		r.byClock[in.Clock] = in
	}
	return false
}

// Advance walks everything before the clock, then frees purged keys that hold nothing. tables is the snapshot the
// walk's timers read.
func (r *Rule) Advance(tables any) {
	r.tables = tables
	r.clock.Advance(r.cb)
	r.tables = nil
	r.free()
}

func (r *Rule) onEvent(ci *clock.Instance, e event.Event) {
	in := r.byClock[ci]
	defer r.recoverBody(in)
	if in.Op == nil {
		in.Op = r.body.NewState(in)
	}
	in.LastActivity = e.Ts
	in.Reached = e.Ts
	if r.ttl > 0 {
		ci.Schedule(addSat(e.Ts, r.ttl), clock.TTLPurge, 0)
	}
	r.body.OnEvent(in, e)
}

// arrive is an on-arrival rule's event: never buffered, never
// construct-late; LastActivity is the largest event time seen, and the key's one TTL timer is re-armed from it, however
// far the event reaches: that is never past its date, so a key still outlives an interval its rate limit started there.
func (r *Rule) arrive(in *Instance, e event.Event, reached int64) {
	defer r.recoverBody(in)
	if in.Op == nil {
		in.Op = r.body.NewState(in)
	}
	in.LastActivity = max(in.LastActivity, e.Ts)
	in.Reached = reached
	if r.ttl > 0 {
		in.Clock.Schedule(addSat(in.LastActivity, r.ttl), clock.TTLPurge, 0)
	}
	r.body.OnEvent(in, e)
}

func (r *Rule) onTimers(ci *clock.Instance, fires []clock.Timer) {
	in := r.byClock[ci]
	// A key has one TTL timer, the only strict kind OnTimers receives, so it fires alone in its group.
	if fires[0].Kind == clock.TTLPurge {
		if len(fires) != 1 {
			panic("partition: a TTLPurge grouped with other timers") //nolint:forbidigo,lll // PERMANENT reason="a key has one TTL timer, so a TTLPurge fires alone in its group; a grouped one is a clock fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
		r.stats.Purged++
		r.onPurge(in)
		r.reset(in)
		return
	}
	defer r.recoverBody(in)
	r.body.OnTimers(in, fires, r.tables)
}

func (r *Rule) onDiscard(ci *clock.Instance, refs []uint64) {
	in := r.byClock[ci]
	defer r.recoverBody(in)
	r.body.OnDiscard(in, refs)
}

// onPurge lets the body see a purged key first, with its state and its other timers (where a changelog window
// retracts). A panic there is counted, and the purge still completes.
func (r *Rule) onPurge(in *Instance) {
	defer func() {
		if recover() != nil {
			r.stats.Panics++
		}
	}()
	r.body.OnPurge(in)
}

// recoverBody, deferred around a body call, turns the body's panic into a reset of its key: counted, and the walk
// goes on for every other key. The key's buffered events stay and start it fresh.
func (r *Rule) recoverBody(in *Instance) {
	if recover() != nil {
		r.stats.Panics++
		r.reset(in)
	}
}

// reset drops a key's state and timers, as a purge does (SEMANTICS §9); its buffered events stay and start it fresh,
// and it is freed after the walk if it holds nothing.
func (r *Rule) reset(in *Instance) {
	in.Clock.CancelAll()
	in.Op = nil
	in.LastActivity = math.MinInt64
	if !in.pending {
		in.pending = true
		r.pending = append(r.pending, in)
	}
}

// free drops each purged key that holds nothing; a reborn one leaves the list, one with buffered events stays.
func (r *Rule) free() {
	keep := r.pending[:0]
	for _, in := range r.pending {
		switch {
		case in.Op != nil:
			in.pending = false
		case in.Clock.Empty():
			in.pending = false
			r.clock.Free(in.Clock)
			delete(r.byKey, keyOf(in.Key))
			delete(r.byClock, in.Clock)
		default:
			keep = append(keep, in)
		}
	}
	clear(r.pending[len(keep):])
	r.pending = keep
}

// Clock is the rule's construct clock.
func (r *Rule) Clock() int64 { return r.clock.Clock() }

// Len is the number of resident instances.
func (r *Rule) Len() int { return len(r.byKey) }

// ordered is the resident instances in Ordinal order: a Go map's order never reaches an output.
func (r *Rule) ordered() []*Instance {
	ins := make([]*Instance, 0, len(r.byKey))
	for _, in := range r.byKey {
		ins = append(ins, in)
	}
	slices.SortFunc(ins, func(a, b *Instance) int { return cmp.Compare(a.Clock.Ordinal(), b.Clock.Ordinal()) })
	return ins
}

// Instances calls fn for each resident instance in Ordinal order.
func (r *Rule) Instances(fn func(in *Instance)) {
	for _, in := range r.ordered() {
		fn(in)
	}
}

// Walk yields the rule clock (component "clock", key "", a clock.RuleState), then, for each instance in Ordinal
// order, its InstanceState (component "instance", key its Ordinal in decimal) and its OpState's parts: a
// state-registry holder.
func (r *Rule) Walk(fn func(component, key string, state any)) {
	fn("clock", "", r.clock.State())
	for _, in := range r.ordered() {
		birth, born := in.Clock.Birth()
		// a key-less on-arrival key schedules nothing, so the clock never bears it
		born = born || (r.arrival && in.Op != nil)
		fn("instance", strconv.FormatUint(in.Clock.Ordinal(), 10), InstanceState{
			Key: in.Key, LastActivity: in.LastActivity, Birth: birth, Born: born,
			Events: in.Clock.Events(nil), Timers: in.Clock.Timers(nil),
		})
		if in.Op != nil {
			in.Op.Walk(fn)
		}
	}
}

// CheckTimers checks the derivability invariant: each instance's pending timers equal, as a multiset of (Kind, Due,
// Ref), the TTL timer and its OpState's Timers when born, and nothing when unborn. It names the first difference.
func (r *Rule) CheckTimers() error {
	for _, in := range r.ordered() {
		got := in.Clock.Timers(nil)
		var want []clock.Timer
		if in.Op != nil {
			if r.ttl > 0 {
				want = append(want, clock.Timer{Due: addSat(in.LastActivity, r.ttl), Kind: clock.TTLPurge})
			}
			implied := in.Op.Timers(nil)
			for _, t := range implied {
				if t.Kind == clock.TTLPurge {
					return fmt.Errorf("partition: instance %d: its state implies a TTLPurge, which only partition schedules",
						in.Clock.Ordinal())
				}
			}
			want = append(want, implied...)
		}
		slices.SortFunc(got, cmpTimer)
		slices.SortFunc(want, cmpTimer)
		if !slices.Equal(got, want) {
			return fmt.Errorf("partition: instance %d: pending timers %v, but its state implies %v", in.Clock.Ordinal(), got,
				want)
		}
	}
	return nil
}

func cmpTimer(a, b clock.Timer) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Due, b.Due), cmp.Compare(a.Ref, b.Ref))
}

// Stats are the rule's counters.
func (r *Rule) Stats() Stats { return r.stats }

// Pending is the number of outputs that still wait for time, over every resident key: its pending timers, less the TTL
// timer, which only resets the key, and the discards, which only throw a match away. It is what a drain leaves unfired
// (drained_pending). Cold path.
func (r *Rule) Pending() int {
	n := 0
	for _, in := range r.byKey { // a count: the map's order cannot show
		for _, t := range in.Clock.Timers(nil) {
			if t.Kind != clock.TTLPurge && t.Kind != clock.Discard {
				n++
			}
		}
	}
	return n
}

// Holder is anything with durable state (ADR-0006 §2(b)).
type Holder interface {
	Walk(fn func(component, key string, state any))
}

// Registry lists an app's state holders in registration order.
type Registry struct {
	names   []string
	holders []Holder
}

// Register adds a holder; a duplicate name panics.
func (g *Registry) Register(name string, h Holder) {
	if slices.Contains(g.names, name) {
		panic("partition: Registry.Register: duplicate holder " + strconv.Quote(name)) //nolint:forbidigo,lll // PERMANENT reason="holder names are fixed when the registry is built; a duplicate is a programming fault" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
	g.names = append(g.names, name)
	g.holders = append(g.holders, h)
}

// Walk yields every holder's state, holders in registration order.
func (g *Registry) Walk(fn func(holder, component, key string, state any)) {
	for i, h := range g.holders {
		name := g.names[i]
		h.Walk(func(component, key string, state any) { fn(name, component, key, state) })
	}
}
