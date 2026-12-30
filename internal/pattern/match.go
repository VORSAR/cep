package pattern

import (
	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
)

// row is what a condition reads: the event it is asked about through its own slot, and the captures of one match
// through theirs.
type row struct {
	expr.Row               // the tables of the event being handled: Table comes from here
	caps     []event.Event // the match's captures, by slot; nil while the first step's condition runs
	cur      event.Event   // the event being handled
	curSlot  int           // the slot that cur is read through
}

// at is the event in slot. A slot that holds no event for this condition is one the validator refuses.
func (r *row) at(slot int) *event.Event {
	if slot == r.curSlot {
		return &r.cur
	}
	return &r.caps[slot]
}

func (r *row) Value(slot, attr int) event.Value { return r.at(slot).Values[attr] }
func (r *row) Invisibles(slot int) bool         { return r.at(slot).Invisibles }
func (r *row) Event(slot int) event.Event       { return *r.at(slot) }

// letGo ends an OnEvent, also one that panics: the program keeps nothing of the event, of the tables or of a match, so
// the next call, which may be another key's, finds nothing of this one.
func (p *Program) letGo() {
	p.row = row{}
	clear(p.ready)
	p.ready = p.ready[:0]
	p.errored = false
}

// meets says whether st takes the event being handled, with caps as the match's captures. Only a yes takes it: a null
// does not, and neither does a condition that fails, which is counted.
func (p *Program) meets(st *Step, caps []event.Event) bool {
	if st.Stream != p.row.cur.StreamID {
		return false
	}
	if st.Filter == nil {
		return true
	}
	p.row.caps, p.row.curSlot = caps, st.Slot
	v, err := st.Filter.Eval(&p.row)
	if err != nil {
		p.countFailure()
		return false
	}
	return !v.Null && v.B
}

// countFailure counts a condition that returned an error, and its event the first time one does.
func (p *Program) countFailure() {
	p.stats.FailedConditions++
	if !p.errored {
		p.errored = true
		p.stats.Errored++
	}
}

// advance offers the event to every open match, the oldest first, for the one step it waits for. A match that takes its
// last event is ready: its Discard is cancelled at once, whatever becomes of its output.
//
// The clock discards a match past its limit before it releases a later event. One that is still here has lost its
// discard, so the state and the clock disagree and an alert may be missing: that is a fault, for any event.
func (p *Program) advance(s *State, ck *clock.Instance) {
	for _, m := range s.open() {
		if p.row.cur.Ts > p.limit(m) {
			panic("pattern: OnEvent: an open match is past its limit, so its discard was lost") //nolint:forbidigo,lll // PERMANENT reason="a lost timer is a fault partition recovers as the body's panic, resetting the key; passing over it would hide a lost alert" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
		}
		st := &p.cfg.Steps[m.nextStep]
		if !p.meets(st, m.caps) {
			continue
		}
		m.take(st.Slot, p.row.cur)
		if m.nextStep == len(p.cfg.Steps) {
			ck.Cancel(clock.Discard, m.spawn)
			m.ready = true
			p.ready = append(p.ready, m)
		}
	}
}

// offerReady hands the ready matches to out, the oldest first, and says whether one was accepted. That one drops the
// ready matches behind it, since each of them started before this event, so none of them is offered.
func (p *Program) offerReady(s *State, out Out) bool {
	for _, m := range p.ready {
		if p.offer(s, m, out) {
			return true
		}
	}
	return false
}

// offer hands a ready match to out. An output that cannot be made costs this match and nothing else. When the output is
// made, the match is accepted: every open match that started at or before its last event is dropped with it, and with
// Once every open match there is, and the key is done. Those are the skipped ones: neither the match itself nor one
// before it whose output could not be made is open any more.
func (p *Program) offer(s *State, m *partial, out Out) bool {
	s.mark(m)
	if !out(Match{Start: m.anchor.Ts, End: m.last.Ts, Captures: m.caps}) {
		return false
	}
	s.done = p.cfg.Once
	for _, open := range s.open() {
		if !open.marked && (p.cfg.Once || !open.anchor.after(m.last)) {
			s.mark(open)
			p.stats.MatchesSkipped++
		}
	}
	return true
}

// start opens a match when the event meets the first step's condition. With more steps to come the match waits, and its
// Discard is scheduled. With one step it is ready at once and holds no timer.
//
// The key's open matches are counted here, the new one with them, since only a start makes them more. One that this
// call releases, because its output could not be made on this event, is no longer open.
func (p *Program) start(s *State, ck *clock.Instance, out Out) {
	first := &p.cfg.Steps[0]
	if !p.meets(first, nil) {
		return
	}
	m := &partial{anchor: orderOf(&p.row.cur), caps: make([]event.Event, p.cfg.Slots), spawn: s.next}
	s.next++
	m.take(first.Slot, p.row.cur)
	s.live = append(s.live, m)
	p.stats.MatchesHigh = max(p.stats.MatchesHigh, uint64(len(s.open())-s.marks))
	if m.nextStep == len(p.cfg.Steps) {
		m.ready = true
		p.offer(s, m, out)
		return
	}
	ck.Schedule(p.limit(m), clock.Discard, m.spawn)
}

// release lets go of the marked matches and keeps the others in their order. The oldest leave first when their time is
// over, one after the other, so those at the front only move head on, and no match behind them is moved or looked at.
//
// A marked match behind an open one takes a compaction. So does a list with as many empty places at its front as open
// matches: that moves no more matches than have left since the last one, and the list stays within twice their number.
// The room of its largest moment stays the key's until the key is purged; the matches and their events do not.
func (s *State) release(ck *clock.Instance) {
	for s.marks > 0 && s.live[s.head].marked {
		s.free(s.live[s.head], ck)
		s.live[s.head] = nil
		s.head++
	}
	if s.marks > 0 || s.head > 0 && s.head >= len(s.open()) {
		s.compact(ck)
	}
}

// compact frees the matches that are still marked and moves the open ones to the start of the list, in one pass.
func (s *State) compact(ck *clock.Instance) {
	kept := s.live[:0]
	for _, m := range s.open() {
		if m.marked {
			s.free(m, ck)
			continue
		}
		kept = append(kept, m)
	}
	clear(s.live[len(kept):])
	s.live, s.head = kept, 0
}

// free cancels the timer of a marked match that still waited for a step, and empties its captures: they were lent to
// out and to Walk, and whoever still has them would keep the events in memory.
func (s *State) free(m *partial, ck *clock.Instance) {
	if !m.ready {
		ck.Cancel(clock.Discard, m.spawn)
	}
	clear(m.caps)
	s.marks--
}
