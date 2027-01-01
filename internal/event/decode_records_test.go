package event_test

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// The two decoders side by side on the name text_invisibles: in a stream's event it is the engine's flag, in a record
// that is no event an attribute or an unknown key like any other.

// flagNameCase is a payload that holds the key text_invisibles and what each decoder makes of it under one schema.
type flagNameCase struct {
	name     string
	attrs    []event.Attr
	payload  string
	asEvent  outcome // NewDecoder's
	asRecord outcome // NewRecordDecoder's
}

// accepted is a decode that gives values, with unknown undeclared keys, and reserved when the flag's name was ignored.
func accepted(unknown int, reserved bool, values ...event.Value) outcome {
	return outcome{ok: true, values: values, dec: event.Decoded{Unknown: unknown, Reserved: reserved}}
}

// flagNameCases spell the key plainly, with an escape, and more than once; the schema does not declare it, or declares
// it as a required bool, an optional bool or a string.
func flagNameCases() []flagNameCase {
	plain := []event.Attr{req("s", event.TString)}
	flag := []event.Attr{req(event.InvisiblesAttr, event.TBool), req("s", event.TString)}
	optional := []event.Attr{req("s", event.TString), opt(event.InvisiblesAttr, event.TBool)}
	text := []event.Attr{req("s", event.TString), req(event.InvisiblesAttr, event.TString)}
	a, no := vStr("a"), vBool(false)
	return []flagNameCase{
		{"not declared", plain, `{"text_invisibles":true,"s":"a"}`, accepted(0, true, a), accepted(1, false, a)},
		{"not declared, escaped", plain, `{"s":"a","text\u005finvisibles":{"x":1}}`, accepted(0, true, a),
			accepted(1, false, a)},
		{"not declared, twice, beside an unknown key", plain, `{"text_invisibles":1,"z":2,"\u0074ext_invisibles":3,"s":"a"}`,
			accepted(1, true, a), accepted(3, false, a)},
		{"a required bool, true", flag, `{"text_invisibles":true,"s":"a"}`, accepted(0, true, no, a),
			accepted(0, false, vBool(true), a)},
		{"a required bool, escaped", flag, `{"s":"a","text_invisible\u0073":true}`, accepted(0, true, no, a),
			accepted(0, false, vBool(true), a)},
		{"a required bool, twice: the last wins", flag, `{"text_invisibles":"x","s":"a","text_invisibles":true}`,
			accepted(0, true, no, a), accepted(0, false, vBool(true), a)},
		{"a required bool, absent", flag, `{"s":"a"}`, accepted(0, false, no, a),
			rejected(event.DecodeMissing, event.InvisiblesAttr, 8)},
		{"a required bool, null", flag, `{"text_invisibles":null,"s":"a"}`, accepted(0, true, no, a),
			rejected(event.DecodeNull, event.InvisiblesAttr, 19)},
		{"a required bool, a string", flag, `{"text_invisibles":"x","s":"a"}`, accepted(0, true, no, a),
			rejected(event.DecodeType, event.InvisiblesAttr, 19)},
		{"an optional bool, true", optional, `{"s":"a","text_invisibles":true}`, accepted(0, true, a, no),
			accepted(0, false, a, vBool(true))},
		{"an optional bool, null", optional, `{"s":"a","text_invisibles":null}`, accepted(0, true, a, no),
			accepted(0, false, a, vNull(event.TBool))},
		{"an optional bool, absent", optional, `{"s":"a"}`, accepted(0, false, a, no),
			accepted(0, false, a, vNull(event.TBool))},
		{"a string", text, `{"s":"a","text_invisibles":"b"}`, accepted(0, true, a, no), accepted(0, false, a, vStr("b"))},
	}
}

// TestNewDecoderSkipsInvisiblesAttrDeclaredOrNot: a stream's decoder reads over the key text_invisibles whatever its
// value: it notes it in Reserved, never counts it in Unknown, and a declared attribute of the name decodes as false.
func TestNewDecoderSkipsInvisiblesAttrDeclaredOrNot(t *testing.T) {
	t.Parallel()
	for _, c := range flagNameCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := mustSchema(t, "S", event.ArrivalTime, c.attrs...)
			got := decodeSafe(event.NewDecoder(s), []byte(c.payload), nil)
			if d := disagreement(s, []byte(c.payload), c.asEvent, got); d != "" {
				t.Errorf("Decode(%s): %s", c.payload, d)
			}
		})
	}
}

// TestNewRecordDecoderReadsInvisiblesAttrAsAnyOtherName: the decoder of a record that is no event decodes a declared
// attribute text_invisibles by its type, its last occurrence counting and its absence, its null and its wrong type each
// a fault; not declared, the key is counted in Unknown each time. Reserved stays false.
func TestNewRecordDecoderReadsInvisiblesAttrAsAnyOtherName(t *testing.T) {
	t.Parallel()
	for _, c := range flagNameCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := mustSchema(t, "S", event.ArrivalTime, c.attrs...)
			got := decodeSafe(event.NewRecordDecoder(s), []byte(c.payload), nil)
			if d := disagreement(s, []byte(c.payload), c.asRecord, got); d != "" {
				t.Errorf("Decode(%s): %s", c.payload, d)
			}
		})
	}
}
