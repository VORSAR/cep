// Package pattern matches one rule's sequence of steps over one key at a time (SEMANTICS §6). Plan hands New one rule's
// Config with its conditions compiled; the Program that New returns serves one rule on one shard, and each of the
// rule's keys has a State of its own. Pure: no goroutines, no locks, no I/O; one goroutine uses a Program and its
// States.
package pattern

import (
	"fmt"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
)

// Step is one event the pattern waits for.
type Step struct {
	Stream int       // the id of the stream it reads
	Slot   int       // the slot its event is captured in, and through which conditions read it
	Filter expr.Expr // the condition its event meets; it reads that event and earlier steps; nil: every event
}

// Absence is an event that must not come: one that meets the condition while its time runs defeats the match.
type Absence struct {
	Stream int       // the id of the stream it reads
	Slot   int       // the slot its own condition reads the event through; nothing is captured in it
	Filter expr.Expr // the condition that makes an event count; it reads that event and the first step; nil: every event
	For    int64     // ms from the match's start, end included; > 0
}

// Config is one rule's pattern with its names resolved and its conditions compiled. An expression may keep memory from
// one evaluation to the next, so a Config is for one Program: another shard's Program needs a Config compiled anew.
type Config struct {
	Steps    []Step    // at least one, in the order they are written
	Absences []Absence // in the order they are written; may be empty
	Within   int64     // ms from the match's start to its last step, end included; > 0
	Once     bool      // a key alerts once; false (`every`): matching goes on after an alert
	Slots    int       // len(Steps) + len(Absences): each has a slot of its own, from 0
}

// Match is a completed match. It is lent to Out, and Captures is emptied after Out has returned: Out copies what it
// keeps.
type Match struct {
	Start    int64         // the time of the first captured event
	End      int64         // the time of the last captured event or the end of the longest absence, the later of the two
	Captures []event.Event // by slot; the slot of an absence holds the zero event
}

// Out makes the output of a match. true: it was made, even if a rate limit then holds it back. false: it could not be
// made, and this match alone is lost.
type Out func(m Match) bool

// Stats are a Program's counters since New. All but MatchesHigh are sums over its keys.
type Stats struct {
	FailedConditions uint64 // evaluations of a condition that returned an error
	Errored          uint64 // events on which at least one evaluation returned an error

	// MatchesHigh is the most matches that one key had open at once. It says nothing of the size of the state: with a
	// million keys that hold one match each it is 1. A match counts from its start, also one that is complete with it.
	MatchesHigh uint64

	// MatchesSkipped are the open matches dropped because another match of their key was accepted, also those that the
	// same event had completed. A match that ran out of time or whose output could not be made is not one of them.
	MatchesSkipped uint64
}

// OnEvent takes a released event of the key that s and ck belong to; tables is where a condition reads its tables. The
// caller's clock hands over a key's events in their order and discards an open match before it releases an event past
// the match's limit.
//
// The open matches come first: each may take the event for the step it waits for. Those that are complete with it go
// to out, the oldest first, until one is accepted; it drops every match that started at or before this event. When none
// is accepted, the event may start a match, also after an output that could not be made. A key whose one match of a
// `once` rule was accepted ignores every event.
func (p *Program) OnEvent(s *State, ck *clock.Instance, e event.Event, tables expr.Row, out Out) {
	if s.done {
		return
	}
	p.row.Row, p.row.cur = tables, e
	defer p.letGo()
	p.advance(s, ck)
	if !p.offerReady(s, out) {
		p.start(s, ck, out)
	}
	s.release(ck)
}

// OnTimers takes a group of the key's timers that fired together and are no discards. The program schedules none, so
// one that reaches it is a fault and panics: partition counts the panic and resets the key, and the timer is never
// dropped in silence.
func (p *Program) OnTimers(s *State, ck *clock.Instance, fires []clock.Timer, out Out) {
	panic("pattern: OnTimers: a timer that is no discard, and the program schedules none") //nolint:forbidigo,lll // PERMANENT reason="a timer the program did not schedule is a fault partition recovers as the body's panic, resetting the key" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
}

// OnDiscard drops the key's matches whose Within has passed. refs are their start numbers, in ascending order. A match
// that leaves in another way cancels its discard. So a discard without its open match is a fault and panics: the state
// and the clock disagree, and an alert may be missing.
func (p *Program) OnDiscard(s *State, ck *clock.Instance, refs []uint64) {
	i := 0
	for _, ref := range refs {
		for i < len(s.live) && s.live[i].spawn < ref {
			i++
		}
		if i == len(s.live) || s.live[i].spawn != ref {
			panic(fmt.Sprintf("pattern: OnDiscard: a discard without its open match, start number %d", ref)) //nolint:forbidigo,lll // PERMANENT reason="a timer without its match is a fault partition recovers as the body's panic, resetting the key; passing over it would hide a lost alert" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1a
		}
		s.live[i].marked = true
		i++
	}
	s.release(ck)
}

// Stats is a copy of the program's counters.
func (p *Program) Stats() Stats { return p.stats }
