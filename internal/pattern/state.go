package pattern

import (
	"math"

	"github.com/vorsar/cep/internal/event"
)

// State is what one key holds of the rule. Program.NewState makes it: the zero State is not one.
type State struct {
	p    *Program   // the program that made it
	live []*partial // the open matches in the order they started, which is also the order of their start numbers
	next uint64     // the start number of the next match; the first is 1, and none is given twice
	done bool       // a match of a `once` rule was accepted: the key starts and completes no other
}

// NewState is the state of a key that has seen no event.
func (p *Program) NewState() State { return State{p: p, next: 1} }

// partial is one open match of a key: some of its steps have their event, and it waits for the next one. While it is
// open the key's clock holds one timer for it, the Discard at its limit, under its start number.
type partial struct {
	anchor   Order         // the event that started it
	last     Order         // the last event it took
	caps     []event.Event // by slot, one for each slot of the Config; no stored event holds its tables
	nextStep int           // the step it waits for; the number of steps when it has them all
	spawn    uint64        // its start number
	ready    bool          // it has every step, and its Discard is cancelled; never true when a call has returned
	marked   bool          // this call releases it; never true when the call has returned
}

// limit is the last instant at which m may take an event: Within after its start.
func (p *Program) limit(m *partial) int64 { return addSat(m.anchor.Ts, p.cfg.Within) }

// take stores e in slot as the event of the step m waits for. The stored copy lets go of the tables that came with
// e: a condition reads the tables of the event being handled, never those of an earlier one, and a match that kept
// them would keep the whole snapshot in memory. e itself stays as it is, since other rules read it.
func (m *partial) take(slot int, e event.Event) {
	e.Tables = nil
	m.caps[slot] = e
	m.last = orderOf(&e)
	m.nextStep++
}

// Order is an event's place in the order of events (event.Compare).
type Order struct {
	Ts       int64
	StreamID int
	Seq      uint64
}

// after says whether o comes later than other. event.Compare alone knows the order.
func (o Order) after(other Order) bool {
	a := event.Event{Ts: o.Ts, StreamID: o.StreamID, Seq: o.Seq}
	b := event.Event{Ts: other.Ts, StreamID: other.StreamID, Seq: other.Seq}
	return event.Compare(&a, &b) > 0
}

func orderOf(e *event.Event) Order { return Order{Ts: e.Ts, StreamID: e.StreamID, Seq: e.Seq} }

// addSat is a + b for b >= 0, saturating at MaxInt64: the clock is past that instant at the end of time only.
func addSat(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
