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
