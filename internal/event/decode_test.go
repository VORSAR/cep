package event_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// diffSchemaNames are the differential's schemas, in a fixed order (map order is random).
var diffSchemaNames = []string{"every", "everyopt", "timed", "timedopt", "inv"}

// Value constructors for the expected values, written out literally.
func vStr(s string) event.Value    { return event.Value{Kind: event.TString, Str: s} }
func vInt(n int64) event.Value     { return event.Value{Kind: event.TInt, I: n} }
func vFloat(f float64) event.Value { return event.Value{Kind: event.TFloat, F: f} }
func vBool(b bool) event.Value     { return event.Value{Kind: event.TBool, B: b} }
func vTs(ms int64) event.Value     { return event.Value{Kind: event.TTimestamp, T: ms} }
func vDur(ms int64) event.Value    { return event.Value{Kind: event.TDuration, D: ms} }
func vNull(t event.Type) event.Value {
	return event.Value{Kind: t, Null: true}
}

// Epoch milliseconds, computed independently (Python's datetime, not Go's time):
const (
	ms20261104T10         = 1793786400000   // 2026-11-04T10:00:00Z
	ms20261104T08_123     = 1793779200123   // 2026-11-04T08:00:00.123Z
	ms20240229            = 1709164800000   // 2024-02-29T00:00:00Z
	ms00010101            = -62135596800000 // 0001-01-01T00:00:00Z
	ms99991231            = 253402300799999 // 9999-12-31T23:59:59.999Z
	ms20161231T235959_999 = 1483228799999   // 2016-12-31T23:59:59.999Z
	ms20161231T225959_999 = 1483225199999   // 2016-12-31T22:59:59.999Z
	ms20261104T235959_999 = 1793836799999   // 2026-11-04T23:59:59.999Z
	ms20000229            = 951782400000    // 2000-02-29T00:00:00Z
	ms00000101            = -62167219200000 // 0000-01-01T00:00:00Z (year 0 is a leap year: 366 days before 0001)
)

func accepts(name, schema, in string, want ...event.Value) decodeCase {
	return decodeCase{name: name, schema: schema, in: in, want: want}
}

func rejects(name, schema, in string, r event.DecodeReason, attr, at string) decodeCase {
	return decodeCase{name: name, schema: schema, in: in, reason: r, attr: attr, at: at}
}

func (c decodeCase) withTs(ts int64) decodeCase   { c.ts = ts; return c }
func (c decodeCase) withUnknown(n int) decodeCase { c.unknown = n; return c }
func (c decodeCase) withReserved() decodeCase     { c.reserved = true; return c }
func (c decodeCase) withOff(n int) decodeCase     { c.off, c.hasOff = n, true; return c }

// offsetFault checks an Offset against the case's expectation; it returns "" or what is wrong.
func (c decodeCase) offsetFault(b []byte, off int) string {
	if off < 0 || off > len(b) {
		return fmt.Sprintf("Offset %d is outside the payload's %d bytes", off, len(b))
	}
	switch {
	case c.hasOff:
		if off != c.off {
			return fmt.Sprintf("Offset %d; want %d", off, c.off)
		}
	case c.at == "$":
		if off != len(b) {
			return fmt.Sprintf("Offset %d; want %d, the end of the payload", off, len(b))
		}
	case c.at == "}end":
		if want := strings.LastIndexByte(string(b), '}'); off != want {
			return fmt.Sprintf("Offset %d; want %d, the object's closing brace", off, want)
		}
	case c.at != "":
		if !strings.HasPrefix(string(b[off:]), c.at) {
			return fmt.Sprintf("Offset %d, at %q; want the fault's start, at %q", off, clipStr(string(b[off:])), c.at)
		}
	}
	return ""
}

const (
	syn  = event.DecodeSyntax
	typ  = event.DecodeType
	miss = event.DecodeMissing
	null = event.DecodeNull
)

var long200 = strings.Repeat("qz", 100)

// TestDecodeCases runs the hand-written cases: one sub-test per row of the decode rule's table and per rule.
func TestDecodeCases(t *testing.T) {
	t.Parallel()
	schemas := testSchemas(t)
	decoders := map[string]*event.Decoder{}
	for name, s := range schemas {
		decoders[name] = newDecoderSafe(t, s)
	}
	for _, c := range handCases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := schemas[c.schema]
			b := []byte(c.in)
			got := decodeSafe(decoders[c.schema], b, make([]event.Value, 2, 8))
			if got.panicked != nil {
				t.Fatalf("Decode(%s) panicked: %v", clip(b), got.panicked)
			}
			if c.want == nil {
				checkRejection(t, s, b, got, c)
				return
			}
			if got.err != nil {
				t.Fatalf("Decode(%s): %v; want values %v", clip(b), got.err, c.want)
			}
			if len(got.values) != len(c.want) {
				t.Fatalf("Decode(%s) returned %d values; want %d", clip(b), len(got.values), len(c.want))
			}
			for i, w := range c.want {
				if !sameValue(got.values[i], w) {
					t.Errorf("Decode(%s) attribute %d %q = %s; want %s", clip(b), i, s.Attr(i).Name, showValue(got.values[i]), showValue(w))
				}
			}
			want := event.Decoded{Ts: c.ts, Unknown: c.unknown, Reserved: c.reserved}
			if got.dec != want {
				t.Errorf("Decode(%s) Decoded = %+v; want %+v", clip(b), got.dec, want)
			}
		})
	}
}

// TestTheEscapeRowsSpellTheirEscapes: each hand-written row named for an escape holds its backslash-u escapes as
// text, so it reaches appendUnicodeEscape, record's escaped-key path or timestampOf's unescape.
func TestTheEscapeRowsSpellTheirEscapes(t *testing.T) {
	t.Parallel()
	rows := map[string]int{"string/u escapes": 3, "string/surrogate pair": 2, "timestamp/escaped text": 1,
		"repeat/escaped key repeats the plain one": 1, "unknown/escaped key matches a declared name": 1,
		"invisibles/escaped key": 1}
	for _, c := range handCases {
		if want, ok := rows[c.name]; ok {
			if got := strings.Count(c.in, `\u`); got != want {
				t.Errorf("%s: %q holds %d backslash-u escapes; want %d", c.name, c.in, got, want)
			}
			delete(rows, c.name)
		}
	}
	for name := range rows {
		t.Errorf("no hand-written row %q", name)
	}
}

func checkRejection(t *testing.T, s event.Schema, b []byte, got decodeResult, c decodeCase) {
	t.Helper()
	if got.err == nil {
		t.Fatalf("Decode(%s) accepted with %s; want %s on %q", clip(b),
			showOutcome(outcome{ok: true, values: got.values, dec: got.dec}), reasonName(c.reason), c.attr)
	}
	shape, de := errorShape(s, b, got.err)
	if shape != "" {
		t.Fatalf("Decode(%s): a malformed rejection: %s", clip(b), shape)
	}
	if de.Reason != c.reason || de.Attr != c.attr {
		t.Errorf("Decode(%s) = %s on %q (%s); want %s on %q", clip(b), reasonName(de.Reason), de.Attr, de.Msg, reasonName(c.reason), c.attr)
	}
	if f := c.offsetFault(b, de.Offset); f != "" {
		t.Errorf("Decode(%s): %s (a rejection's Offset is where its fault starts)", clip(b), f)
	}
	// The decode rule: on error the returned slice is nil and Decoded is zero, whatever dst was.
	if got.values != nil || got.dec != (event.Decoded{}) {
		t.Errorf("Decode(%s) rejected but returned %d values (nil: %v) and Decoded %+v; want nil and zero",
			clip(b), len(got.values), got.values == nil, got.dec)
	}
}

func clipStr(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

// TestDecodeOracleSelfCheck pins the oracle to the hand-written expectations, so the differential compares the
// decoder with a reference that is itself right (a wrong oracle would make every agreement worthless).
func TestDecodeOracleSelfCheck(t *testing.T) {
	t.Parallel()
	schemas := testSchemas(t)
	for _, c := range handCases {
		s := schemas[c.schema]
		got := oracle(s, oracleParse([]byte(c.in)))
		if c.want == nil {
			if got.ok || got.reason != c.reason || got.attr != c.attr {
				t.Errorf("%s: the oracle gives %s; the case wants %s on %q", c.name, showOutcome(got), reasonName(c.reason), c.attr)
			} else if got.offset >= 0 {
				if f := c.offsetFault([]byte(c.in), got.offset); f != "" {
					t.Errorf("%s: the oracle's offset disagrees with the case: %s", c.name, f)
				}
			}
			continue
		}
		if !got.ok {
			t.Errorf("%s: the oracle gives %s; the case wants acceptance", c.name, showOutcome(got))
			continue
		}
		for i, w := range c.want {
			if !sameValue(got.values[i], w) {
				t.Errorf("%s: the oracle's attribute %d = %s; the case wants %s", c.name, i, showValue(got.values[i]), showValue(w))
			}
		}
		if want := (event.Decoded{Ts: c.ts, Unknown: c.unknown, Reserved: c.reserved}); got.dec != want {
			t.Errorf("%s: the oracle's Decoded = %+v; the case wants %+v", c.name, got.dec, want)
		}
	}
}

// TestDecodeReusesDst: Decode appends to dst[:0] (Decode's doc): exactly NumAttrs values, in dst's array when it has room,
// with no field left over from what dst held before; and a nil dst works.
func TestDecodeReusesDst(t *testing.T) {
	t.Parallel()
	s := testSchemas(t)["timed"]
	d := newDecoderSafe(t, s)
	b := []byte(`{"ts":"2026-11-04T10:00:00Z","user":"alice","score":-0,"o":[1]}`)
	want := []event.Value{vTs(ms20261104T10), vStr("alice"), vNull(event.TInt), vFloat(math.Copysign(0, -1)),
		vNull(event.TDuration), vObj(`[1]`), vNull(event.TBool)}
	stale := event.Value{Kind: event.TObject, Str: "stale", I: 9, F: 9, B: true, T: 9, D: 9, Obj: "stale", Null: true}
	dst := make([]event.Value, 12)
	for i := range dst {
		dst[i] = stale
	}
	got := decodeSafe(d, b, dst)
	if got.panicked != nil {
		t.Fatalf("Decode panicked: %v", got.panicked)
	}
	if got.err != nil {
		t.Fatalf("Decode: %v", got.err)
	}
	if len(got.values) != s.NumAttrs() {
		t.Fatalf("Decode into a 12-value dst returned %d values; want exactly NumAttrs = %d", len(got.values), s.NumAttrs())
	}
	if &got.values[0] != &dst[0] {
		t.Errorf("Decode did not reuse dst's array though it had room (cap %d)", cap(dst))
	}
	for i, w := range want {
		if !sameValue(got.values[i], w) {
			t.Errorf("attribute %d %q = %s; want %s (no stale field)", i, s.Attr(i).Name, showValue(got.values[i]), showValue(w))
		}
	}
	// A second decode into the result: the values are rewritten, never appended after the first ones.
	again := decodeSafe(d, []byte(`{"ts":"1970-01-01T00:00:00Z","user":"bob","n":1,"score":2,"d":3,"o":null,"ok":true}`), got.values)
	if again.panicked != nil || again.err != nil {
		t.Fatalf("the second Decode: %v %v", again.panicked, again.err)
	}
	want2 := []event.Value{vTs(0), vStr("bob"), vInt(1), vFloat(2), vDur(3), vNull(event.TObject), vBool(true)}
	if !slices.EqualFunc(again.values, want2, sameValue) {
		t.Errorf("the second Decode = %v; want %v", again.values, want2)
	}
	if nilDst := decodeSafe(d, b, nil); nilDst.err != nil || len(nilDst.values) != s.NumAttrs() {
		t.Errorf("Decode with a nil dst: %d values, %v; want %d values", len(nilDst.values), nilDst.err, s.NumAttrs())
	}
}

// TestDecodeConcurrent: a Decoder is safe for concurrent use (Decoder's doc). Goroutines share one decoder per schema and
// must each get the hand-written results. Meaningful under -race.
func TestDecodeConcurrent(t *testing.T) {
	t.Parallel()
	schemas := testSchemas(t)
	decoders := map[string]*event.Decoder{}
	for name, s := range schemas {
		decoders[name] = newDecoderSafe(t, s)
	}
	const workers = 4
	var wg sync.WaitGroup
	faults := make([][]string, workers)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var dst []event.Value
			for _, c := range handCases {
				got := decodeSafe(decoders[c.schema], []byte(c.in), dst)
				if got.panicked != nil {
					faults[w] = append(faults[w], fmt.Sprintf("%s: panicked: %v", c.name, got.panicked))
					return
				}
				if (got.err == nil) != (c.want != nil) {
					faults[w] = append(faults[w], fmt.Sprintf("%s: err %v", c.name, got.err))
				}
				if got.err == nil && !slices.EqualFunc(got.values, c.want, sameValue) {
					faults[w] = append(faults[w], fmt.Sprintf("%s: values %v", c.name, got.values))
				}
				dst = got.values
			}
		}()
	}
	wg.Wait()
	for w, fs := range faults {
		for _, f := range fs {
			t.Errorf("worker %d: %s", w, f)
		}
	}
}

// TestDecodeDifferential: over a fixed-seed generated corpus of valid payloads and
// single-step mutations of them, the decoder agrees with the oracle on accept or reject, on the reason and
// attribute where both reject, and on every value (floats bitwise), Ts, Unknown and Reserved where both accept.
func TestDecodeDifferential(t *testing.T) {
	t.Parallel()
	schemas := testSchemas(t)
	r := rand.New(rand.NewPCG(0x53_31_2d_32, 0xdec0de))
	const perSchema = 1500
	const maxReported = 25
	reported := 0
	tally := map[string]int{}
	for _, name := range diffSchemaNames {
		s := schemas[name]
		d := newDecoderSafe(t, s)
		g := &payloadGen{r: r, s: s}
		var dst []event.Value
		for n := range perSchema {
			class, b := g.payload()
			want := oracle(s, oracleParse(b))
			tallyOutcome(tally, want)
			got := decodeSafe(d, b, dst)
			if got.panicked != nil {
				t.Fatalf("schema %s, payload %d (%s): Decode(%s) panicked: %v", name, n, class, clip(b), got.panicked)
			}
			if msg := disagreement(s, b, want, got); msg != "" {
				reported++
				t.Errorf("schema %s, payload %d (%s): Decode(%s): %s", name, n, class, clip(b), msg)
				if reported >= maxReported {
					t.Fatalf("stopping after %d disagreements", reported)
				}
			}
			if got.err == nil {
				dst = got.values
			}
		}
	}
	// The generator itself: every outcome class must occur often enough to mean something (testing.md: zero is a
	// failure).
	for _, k := range []string{"accept", "DecodeSyntax", "DecodeType", "DecodeMissing", "DecodeNull", "Reserved", "Unknown", "Ts"} {
		if tally[k] < 50 {
			t.Errorf("the generator produced %d payloads with %s; want at least 50 (tally %v)", tally[k], k, tally)
		}
	}
	t.Logf("oracle outcomes over %d payloads: %v", perSchema*len(diffSchemaNames), tally)
}

func tallyOutcome(tally map[string]int, o outcome) {
	if !o.ok {
		tally[reasonName(o.reason)]++
		return
	}
	tally["accept"]++
	if o.dec.Reserved {
		tally["Reserved"]++
	}
	if o.dec.Unknown > 0 {
		tally["Unknown"]++
	}
	if o.dec.Ts != 0 {
		tally["Ts"]++
	}
}

// edgePayloads are edge payloads the differential and the fuzz seeds do not spell out.
func edgePayloads() []string {
	long := strings.Repeat("x", 200)
	longEsc := strings.Repeat(`\u00e9\n`, 40)
	nest := func(n int, open, close string) string { return strings.Repeat(open, n) + strings.Repeat(close, n) }
	ts := func(v string) string { return `{"ts":"` + v + `","user":"u","score":1}` }
	out := []string{
		// escaped and malformed keys
		`{"t\u0073":"2026-11-04T10:00:00Z","us\u0065r":"u","score":1}`,
		`{"ts":"2026-11-04T10:00:00Z","user":"u","score":1,"\u0074ext_invisibles":true}`,
		"{\"ts\":\"2026-11-04T10:00:00Z\",\"user\":\"u\",\"score\":1,\"\xff\":1,\"s\xc0\xaf\":2}",
		`{"ts":"2026-11-04T10:00:00Z","user":"u","score":1,"` + strings.Repeat(`\u0041`, 40) + `":1}`,
		// duplicate keys: an earlier value of the wrong type, null, or deep
		`{"ts":5,"ts":"2026-11-04T10:00:00Z","user":null,"user":"u","score":"x","score":1}`,
		`{"ts":"2026-11-04T10:00:00Z","user":"u","score":1,"score":"x"}`,
		`{"i":1,"i":1.5,"s":"a","f":1,"b":true,"t":"2026-11-04T10:00:00Z","d":1,"o":{}}`,
		// long strings, with and without escapes, past the 64- and 128-byte buffers
		`{"ts":"2026-11-04T10:00:00Z","user":"` + long + `","score":1}`,
		`{"ts":"2026-11-04T10:00:00Z","user":"` + longEsc + `","score":1}`,
		`{"ts":"2026-11-04T10:00:00Z","user":"` + long + `\"` + long + `","score":1}`,
		// surrogates
		`{"v":"\ud83d\ude00"}`, `{"v":"\ud83d\u0041"}`, `{"v":"\ud83d"}`, `{"v":"\ude00\ud83d"}`, `{"v":"\ud83d\ud83d\ude00"}`,
		`{"v":"\uD83D\uDE00"}`, `{"v":"a\ud83dx\ude00"}`, `{"v":"\ud83d\\ude00"}`, `{"v":"\udbff\udfff"}`, `{"v":"\ud800\udc00"}`,
		"{\"v\":\"\xed\xa0\xbd\"}", "{\"v\":\"\xf4\x90\x80\x80\"}", "{\"v\":\"\x7f\"}", "{\"v\":\"\xef\xbb\xbf\"}",
		// nesting at the limit, inside an unknown key and inside a declared object
		`{"zz":` + nest(9999, "[", "]") + `}`, `{"zz":` + nest(10000, "[", "]") + `}`,
		`{"o":` + nest(9999, "[", "]") + `}`, `{"o":` + nest(10000, "[", "]") + `}`,
		`{"zz":` + strings.Repeat(`{"a":`, 9999) + `1` + strings.Repeat(`}`, 9999) + `}`,
		`{"zz":` + strings.Repeat(`{"a":`, 10000) + `1` + strings.Repeat(`}`, 10000) + `}`,
		// numbers
		`{"n":-0}`, `{"f":-0}`, `{"f":-0.0}`, `{"f":1E400}`, `{"f":-1e400}`, `{"f":0.` + strings.Repeat("0", 400) + `1e400}`,
		`{"f":1e-400}`, `{"f":-1e-400}`, `{"n":-9223372036854775808}`, `{"n":9223372036854775807}`,
		`{"n":9223372036854775808}`, `{"n":-9223372036854775809}`, `{"n":1e2}`, `{"n":1.0}`, `{"n":00}`,
		`{"d":-9223372036854775808}`, `{"n":` + strings.Repeat("9", 40) + `}`, `{"n":-` + strings.Repeat("0", 1) + `}`,
		`{"f":4.9406564584124654e-324}`, `{"f":2.4703282292062328e-324}`, `{"f":1.7976931348623158e308}`,
		`{"f":1.7976931348623159e308}`, `{"f":123456789012345678901234567890}`,
		// RFC 3339 edges
		ts("0000-01-01T00:00:00Z"), ts("9999-12-31T23:59:59.999Z"), ts("9999-12-31T23:59:60-23:59"),
		ts("0000-01-01T00:00:00+23:59"), ts("2026-12-31T23:30:00-01:00"), ts("1900-02-29T00:00:00Z"),
		ts("2000-02-29T00:00:00Z"), ts("2100-02-29T00:00:00Z"), ts("2024-02-29T00:00:00Z"), ts("2023-02-29T00:00:00Z"),
		ts("2026-11-04T23:59:60+05:30"), ts("2026-11-04T10:00:00.12345678901234567890Z"),
		ts("1970-01-01T00:00:00Z"), ts("1969-12-31T23:59:59.999Z"), ts("1969-12-31T23:59:59.9999Z"),
		ts("1969-12-31T23:59:60Z"), ts("1970-01-01T00:00:00.000-00:00"), ts("1970-01-01T00:00:00+00:00"),
		ts(`2026-11-04T10:00:00\u005a`), ts(`2026\u002d11-04T10:00:00Z`), ts("2026-11-04T10:00:00.5+01:00"),
		ts("2026-11-04T10:00:00Z "), ts(" 2026-11-04T10:00:00Z"), ts("2026-11-04T10:00:00+01:00:00"),
		ts("2026-11-04T10:00:00+1:00"), ts("2026-11-04T10:00:00+01"), ts("2026-11-04T10:00:00-23:60"),
		ts("2026-11-04T10:00:00.Z"), ts("2026-11-04T10:00:60.999Z"), ts("2026-00-04T10:00:00Z"), ts("2026-13-04T10:00:00Z"),
		ts("2026-11-00T10:00:00Z"), ts("2026-04-31T10:00:00Z"), ts("2026-11-04T10:00:61Z"), ts("2026-11-04T10:60:00Z"),
		ts("+2026-11-04T10:00:00Z"), ts("2026-11-04T10:00:00\u00a0Z"), ts("\uff12\uff10\uff12\uff16-11-04T10:00:00Z"),
		ts("2026-11-04T10:00:00.123456789+23:59"), ts("2026-11-04T10:00:00.0000000000000000001-00:01"),
	}
	return out
}

// Every edge payload agrees with the oracle (oracle_helpers_test.go) on every test schema.
func TestDecodeAgreesWithTheOracleOnEdgePayloads(t *testing.T) {
	t.Parallel()
	schemas := testSchemas(t)
	names := make([]string, 0, len(schemas))
	for n := range schemas {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, p := range edgePayloads() {
		b := []byte(p)
		parsed := oracleParse(b)
		for _, name := range names {
			s := schemas[name]
			got := decodeSafe(event.NewDecoder(s), b, nil)
			if msg := disagreement(s, b, oracle(s, parsed), got); msg != "" {
				t.Errorf("schema %s: Decode(%s): %s", name, clip(b), msg)
			}
		}
	}
}

// A syntax fault's Offset is the offending byte, or len(b) for empty or cut-off input (the error contract). The
// differential checks only bounds for DecodeSyntax, so each is written out here.
func TestDecodeReportsASyntaxFaultAtTheOffendingByte(t *testing.T) {
	t.Parallel()
	d := event.NewDecoder(testSchemas(t)["Opt"])
	for in, want := range map[string]int{
		``: 0, `   `: 3, `{`: 1, `{"v"`: 4, `{"v":`: 5, `{"v":1`: 6, `{"v":"ab`: 8, `{"v":"a\`: 8, `{"v":"\u12`: 10,
		`{"v":1,}`: 7, `{"v":tru}`: 8, `{"v":"\x"}`: 7, "\xef\xbb\xbf{}": 0, `{"v":1}x`: 7, `{"v" 1}`: 5,
		`{"v":01}`: 6, `{"v":-}`: 6, `{"v":1.}`: 7, `{"v":1e}`: 7, `{"v":"\u12G4"}`: 10, `null`: 0, ` [1]`: 1,
		"{\"v\":\"a\x01\"}": 7, `{"v":[1,]}`: 8, `{"v":{"a":1,}}`: 12, `{"v":+1}`: 5, `{1:2}`: 1, `{"v":1}}`: 7,
	} {
		_, _, err := d.Decode([]byte(in), nil)
		var de *event.DecodeError
		if !errors.As(err, &de) || de.Reason != event.DecodeSyntax || de.Offset != want {
			t.Errorf("Decode(%q): %+v; want DecodeSyntax at offset %d", in, err, want)
		}
	}
}

// One Decoder shared by many goroutines under -race agrees with a serial run (Decoder's doc: safe for concurrent
// use).
func TestDecoderSharedByGoroutinesAgreesWithASerialRun(t *testing.T) {
	t.Parallel()
	s := testSchemas(t)["timed"]
	d := event.NewDecoder(s)
	payloads := edgePayloads()
	want := make([]decodeResult, len(payloads))
	for i, p := range payloads {
		want[i] = decodeSafe(d, []byte(p), nil)
	}
	var wg sync.WaitGroup
	errs := make(chan string, 8*len(payloads))
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var dst []event.Value
			for i, p := range payloads {
				got := decodeSafe(d, []byte(p), dst)
				dst = got.values
				if (got.err == nil) != (want[i].err == nil) || len(got.values) != len(want[i].values) {
					errs <- p
					continue
				}
				for j := range got.values {
					if !sameValue(got.values[j], want[i].values[j]) {
						errs <- p
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for p := range errs {
		t.Errorf("a concurrent Decode(%s) disagrees with the serial one", clip([]byte(p)))
	}
}

// TestDecodeReportsTheDeepestNesting: Decoded.Depth is the payload's deepest nesting,
// the top-level object counted 1, so live intake can refuse what a recording line, one level deeper, cannot hold.
func TestDecodeReportsTheDeepestNesting(t *testing.T) {
	t.Parallel()
	s, err := event.NewSchema("S", []event.Attr{{Name: "o", Type: event.TObject, Optional: true}}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	d := event.NewDecoder(s)
	for payload, want := range map[string]int{
		`{}`:                    1,
		`{"o":{}}`:              2,
		`{"o":[[1],{"a":[2]}]}`: 4,
		`{"x":[[[["deep"]]]]}`:  5,
		`{"x":"[[[not nested"}`: 1,
		`{"o":` + strings.Repeat("[", 9998) + strings.Repeat("]", 9998) + `}`: 9999,
	} {
		_, info, err := d.Decode([]byte(payload), nil)
		if err != nil || info.Depth != want {
			t.Errorf("Decode(%.40s…): depth %d, %v; want %d", payload, info.Depth, err, want)
		}
	}
}
