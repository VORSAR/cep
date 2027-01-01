package event

import (
	"fmt"
	"math"
	"strconv"
)

// InvisiblesAttr is the attribute name the engine owns on a stream (SPEC §4.2): an event's payload value under it is
// ignored. In a record that is no event, such as a table's row, it is a name like any other.
const InvisiblesAttr = "text_invisibles"

// MaxDepth is encoding/json's nesting limit, the top-level object counted: a payload nested deeper is a syntax
// fault, as it is there.
const MaxDepth = 10000

// MaxIntakeDepth is the deepest a live payload may nest, the top-level object counted. An alert that holds an event as
// evidence puts four levels around the event's attributes in its own log line, {"attrs":{"evidence":[{"attrs":…}]}}:
// the line, its attrs, the list and the entry. An event the intake accepts therefore never nests an alert past what a
// JSON reader can read back. Only the intake is held to it: a log is read to MaxDepth.
const MaxIntakeDepth = MaxDepth - 4

// MaxLogLine is the longest line a playback log may hold (16 MiB). A live payload is accepted only when its recording
// line fits, and only nested to MaxIntakeDepth, where the recording line's envelope adds one level: every payload the
// intake accepts is one the log reader can read back.
const MaxLogLine = 16 << 20

// Decoder decodes one JSON object per call into its schema's values (ADR-0010 §3). NewDecoder builds the decoder of a
// stream's events, for which InvisiblesAttr is the engine's flag: a payload never sets it. NewRecordDecoder builds the
// decoder of a record that is no event, for which the name has no meaning of its own. Both are immutable once built
// and safe for concurrent use.
type Decoder struct {
	schema   Schema
	index    map[string]int // every declared name, without InvisiblesAttr in an event's decoder
	reserved int            // an event's declared InvisiblesAttr slot, or -1; always -1 for a record that is no event
	events   bool           // the payloads are events: an InvisiblesAttr key is the engine's flag
}

// NewDecoder builds the decoder of the events of stream s: it ignores a payload's value under InvisiblesAttr.
func NewDecoder(s Schema) *Decoder {
	d := &Decoder{schema: s, index: make(map[string]int, s.NumAttrs()), reserved: -1, events: true}
	for i := range s.NumAttrs() {
		if name := s.attrs[i].Name; name == InvisiblesAttr {
			d.reserved = i
		} else {
			d.index[name] = i
		}
	}
	return d
}

// NewRecordDecoder builds the decoder of a record of s that is no event: a table's row, or the envelope of a
// recording's line. An attribute named InvisiblesAttr is decoded by its type as any other is, and the key is unknown
// when s does not declare it.
func NewRecordDecoder(s Schema) *Decoder {
	d := &Decoder{schema: s, index: make(map[string]int, s.NumAttrs()), reserved: -1}
	for i := range s.NumAttrs() {
		d.index[s.attrs[i].Name] = i
	}
	return d
}

// Decoded is what a successful decode reports besides the values.
type Decoded struct {
	Ts       int64 // the event time from the schema's time attribute; 0 for a `time arrival` stream
	Unknown  int   // payload keys the schema does not declare, each occurrence: skipped
	Reserved bool  // an event's payload carried InvisiblesAttr: ignored; false from a NewRecordDecoder
	Depth    int   // the payload's deepest nesting, the top-level object counted 1; the intake takes MaxIntakeDepth
}

// DecodeReason classifies a rejected payload.
type DecodeReason uint8

// The reasons a payload is rejected.
const (
	DecodeSyntax  DecodeReason = iota + 1 // not one JSON object, trailing data, nesting deeper than 10000
	DecodeType                            // a value of the wrong JSON type or out of range for its attribute
	DecodeMissing                         // a non-optional attribute, or the time attribute, absent
	DecodeNull                            // a non-optional attribute, or the time attribute, null
)

// DecodeError is a rejected payload: an event-level error (SEMANTICS §10).
type DecodeError struct {
	Reason DecodeReason
	Attr   string // the attribute's name; "" for DecodeSyntax
	Offset int    // the byte offset in the payload where the fault starts
	Msg    string
}

func (e *DecodeError) Error() string { return "event: decode: " + e.Msg }

// span is where the last occurrence of a declared key's value sits in the payload.
type span struct {
	start, end int
	seen       bool
}

// Decode appends the schema's NumAttrs values to dst[:0], in attribute order, and returns them. It agrees with
// encoding/json reading the payload into a map[string]json.RawMessage and each value into its attribute's Go type,
// with no coercion, a timestamp read by parseRFC3339 and an object or array kept in CleanObject's form: the document
// is one JSON object; a repeated key keeps its last value; an undeclared key is skipped and counted in Unknown; an
// attribute absent or null is a null when optional and a fault otherwise, and always a fault for the time attribute.
// In an event, which NewDecoder's decoder reads, the key InvisiblesAttr is an exception, declared or not: it is skipped
// uncounted and sets Reserved, and a declared InvisiblesAttr slot decodes as false, never null. The whole payload is
// read before anything but a syntax fault is reported: a syntax fault anywhere wins, then the first faulting attribute
// in schema order. On error the values are nil and Decoded is zero.
func (d *Decoder) Decode(b []byte, dst []Value) ([]Value, Decoded, error) {
	n := len(d.schema.attrs)
	var stack [16]span
	spans := stack[:0]
	if n <= len(stack) {
		spans = stack[:n]
	} else {
		spans = make([]span, n)
	}
	var info Decoded
	s := scanner{b: b}
	closing, err := s.document(d, spans, &info)
	if err != nil {
		return nil, Decoded{}, err
	}
	info.Depth = max(s.most, 1)
	vals := dst[:0]
	for i := range n {
		v, err := d.value(b, i, spans[i], closing)
		if err != nil {
			return nil, Decoded{}, err
		}
		vals = append(vals, v)
	}
	if t := d.schema.timeAttr; t != ArrivalTime {
		info.Ts = vals[t].T
	}
	return vals, info, nil
}

// record notes one top-level member: a declared key keeps its last value's span, so a repeated key decodes its last
// value, as encoding/json does. An event's InvisiblesAttr is never in index, so it is only noted in info.
func (d *Decoder) record(key []byte, start, end int, spans []span, info *Decoded) {
	var buf [64]byte
	k := key
	if needsUnescape(key) {
		k = appendUnescaped(buf[:0], key)
	}
	if i, ok := d.index[string(k)]; ok {
		spans[i] = span{start: start, end: end, seen: true}
		return
	}
	if d.events && string(k) == InvisiblesAttr {
		info.Reserved = true
		return
	}
	info.Unknown++
}

// value is attribute i's value from its last occurrence: false for an event's declared InvisiblesAttr slot; a null or
// a fault when it is absent or null; else its value read by its type.
//
// Its result is named and filled in place, and no helper on this path takes or returns a Value. Value has more fields
// than the compiler's limit of 4 for keeping a struct in registers, so each Value handed to or from a helper, inlined
// or not, is an 88-byte copy through the stack, and a local v returned by value is copied again at every return. Each
// reader below returns a plain Go value and its type's zero on a fault, so v is still Value{} when value returns an
// error.
func (d *Decoder) value(b []byte, i int, sp span, closing int) (v Value, err error) {
	a := d.schema.attrs[i]
	if i == d.reserved {
		return Value{Kind: TBool}, nil
	}
	isTime := i == d.schema.timeAttr
	if !sp.seen {
		err = setNullOrFault(&v, a, missingFaultUnlessOptional(a, isTime, closing))
		return v, err
	}
	raw := b[sp.start:sp.end]
	if raw[0] == 'n' {
		err = setNullOrFault(&v, a, nullFaultUnlessOptional(a, isTime, sp.start))
		return v, err
	}
	want := "a value of a declared type"
	switch a.Type {
	case TString:
		v.Str, want = stringOf(raw)
	case TInt, TDuration:
		var n int64
		n, want = intOf(raw)
		*intField(&v, a.Type) = n
	case TFloat:
		v.F, want = floatOf(raw)
	case TBool:
		v.B, want = boolOf(raw)
	case TTimestamp:
		v.T, want = timestampOf(raw)
	case TObject:
		v.Obj, want = objectOf(raw)
	}
	err = setKindOrTypeFault(&v, a, sp.start, want, raw)
	return v, err
}

// setNullOrFault sets *v, which is Value{}, to attribute a's null value when fault is nil, and returns fault.
func setNullOrFault(v *Value, a Attr, fault error) error {
	if fault == nil {
		v.Kind, v.Null = a.Type, true
	}
	return fault
}

// missingFaultUnlessOptional is nil when attribute a may be absent, else its missing fault at the object closing at
// offset closing.
func missingFaultUnlessOptional(a Attr, isTime bool, closing int) error {
	if a.Optional && !isTime {
		return nil
	}
	return attrMissingFault(a, isTime, closing)
}

// nullFaultUnlessOptional is nil when attribute a may be null, else its null fault at offset at.
func nullFaultUnlessOptional(a Attr, isTime bool, at int) error {
	if a.Optional && !isTime {
		return nil
	}
	return attrNullFault(a, isTime, at)
}

// attrMissingFault is attribute a's missing fault at the object closing at offset closing, with the event time's note
// when isTime.
func attrMissingFault(a Attr, isTime bool, closing int) error {
	return &DecodeError{Reason: DecodeMissing, Attr: a.Name, Offset: closing,
		Msg: fmt.Sprintf("attribute %q (%v) is missing from the object that ends at offset %d%s", a.Name, a.Type, closing,
			timeNote(isTime))}
}

// attrNullFault is attribute a's null fault at offset at, with the event time's note when isTime.
func attrNullFault(a Attr, isTime bool, at int) error {
	return &DecodeError{Reason: DecodeNull, Attr: a.Name, Offset: at,
		Msg: fmt.Sprintf("attribute %q (%v) at offset %d is null%s", a.Name, a.Type, at, timeNote(isTime))}
}

// setKindOrTypeFault sets v.Kind to attribute a's type and returns nil when want is "": the type's reader accepted raw
// and set its field. Otherwise v is still Value{} (each reader returns its zero on a fault) and setKindOrTypeFault
// returns a's type fault at offset at, want naming what a wants.
func setKindOrTypeFault(v *Value, a Attr, at int, want string, raw []byte) error {
	if want != "" {
		return attrTypeFault(a, at, want, raw)
	}
	v.Kind = a.Type
	return nil
}

// intField is the field of v an int64 of type t is kept in: I for TInt, D for TDuration.
func intField(v *Value, t Type) *int64 {
	if t == TInt {
		return &v.I
	}
	return &v.D
}

// stringOf reads raw as a string attribute's value, with want "". It returns its type's zero on a fault, with want
// naming what a string attribute wants.
func stringOf(raw []byte) (s, want string) {
	if raw[0] != '"' {
		return "", "a string"
	}
	return decodeString(raw), ""
}

// intOf reads raw as an int or duration attribute's int64 (parseInt's rules), with want "". It returns its type's
// zero on a fault, with want naming what the attribute wants.
func intOf(raw []byte) (n int64, want string) {
	n, ok := parseInt(raw)
	if !ok {
		return 0, "an integer in the int64 range, with no fraction or exponent"
	}
	return n, ""
}

// floatOf reads raw, a JSON number in the float64 range, as a float attribute's value, with want "". It returns its
// type's zero on a fault, with want naming what the attribute wants.
func floatOf(raw []byte) (f float64, want string) {
	if raw[0] == '-' || (raw[0] >= '0' && raw[0] <= '9') {
		if f, err := strconv.ParseFloat(string(raw), 64); err == nil {
			return f, ""
		}
	}
	return 0, "a number in the float64 range"
}

// boolOf reads raw, true or false, as a bool attribute's value, with want "". It returns its type's zero on a
// fault, with want naming what the attribute wants.
func boolOf(raw []byte) (b bool, want string) {
	switch raw[0] {
	case 't':
		return true, ""
	case 'f':
		return false, ""
	}
	return false, "true or false"
}

// timestampOf reads raw, an RFC 3339 string unescaped first when it holds an escape, as a timestamp attribute's
// milliseconds, with want "". It returns its type's zero on a fault, with want naming what the attribute wants.
func timestampOf(raw []byte) (ms int64, want string) {
	if raw[0] == '"' {
		var buf [64]byte
		text := raw[1 : len(raw)-1]
		if needsUnescape(text) {
			text = appendUnescaped(buf[:0], text)
		}
		if ms, ok := parseRFC3339(text); ok {
			return ms, ""
		}
	}
	return 0, "an RFC 3339 timestamp string"
}

// objectOf reads raw, a JSON object or array, as an object attribute's stored form (cleanObject), with want "". It
// returns its type's zero on a fault, with want naming what the attribute wants.
func objectOf(raw []byte) (o any, want string) {
	if raw[0] == '{' || raw[0] == '[' {
		return cleanObject(raw), ""
	}
	return nil, "a JSON object or array"
}

func timeNote(isTime bool) string {
	if isTime {
		return " (the event time is never null or absent)"
	}
	return ""
}

func attrTypeFault(a Attr, at int, want string, raw []byte) error {
	return &DecodeError{Reason: DecodeType, Attr: a.Name, Offset: at,
		Msg: fmt.Sprintf("attribute %q (%v) at offset %d: want %s, found %s %s", a.Name, a.Type, at, want, jsonKind(raw[0]),
			excerpt(raw))}
}

// excerpt quotes at most 32 payload bytes with %q, so no control byte or malformed UTF-8 reaches a log line and
// no more than 64 payload bytes ever appear in a row, the quotes included.
func excerpt(raw []byte) string {
	if len(raw) > 32 {
		return fmt.Sprintf("%q…", raw[:32])
	}
	return fmt.Sprintf("%q", raw)
}

func jsonKind(c byte) string {
	switch c {
	case '"':
		return "a string"
	case '{':
		return "an object"
	case '[':
		return "an array"
	case 't', 'f':
		return "a boolean"
	case 'n':
		return "null"
	}
	return "a number"
}

// parseInt reads a JSON number as an int64: no fraction, no exponent, no overflow.
func parseInt(raw []byte) (int64, bool) {
	neg := raw[0] == '-'
	digits := raw
	if neg {
		digits = raw[1:]
	}
	if len(digits) == 0 {
		return 0, false
	}
	limit := uint64(math.MaxInt64)
	if neg {
		limit++
	}
	var u uint64
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, false
		}
		dgt := uint64(c - '0')
		if u > (limit-dgt)/10 {
			return 0, false
		}
		u = u*10 + dgt
	}
	switch {
	case !neg:
		return int64(u), true
	case u == limit:
		return math.MinInt64, true
	}
	return -int64(u), true
}
