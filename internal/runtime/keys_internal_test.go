package runtime

// routeKey (keys.go): the key a route takes from an event's values.

import (
	"math"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// The missing operand of routeKey's float-zero normalisation: a non-zero float part is kept as it is.
func TestRouteKeyKeepsANonZeroFloatPart(t *testing.T) {
	t.Parallel()
	values := []event.Value{{Kind: event.TFloat, F: -1.25}, {Kind: event.TFloat, F: 2.5}}
	if k, ok := routeKey([]int{0, 1}, values); !ok || k.First.F != -1.25 || k.Rest[0].F != 2.5 {
		t.Fatalf("routeKey(-1.25, 2.5) = %+v, %v; want the parts kept", k, ok)
	}
}

// routeKey's key-error condition, each operand alone: a null part (of any kind) and a NaN float are key errors; a
// float that is not NaN and a string are parts.
func TestRouteKeyRefusesANullOrNaNPart(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		v  event.Value
		ok bool
	}{
		"null string":  {event.Value{Kind: event.TString, Null: true}, false},
		"null float":   {event.Value{Kind: event.TFloat, F: 1, Null: true}, false},
		"NaN float":    {event.Value{Kind: event.TFloat, F: math.NaN()}, false},
		"finite float": {event.Value{Kind: event.TFloat, F: 3}, true},
		"string":       {event.Value{Kind: event.TString, Str: "s"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, attrs := range [][]int{{0}, {1, 0}} {
				values := []event.Value{row.v, {Kind: event.TString, Str: "x"}}
				if _, ok := routeKey(attrs, values); ok != row.ok {
					t.Fatalf("routeKey(%v) over %+v: ok %v; want %v", attrs, row.v, ok, row.ok)
				}
			}
		})
	}
}

// TestRouteKeyNormalisesAndRefusesParts (a NaN part cannot reach the router through Send or SendPayload, so this guard is tested here,
// directly): part i is the event's value of attrs[i]; a null or NaN in any part is a key error; a float zero part is
// stored as +0.0; a key-less route is the pseudo-key ""; each key's Rest is its own.
func TestRouteKeyNormalisesAndRefusesParts(t *testing.T) {
	t.Parallel()
	s := func(v string) event.Value { return event.Value{Kind: event.TString, Str: v} }
	f := func(v float64) event.Value { return event.Value{Kind: event.TFloat, F: v} }
	values := []event.Value{s("a"), f(math.Copysign(0, -1)), {Kind: event.TString, Null: true}, f(math.NaN()), s("b")}

	if k, ok := routeKey([]int{0, 1, 4}, values); !ok || k.NumParts() != 3 || k.First != s("a") || math.Signbit(k.Rest[0].F) || k.Rest[1] != s("b") {
		t.Errorf("routeKey(a, -0.0, b) = %+v, %v; want (a, +0.0, b), true", k, ok)
	}
	if _, ok := routeKey([]int{0, 2}, values); ok {
		t.Error("a null second part made a key; want a key error")
	}
	if _, ok := routeKey([]int{3, 0}, values); ok {
		t.Error("a NaN first part made a key; want a key error")
	}
	if k, ok := routeKey(nil, values); !ok || k.NumParts() != 1 || k.First != (event.Value{Kind: event.TString}) {
		t.Errorf("a key-less route: %+v, %v; want the pseudo-key \"\"", k, ok)
	}
	k1, _ := routeKey([]int{0, 4}, values)
	k2, _ := routeKey([]int{0, 4}, values)
	if &k1.Rest[0] == &k2.Rest[0] {
		t.Error("two keys share one Rest; each event's Rest is its own (ADR-0010 §4)")
	}
}
