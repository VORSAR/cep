package playback_test

// AppendEvent's round trip and its allocations, and AppendValue's refusal of an object value that is not its text.

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// randJSONValue writes a random JSON value of type ty that the decoder accepts.
func randJSONValue(rng *rand.Rand, ty event.Type) string {
	switch ty {
	case event.TString:
		var b strings.Builder
		b.WriteByte('"')
		for range rng.IntN(8) {
			switch rng.IntN(10) {
			case 0:
				b.WriteString(backslash + "u00" + fmt.Sprintf("%02x", rng.IntN(0x20)))
			case 1:
				b.WriteString(backslash + "ud83d" + backslash + "ude00") // a surrogate pair
			case 2:
				b.WriteString(backslash + "ud800") // a lone surrogate
			case 3:
				b.WriteString(string(rune(0x2028)) + string(rune(0x2029)) + "\x7f")
			case 4:
				b.WriteByte(byte(0x80 + rng.IntN(0x80))) // malformed UTF-8
			case 5:
				b.WriteString(backslash + `"` + backslash + backslash + backslash + "/" + backslash + "b" + backslash + "t")
			default:
				b.WriteByte(byte('a' + rng.IntN(26)))
			}
		}
		b.WriteByte('"')
		return b.String()
	case event.TInt, event.TDuration:
		switch rng.IntN(4) {
		case 0:
			return strconv.FormatInt(math.MaxInt64, 10)
		case 1:
			return strconv.FormatInt(math.MinInt64, 10)
		}
		return strconv.FormatInt(rng.Int64()>>rng.IntN(64), 10)
	case event.TFloat:
		for {
			f := math.Float64frombits(rng.Uint64())
			if rng.IntN(5) == 0 {
				f = []float64{math.Copysign(0, -1), 5e-324, math.MaxFloat64, 1e21, 1e-7, 123456789012345678}[rng.IntN(6)]
			}
			if !math.IsNaN(f) && !math.IsInf(f, 0) {
				return strconv.FormatFloat(f, []byte{'g', 'e', 'f'}[rng.IntN(3)], -1, 64)
			}
		}
	case event.TBool:
		return []string{"true", "false"}[rng.IntN(2)]
	case event.TTimestamp:
		return `"` + []string{"0000-01-01T00:00:00Z", "9999-12-31T23:59:59.999Z", "2026-06-30T23:59:60Z",
			"2026-01-01T10:00:00.123456789+05:30", "1969-12-31T23:59:59.9995-00:00", "2024-02-29t01:02:03.5z"}[rng.IntN(6)] + `"`
	case event.TObject:
		return []string{`{ "a" : [ 1 , 2.5e3 , { } ] , "b" : "x  y` + backslash + `"\t" }`, "[ ]", `{"s":"` + "\xff\xe2\x82" + `"}`,
			`[` + strings.Repeat("[ ", 50) + strings.Repeat("] ", 50) + `]`, `{"k":"` + backslash + "u00e9" + `" ,"n":null}`}[rng.IntN(5)]
	}
	panic(ty) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
}

// TestRandomLogLinesRoundTripThroughAppendEvent: the encoder's round trip over randomized lines of every type, nulls, escapes,
// malformed UTF-8, float and timestamp edges and messy objects: the Reader's event, encoded, reads back equal, and
// encoding is a fixed point (the second encoding is byte-identical).
func TestRandomLogLinesRoundTripThroughAppendEvent(t *testing.T) {
	types := []event.Type{event.TString, event.TInt, event.TFloat, event.TBool, event.TTimestamp, event.TDuration, event.TObject}
	attrs := []event.Attr{{Name: "t0", Type: event.TTimestamp}}
	for i, ty := range types {
		attrs = append(attrs, event.Attr{Name: "a" + strconv.Itoa(i), Type: ty, Optional: true})
	}
	app := &playback.App{Streams: []playback.Stream{{Schema: ldSchema(t, "S", 0, attrs...)}}}
	sch := app.Streams[0].Schema
	rng := rand.New(rand.NewPCG(5, 5))
	for n := range 3000 {
		var b strings.Builder
		b.WriteString(`{"stream":"S"`)
		if rng.IntN(3) == 0 {
			b.WriteString(`,"batch":"b` + randJSONValue(rng, event.TString)[1:]) // never empty: an empty batch id is a fault
		}
		b.WriteString(`,"attrs":{"t0":` + randJSONValue(rng, event.TTimestamp))
		for i, ty := range types {
			switch rng.IntN(4) {
			case 0: // absent
			case 1:
				b.WriteString(`,"a` + strconv.Itoa(i) + `":null`)
			default:
				b.WriteString(`,"a` + strconv.Itoa(i) + `":` + randJSONValue(rng, ty))
			}
		}
		b.WriteString("}}\n")
		recs, err := ldRecords(t, app, b.String())
		if len(recs) != 1 {
			t.Fatalf("#%d: the reader refused a generated line %q: %v", n, b.String(), err)
		}
		e := recs[0].Event
		out, err := playback.AppendEvent(nil, sch, e)
		if err != nil {
			t.Fatalf("#%d: AppendEvent: %v (line %q)", n, err, b.String())
		}
		back, err := ldRecords(t, app, string(out)+"\n")
		if len(back) != 1 {
			t.Fatalf("#%d: the encoded line %q does not read back: %v", n, out, err)
		}
		f := back[0].Event
		if f.Ts != e.Ts || f.BatchID != e.BatchID || len(f.Values) != len(e.Values) {
			t.Fatalf("#%d: %q -> %q: Ts/BatchID differ", n, b.String(), out)
		}
		for i := range e.Values {
			x, y := e.Values[i], f.Values[i]
			same := x.Kind == y.Kind && x.Null == y.Null && x.Str == y.Str && x.I == y.I && x.B == y.B && x.T == y.T &&
				x.D == y.D && math.Float64bits(x.F) == math.Float64bits(y.F) && x.Obj == y.Obj
			if !same {
				t.Fatalf("#%d: attribute %d: %+v read back as %+v (line %q, encoded %q)", n, i, x, y, b.String(), out)
			}
		}
		again, _ := playback.AppendEvent(nil, sch, f)
		if !bytes.Equal(out, again) {
			t.Fatalf("#%d: encoding is not a fixed point: %q then %q", n, out, again)
		}
	}
}

// TestAppendEventAllocatesNothingWhileEscaping: AppendEvent into a buffer with room allocates nothing (its doc).
func TestAppendEventAllocatesNothingWhileEscaping(t *testing.T) {
	app := readerApp(t)
	e := event.Event{StreamID: 0, Ts: 1, BatchID: "b", Values: []event.Value{{Kind: event.TTimestamp, T: 1},
		{Kind: event.TString, Str: "k" + string(rune(0x2028)) + "\x01\xff"}, {Kind: event.TString, Null: true}}}
	buf := make([]byte, 0, 512)
	if n := testing.AllocsPerRun(200, func() { _, _ = playback.AppendEvent(buf[:0], app.Streams[0].Schema, e) }); n != 0 {
		t.Errorf("AppendEvent allocates %v", n)
	}
}

// TestAppendValueRefusesAnObjectThatIsNotText: AppendValue refuses an object value whose Obj is not its JSON text
// (here a []byte).
func TestAppendValueRefusesAnObjectThatIsNotText(t *testing.T) {
	if _, err := playback.AppendValue(nil, event.Value{Kind: event.TObject, Obj: []byte("{}")}); err == nil {
		t.Errorf("an object value that is not a string encodes without an error")
	}
}
