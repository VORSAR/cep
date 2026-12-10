package event_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vorsar/cep/internal/event"
)

// Rules cited in the decoder's tests:
//   decode rule    - Decode's contract, stated below as an oracle over encoding/json: step 1, the document is one
//                    JSON object; step 2, an undeclared key is counted per occurrence and text_invisibles is only
//                    noted; step 3, attributes in schema order, the first fault deciding; and its table, one
//                    json.Unmarshal per declared type (no coercion, exact values). A syntax fault anywhere wins,
//                    then schema order; on error a nil slice and a zero Decoded
//   strict reader  - a timestamp is read by a strict RFC 3339 reader, here oracleRFC3339Ms, never time.Parse: exactly
//                    the standard's grammar, lowercase t and z accepted, a leap second :60 read as that minute's
//                    last millisecond
//   error contract - Offset (the value's first byte; the offending byte or len(b); the closing brace for
//                    DecodeMissing); Msg names the attribute and the offset, quotes <= 64 payload bytes with %q
//   input forms    - a timestamp is RFC 3339 text, any offset converted to UTC, digits past the millisecond dropped,
//                    a JSON number refused; a duration is integer milliseconds under an int's rules; an object is a
//                    JSON object or array, stored compact with malformed UTF-8 replaced (the object rule)
//   last key wins  - a repeated key's last value is the one decoded, as encoding/json does
//   U+FFFD rule    - malformed UTF-8 in a JSON string becomes U+FFFD byte by byte, as encoding/json does
//   SEM §1.1       - a null or absent event timestamp is an event-level error, optional or not
//   SPEC §4.2      - text_invisibles is engine-owned: a payload value under it is ignored and counted

// outcome is one decode's result, in a form both the oracle and the decoder produce.
type outcome struct {
	ok     bool
	values []event.Value
	dec    event.Decoded
	reason event.DecodeReason // when !ok
	attr   string             // when !ok: the attribute named; "" for DecodeSyntax
	offset int                // when !ok: the Offset the error contract fixes; -1 for DecodeSyntax, where only bounds are checked
}

func rejected(r event.DecodeReason, attr string, offset int) outcome {
	return outcome{reason: r, attr: attr, offset: offset}
}

// parsed is the schema-independent half of the oracle: the decode rule's step 1, and every top-level key occurrence.
type parsed struct {
	syntaxOK bool
	m        map[string]json.RawMessage
	keys     []string       // every top-level key occurrence, unescaped, in payload order
	lastAt   map[string]int // each key's last occurrence: the offset of its value's first byte
	closeAt  int            // the offset of the object's closing brace
}

// oracleParse is the decode rule's step 1: json.Unmarshal into map[string]json.RawMessage; an error or a nil map (the document
// is null) is DecodeSyntax. A repeated key keeps its last value (the map assignment: last key wins). The key occurrences are
// read with json.Decoder's tokens, which unescape keys exactly as Unmarshal does, so Unknown counts each one.
func oracleParse(b []byte) parsed {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return parsed{}
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		panic(fmt.Sprintf("oracle: Unmarshal accepted %q but its first token is %v, %v", clip(b), tok, err)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
	var keys []string
	lastAt := map[string]int{}
	for dec.More() {
		tok, err := dec.Token()
		k, ok := tok.(string)
		if err != nil || !ok {
			panic(fmt.Sprintf("oracle: Unmarshal accepted %q but a key token is %v, %v", clip(b), tok, err)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			panic(fmt.Sprintf("oracle: Unmarshal accepted %q but the value of %q does not decode: %v", clip(b), k, err)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
		}
		keys = append(keys, k)
		// After Decode the decoder stands at the value's end; RawMessage holds the value's bytes exactly.
		lastAt[k] = int(dec.InputOffset()) - len(raw)
	}
	// The document is valid, so after the closing brace there is only JSON whitespace.
	closeAt := len(b) - 1
	for closeAt >= 0 && strings.IndexByte(" \t\r\n", b[closeAt]) >= 0 {
		closeAt--
	}
	if closeAt < 0 || b[closeAt] != '}' {
		panic(fmt.Sprintf("oracle: Unmarshal accepted %q but it does not end with '}'", clip(b))) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
	return parsed{syntaxOK: true, m: m, keys: keys, lastAt: lastAt, closeAt: closeAt}
}

// oracle is the decode rule for schema s over the parsed payload p.
func oracle(s event.Schema, p parsed) outcome {
	if !p.syntaxOK {
		return rejected(event.DecodeSyntax, "", -1)
	}
	declared := make(map[string]bool, s.NumAttrs())
	for i := range s.NumAttrs() {
		declared[s.Attr(i).Name] = true
	}
	var dec event.Decoded
	// The decode rule's step 2: an undeclared key is counted per occurrence; InvisiblesAttr is never counted, only noted.
	for _, k := range p.keys {
		switch {
		case k == event.InvisiblesAttr:
			dec.Reserved = true
		case !declared[k]:
			dec.Unknown++
		}
	}
	values := make([]event.Value, s.NumAttrs())
	// The decode rule's step 3: attributes in schema order; the first fault decides the reason and the attribute.
	for i := range s.NumAttrs() {
		a := s.Attr(i)
		if a.Name == event.InvisiblesAttr {
			values[i] = event.Value{Kind: event.TBool} // the decode rule's step 2: false, for the caller to overwrite
			continue
		}
		isTime := i == s.TimeAttr()
		raw, present := p.m[a.Name]
		switch {
		case !present:
			if !a.Optional || isTime {
				return rejected(event.DecodeMissing, a.Name, p.closeAt)
			}
			values[i] = event.Value{Kind: a.Type, Null: true}
			continue
		case string(raw) == "null": // json.Unmarshal of null into a Go scalar is a no-op: check it first
			if !a.Optional || isTime {
				return rejected(event.DecodeNull, a.Name, p.lastAt[a.Name])
			}
			values[i] = event.Value{Kind: a.Type, Null: true}
			continue
		}
		v, ok := oracleValue(a.Type, raw)
		if !ok {
			return rejected(event.DecodeType, a.Name, p.lastAt[a.Name])
		}
		values[i] = v
		if isTime {
			dec.Ts = v.T
		}
	}
	return outcome{ok: true, values: values, dec: dec}
}

// oracleValue is the decode rule's table: one json.Unmarshal into the Go type named; an error is DecodeType.
func oracleValue(t event.Type, raw json.RawMessage) (event.Value, bool) {
	switch t {
	case event.TString:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return event.Value{}, false
		}
		return event.Value{Kind: t, Str: s}, true
	case event.TInt:
		var n int64
		if json.Unmarshal(raw, &n) != nil {
			return event.Value{}, false
		}
		return event.Value{Kind: t, I: n}, true
	case event.TFloat:
		var f float64
		if json.Unmarshal(raw, &f) != nil {
			return event.Value{}, false
		}
		return event.Value{Kind: t, F: f}, true
	case event.TBool:
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return event.Value{}, false
		}
		return event.Value{Kind: t, B: b}, true
	case event.TTimestamp:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return event.Value{}, false
		}
		ms, ok := oracleRFC3339Ms(s) // the strict reader, not time.Parse
		// The UTC instant must lie in RFC 3339's years, 0000-01-01T00:00:00.000Z
		// (-62167219200000 ms) to 9999-12-31T23:59:59.999Z (253402300799999 ms).
		if !ok || ms < -62167219200000 || ms > 253402300799999 {
			return event.Value{}, false
		}
		return event.Value{Kind: t, T: ms}, true
	case event.TDuration:
		var n int64
		if json.Unmarshal(raw, &n) != nil {
			return event.Value{}, false
		}
		return event.Value{Kind: t, D: n}, true
	case event.TObject:
		if len(raw) > 0 && (raw[0] == '{' || raw[0] == '[') {
			return event.Value{Kind: t, Obj: oracleObjectText(raw)}, true
		}
		return event.Value{}, false
	}
	panic(fmt.Sprintf("oracle: no rule for type %v", t)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
}

// oracleObjectText is the object rule: an object value is stored as json.Compact of
// its text, with malformed UTF-8 replaced. json.Compact drops every whitespace byte outside a string and copies every
// token, a string's bytes included, as written. The replacement is the one encoding/json's Unmarshal makes for a
// string (the U+FFFD rule): each byte that utf8.DecodeRune cannot start a rune with becomes one U+FFFD. Outside a string a JSON
// text holds only ASCII, so replacing over the whole text replaces exactly inside strings.
func oracleObjectText(raw []byte) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		panic(fmt.Sprintf("oracle: json.Compact refused %q, which Unmarshal accepted: %v", clip(raw), err)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	}
	b := compact.Bytes()
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			out = append(out, "\uFFFD"...)
		} else {
			out = append(out, b[i:i+size]...)
		}
		i += size
	}
	return string(out)
}

// decodeResult is one decoder call, with a panic caught so that a test names the payload that caused it.
type decodeResult struct {
	values   []event.Value
	dec      event.Decoded
	err      error
	panicked any
}

func decodeSafe(d *event.Decoder, b []byte, dst []event.Value) (r decodeResult) {
	defer func() {
		if p := recover(); p != nil {
			r.panicked = p
		}
	}()
	r.values, r.dec, r.err = d.Decode(b, dst)
	r.dec.Depth = 0 // the oracle does not measure depth; TestDecodeReportsTheDeepestNesting pins it
	return r
}

// newDecoderSafe builds a decoder and fails the test, naming the schema, if NewDecoder panics.
func newDecoderSafe(t testing.TB, s event.Schema) (d *event.Decoder) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("NewDecoder(%s) panicked: %v", s.Stream(), p)
		}
	}()
	return event.NewDecoder(s)
}

// sameValue compares two Values field by field: floats by their bits (so -0 and +0 differ), Obj as a string.
func sameValue(a, b event.Value) bool {
	return a.Kind == b.Kind && a.Null == b.Null && a.Str == b.Str && a.I == b.I &&
		math.Float64bits(a.F) == math.Float64bits(b.F) && a.B == b.B && a.T == b.T && a.D == b.D &&
		sameObj(a.Obj, b.Obj)
}

// sameObj compares Obj without ==, which panics on a non-comparable dynamic type such as []byte.
func sameObj(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	return aok && bok && as == bs
}

func showValue(v event.Value) string {
	if v.Obj != nil {
		return fmt.Sprintf("{Kind:%v Null:%v Str:%q I:%d F:%v(bits %#x) B:%v T:%d D:%d Obj:%T(%q)}",
			v.Kind, v.Null, v.Str, v.I, v.F, math.Float64bits(v.F), v.B, v.T, v.D, v.Obj, fmt.Sprint(v.Obj))
	}
	return fmt.Sprintf("{Kind:%v Null:%v Str:%q I:%d F:%v(bits %#x) B:%v T:%d D:%d Obj:nil}",
		v.Kind, v.Null, v.Str, v.I, v.F, math.Float64bits(v.F), v.B, v.T, v.D)
}

// echoLimit is the error contract's bound: a message quotes at most this many payload bytes.
const echoLimit = 64

// errorShape checks a decoder rejection against the DecodeError contract (the error contract): a *DecodeError with a known
// reason; Attr "" exactly for DecodeSyntax, otherwise a declared attribute that Msg names; 0 <= Offset <= len(b);
// Msg names the offset, holds no raw control byte, newline or invalid UTF-8 (payload bytes appear only through
// %q), and no run of more than echoLimit payload bytes, raw or %q-quoted. It returns "" or what is wrong.
func errorShape(s event.Schema, b []byte, err error) (string, *event.DecodeError) {
	var de *event.DecodeError
	if !errors.As(err, &de) || de == nil {
		return fmt.Sprintf("the error %v (%T) is not a *event.DecodeError", err, err), nil
	}
	var faults []string
	if de.Reason < event.DecodeSyntax || de.Reason > event.DecodeNull {
		faults = append(faults, fmt.Sprintf("Reason %d is not one of the four", de.Reason))
	}
	if de.Reason == event.DecodeSyntax && de.Attr != "" {
		faults = append(faults, fmt.Sprintf("a DecodeSyntax names attribute %q; want \"\"", de.Attr))
	}
	if de.Reason != event.DecodeSyntax {
		found := false
		for i := range s.NumAttrs() {
			found = found || s.Attr(i).Name == de.Attr
		}
		if !found {
			faults = append(faults, fmt.Sprintf("Attr %q is not a declared attribute", de.Attr))
		} else if !strings.Contains(de.Msg, de.Attr) {
			faults = append(faults, fmt.Sprintf("Msg %q does not name the attribute %q", de.Msg, de.Attr))
		}
	}
	if de.Offset < 0 || de.Offset > len(b) {
		faults = append(faults, fmt.Sprintf("Offset %d is outside the payload's %d bytes", de.Offset, len(b)))
	}
	if de.Msg == "" {
		faults = append(faults, "Msg is empty")
	}
	if !strings.Contains(de.Msg, strconv.Itoa(de.Offset)) {
		faults = append(faults, fmt.Sprintf("Msg %q does not name the offset %d", de.Msg, de.Offset))
	}
	if !utf8.ValidString(de.Msg) {
		faults = append(faults, fmt.Sprintf("Msg holds invalid UTF-8: %q", de.Msg))
	}
	if i := strings.IndexFunc(de.Msg, func(r rune) bool { return r < 0x20 || r == 0x7f }); i >= 0 {
		faults = append(faults, fmt.Sprintf("Msg holds a raw control byte %#x at %d: %q", de.Msg[i], i, de.Msg))
	}
	if i := echoes(de.Msg, b); i >= 0 {
		faults = append(faults, fmt.Sprintf("Msg echoes more than %d payload bytes (from offset %d): %q", echoLimit, i, de.Msg))
	}
	return strings.Join(faults, "; "), de
}

// echoes returns the first offset i where b[i:i+echoLimit+1] appears in msg, raw or as %q quotes it, or -1. A
// window is quoted only when it holds a byte %q may change (a control byte, a quote, a backslash or a non-ASCII
// byte); otherwise its quoted form is its raw form.
func echoes(msg string, b []byte) int {
	if len(msg) <= echoLimit {
		return -1
	}
	special := make([]int, len(b)+1) // special[i]: how many of b[:i] %q may change
	for i, c := range b {
		special[i+1] = special[i]
		if c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			special[i+1]++
		}
	}
	for i := 0; i+echoLimit < len(b); i++ {
		w := string(b[i : i+echoLimit+1])
		if strings.Contains(msg, w) {
			return i
		}
		if special[i+echoLimit+1] > special[i] {
			if q := strconv.Quote(w); strings.Contains(msg, q[1:len(q)-1]) {
				return i
			}
		}
	}
	return -1
}

// disagreement compares the decoder's result with the oracle's and checks the decoder's own contract (the value
// count, dst reuse aside, and the error shape). It returns "" when they agree.
func disagreement(s event.Schema, b []byte, want outcome, got decodeResult) string {
	if got.panicked != nil {
		return fmt.Sprintf("the decoder panicked: %v", got.panicked)
	}
	if got.err != nil {
		shape, de := errorShape(s, b, got.err)
		if shape != "" {
			return "a malformed rejection: " + shape
		}
		if got.values != nil || got.dec != (event.Decoded{}) {
			return fmt.Sprintf("a rejection returned %d values (nil: %v) and Decoded %+v; a rejection returns a nil slice and a zero Decoded",
				len(got.values), got.values == nil, got.dec)
		}
		if want.ok {
			return fmt.Sprintf("the decoder rejects (%v %q: %s); the oracle accepts with %s",
				reasonName(de.Reason), de.Attr, de.Msg, showOutcome(want))
		}
		if de.Reason != want.reason || de.Attr != want.attr {
			return fmt.Sprintf("the decoder rejects as %v on %q (%s); the oracle as %v on %q",
				reasonName(de.Reason), de.Attr, de.Msg, reasonName(want.reason), want.attr)
		}
		if want.offset >= 0 && de.Offset != want.offset {
			return fmt.Sprintf("%v on %q at Offset %d; the fault starts at %d", reasonName(de.Reason), de.Attr, de.Offset, want.offset)
		}
		return ""
	}
	if !want.ok {
		return fmt.Sprintf("the decoder accepts with %s; the oracle rejects as %v on %q",
			showOutcome(outcome{ok: true, values: got.values, dec: got.dec}), reasonName(want.reason), want.attr)
	}
	var faults []string
	if len(got.values) != s.NumAttrs() {
		faults = append(faults, fmt.Sprintf("%d values for %d attributes", len(got.values), s.NumAttrs()))
	} else {
		for i, w := range want.values {
			if !sameValue(got.values[i], w) {
				faults = append(faults, fmt.Sprintf("attribute %d %q: got %s, want %s", i, s.Attr(i).Name, showValue(got.values[i]), showValue(w)))
			}
		}
	}
	if got.dec != want.dec {
		faults = append(faults, fmt.Sprintf("Decoded %+v, want %+v", got.dec, want.dec))
	}
	return strings.Join(faults, "; ")
}

func showOutcome(o outcome) string {
	if !o.ok {
		return fmt.Sprintf("reject %v %q", reasonName(o.reason), o.attr)
	}
	parts := make([]string, len(o.values))
	for i, v := range o.values {
		parts[i] = showValue(v)
	}
	return fmt.Sprintf("values [%s] Decoded %+v", strings.Join(parts, " "), o.dec)
}

func reasonName(r event.DecodeReason) string {
	switch r {
	case event.DecodeSyntax:
		return "DecodeSyntax"
	case event.DecodeType:
		return "DecodeType"
	case event.DecodeMissing:
		return "DecodeMissing"
	case event.DecodeNull:
		return "DecodeNull"
	}
	return fmt.Sprintf("DecodeReason(%d)", uint8(r))
}

// clip shows a payload in a failure message: quoted, its middle cut when it is long (the nesting cases are 20 kB).
func clip(b []byte) string {
	const keep = 120
	if len(b) <= 2*keep {
		return fmt.Sprintf("%q", b)
	}
	return fmt.Sprintf("%q...(%d bytes)...%q", b[:keep], len(b)-2*keep, b[len(b)-keep:])
}

// mustSchema builds a schema or fails the test.
func mustSchema(t testing.TB, stream string, timeAttr int, attrs ...event.Attr) event.Schema {
	t.Helper()
	s, err := event.NewSchema(stream, attrs, timeAttr)
	if err != nil {
		t.Fatalf("NewSchema(%s): %v", stream, err)
	}
	return s
}

func req(name string, t event.Type) event.Attr { return event.Attr{Name: name, Type: t} }
func opt(name string, t event.Type) event.Attr {
	return event.Attr{Name: name, Type: t, Optional: true}
}

// oracleRFC3339Ms is the oracle's timestamp step: a strict RFC 3339 reader,
// written here independently of package time and of the decoder. It returns the instant in ms since
// 1970-01-01T00:00:00Z, or false.
//
//	date-time   = full-date ("T" / "t") full-time
//	full-date   = 4DIGIT "-" 2DIGIT "-" 2DIGIT          ; month 01-12, day by month and leap year
//	full-time   = 2DIGIT ":" 2DIGIT ":" 2DIGIT ["." 1*DIGIT] time-offset   ; hour 00-23, minute 00-59, second 00-60
//	time-offset = "Z" / "z" / ("+" / "-") 2DIGIT ":" 2DIGIT                ; hour 00-23, minute 00-59
//
// Fraction digits past the third are dropped (rounding toward -inf, the fraction being added); a leap second
// :60 reads as that minute's :59.999, whatever its fraction.
func oracleRFC3339Ms(s string) (int64, bool) {
	num := func(i, n int) (int64, bool) {
		if i+n > len(s) {
			return 0, false
		}
		var v int64
		for _, c := range []byte(s[i : i+n]) {
			if c < '0' || c > '9' {
				return 0, false
			}
			v = v*10 + int64(c-'0')
		}
		return v, true
	}
	at := func(i int, c ...byte) bool { return i < len(s) && strings.IndexByte(string(c), s[i]) >= 0 }
	y, ok1 := num(0, 4)
	mo, ok2 := num(5, 2)
	d, ok3 := num(8, 2)
	h, ok4 := num(11, 2)
	mi, ok5 := num(14, 2)
	sec, ok6 := num(17, 2)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !at(4, '-') || !at(7, '-') || !at(10, 'T', 't') ||
		!at(13, ':') || !at(16, ':') {
		return 0, false
	}
	i := 19
	var frac int64 // ms
	if at(i, '.') {
		i++
		start := i
		for at(i, '0', '1', '2', '3', '4', '5', '6', '7', '8', '9') {
			if i-start < 3 {
				frac = frac*10 + int64(s[i]-'0')
			}
			i++
		}
		if i == start {
			return 0, false
		}
		for n := i - start; n < 3; n++ {
			frac *= 10
		}
	}
	var off int64 // seconds east of UTC
	switch rest := s[i:]; {
	case rest == "Z" || rest == "z":
	case len(rest) == 6 && (rest[0] == '+' || rest[0] == '-') && rest[3] == ':':
		oh, okh := num(i+1, 2)
		om, okm := num(i+4, 2)
		if !okh || !okm || oh > 23 || om > 59 {
			return 0, false
		}
		off = oh*3600 + om*60
		if rest[0] == '-' {
			off = -off
		}
	default:
		return 0, false
	}
	if mo < 1 || mo > 12 || d < 1 || d > oracleDaysIn(y, mo) || h > 23 || mi > 59 || sec > 60 {
		return 0, false
	}
	if sec == 60 {
		sec, frac = 59, 999
	}
	secs := oracleDaysFromCivil(y, mo, d)*86400 + h*3600 + mi*60 + sec - off
	return secs*1000 + frac, true
}

func oracleDaysIn(y, m int64) int64 {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// oracleDaysFromCivil is the proleptic Gregorian day number of y-m-d relative to 1970-01-01 (H. Hinnant's algorithm).
func oracleDaysFromCivil(y, m, d int64) int64 {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	doy := (153*((m+9)%12)+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}
