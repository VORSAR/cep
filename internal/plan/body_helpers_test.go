package plan

// The helpers of the body's internal tests: an event, typed nulls and a built body over the test app.

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
)

// boEvent is an event of S at boT0: k "a", n 7, x, f 2.5, flag, ts.
func boEvent(x, flag event.Value) event.Event {
	return event.Event{StreamID: 0, Ts: boT0, Values: []event.Value{{Kind: event.TString, Str: "a"}, {Kind: event.TInt, I: 7}, x,
		{Kind: event.TFloat, F: 2.5}, flag, {Kind: event.TTimestamp, T: boT0}}}
}

func boNullInt() event.Value  { return event.Value{Kind: event.TInt, Null: true} }
func boNullBool() event.Value { return event.Value{Kind: event.TBool, Null: true} }

// boBody is rule name's body built by Build from boApp, with a born instance, emitting into emit.
func boBody(tb testing.TB, name string, emit func(event.Event)) (partition.Body, *partition.Instance) {
	tb.Helper()
	p, err := Build(boApp())
	if err != nil {
		tb.Fatalf("Build: %v", err)
	}
	for _, r := range p.Rules {
		if r.Name == name {
			b := r.NewBody(emit)
			in := &partition.Instance{Key: partition.Single(event.Value{Kind: event.TString})}
			in.Op = b.NewState(in)
			return b, in
		}
	}
	tb.Fatalf("no rule %s", name)
	return nil, nil
}
