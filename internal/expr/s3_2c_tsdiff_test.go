package expr_test

// timestamp - timestamp is a duration (SPEC §5.10): Build types it as a duration and Eval returns the difference in
// ms; it is checked for overflow like every other 64-bit operation, so an overflowing difference is an expression
// error. Helpers here are prefixed td.

import (
	"errors"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
)

// timestampPairScope: slot 0 holds t and u, two timestamps.
var timestampPairScope = scope{attrs: map[string]attrInfo{"t": {0, 0, event.TTimestamp}, "u": {0, 1, event.TTimestamp}}}

func timestampPairRow(t, u int64) *row {
	return &row{slots: [][]event.Value{{{Kind: event.TTimestamp, T: t}, {Kind: event.TTimestamp, T: u}}}}
}

// TestTimestampMinusTimestampIsADuration: `t - u` is typed duration and is exactly t − u in milliseconds, allocating
// nothing; one step past either bound is an expression error with a null duration; `t + u` stays undefined.
func TestTimestampMinusTimestampIsADuration(t *testing.T) {
	e, err := expr.Build(arith("-", attrRef("t"), attrRef("u")), timestampPairScope)
	if err != nil {
		t.Fatalf("Build(t - u): %v; want a duration (SPEC rev 6 §5.10)", err)
	}
	if e.Type() != event.TDuration {
		t.Fatalf("t - u is %s; want duration", e.Type())
	}
	exact := []struct {
		name    string
		t, u, d int64
	}{
		{"five minutes later", 1_300_000, 1_000_000, 300_000},
		{"earlier is negative", 1_000_000, 1_300_000, -300_000},
		{"equal is zero", 42, 42, 0},
		{"year 9999's last ms less year 0000's first", 253402300799999, -62167219200000, 253402300799999 + 62167219200000},
		{"MaxInt64 - 0", maxInt, 0, maxInt},
		{"-1 - MaxInt64 = MinInt64", -1, maxInt, minInt},
	}
	for _, c := range exact {
		t.Run(c.name, func(t *testing.T) {
			r := timestampPairRow(c.t, c.u)
			got, err := e.Eval(r)
			if want := (event.Value{Kind: event.TDuration, D: c.d}); err != nil || got != want {
				t.Fatalf("got %+v, error %v; want %+v", got, err, want)
			}
			if allocs := testing.AllocsPerRun(100, func() { _, _ = e.Eval(r) }); allocs != 0 {
				t.Fatalf("an in-range evaluation allocated %v times per run (ADR-0010 §1)", allocs)
			}
		})
	}
	for _, c := range []struct {
		name string
		t, u int64
	}{{"MaxInt64 - -1 overflows", maxInt, -1}, {"MinInt64 - 1 overflows", minInt, 1}, {"0 - MinInt64 overflows", 0, minInt}} {
		t.Run(c.name, func(t *testing.T) {
			got, err := e.Eval(timestampPairRow(c.t, c.u))
			var re *expr.RuntimeError
			if !errors.As(err, &re) || !got.Null || got.Kind != event.TDuration {
				t.Fatalf("got %+v, error %v; want a *expr.RuntimeError and a null duration", got, err)
			}
		})
	}
	if _, err := expr.Build(arith("+", attrRef("t"), attrRef("u")), timestampPairScope); err == nil {
		t.Error("t + u built; want E-TYPE-001: only the difference of two timestamps is defined")
	}
}
