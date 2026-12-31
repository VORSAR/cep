package event_test

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vorsar/cep/internal/event"
)

// The schemas the decoder's tests run over, by name. The differential's five cover every type, required and
// optional, a `time <attr>` stream (required and optional time attribute) and `time arrival` streams, and a
// declared text_invisibles; the one-attribute ones carry the hand-written cases.
func testSchemas(t testing.TB) map[string]event.Schema {
	t.Helper()
	return map[string]event.Schema{
		// The differential's.
		"every": mustSchema(t, "every", event.ArrivalTime, req("s", event.TString), req("i", event.TInt),
			req("f", event.TFloat), req("b", event.TBool), req("t", event.TTimestamp), req("d", event.TDuration),
			req("o", event.TObject)),
		"everyopt": mustSchema(t, "everyopt", event.ArrivalTime, opt("s", event.TString), opt("i", event.TInt),
			opt("f", event.TFloat), opt("b", event.TBool), opt("t", event.TTimestamp), opt("d", event.TDuration),
			opt("o", event.TObject)),
		"timed": mustSchema(t, "timed", 0, req("ts", event.TTimestamp), req("user", event.TString),
			opt("n", event.TInt), req("score", event.TFloat), opt("d", event.TDuration), opt("o", event.TObject),
			opt("ok", event.TBool)),
		"timedopt": mustSchema(t, "timedopt", 1, opt("msg", event.TString), opt("at", event.TTimestamp),
			req(event.InvisiblesAttr, event.TBool), req("o", event.TObject)),
		"inv": mustSchema(t, "inv", event.ArrivalTime, opt(event.InvisiblesAttr, event.TBool),
			opt("s", event.TString), req("i", event.TInt)),
		// The hand-written cases'.
		"S":    mustSchema(t, "S", event.ArrivalTime, req("v", event.TString)),
		"I":    mustSchema(t, "I", event.ArrivalTime, req("n", event.TInt)),
		"F":    mustSchema(t, "F", event.ArrivalTime, req("f", event.TFloat)),
		"B":    mustSchema(t, "B", event.ArrivalTime, req("b", event.TBool)),
		"T":    mustSchema(t, "T", 0, req("ts", event.TTimestamp)),
		"Topt": mustSchema(t, "Topt", 0, opt("ts", event.TTimestamp), opt("msg", event.TString)),
		"TA":   mustSchema(t, "TA", event.ArrivalTime, req("at", event.TTimestamp)),
		"D":    mustSchema(t, "D", event.ArrivalTime, req("d", event.TDuration)),
		"O":    mustSchema(t, "O", event.ArrivalTime, req("o", event.TObject)),
		"U":    mustSchema(t, "U", event.ArrivalTime, req("user", event.TString)),
		"Opt":  mustSchema(t, "Opt", event.ArrivalTime, opt("v", event.TString), opt("n", event.TInt), opt("o", event.TObject)),
		"Inv":  mustSchema(t, "Inv", event.ArrivalTime, req(event.InvisiblesAttr, event.TBool), req("s", event.TString)),
		"Two":  mustSchema(t, "Two", event.ArrivalTime, req("a", event.TInt), req("b", event.TString)),
	}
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

func vObj(s string) event.Value { return event.Value{Kind: event.TObject, Obj: s} }

// decodeCase is one hand-written case. A nil want is a rejection with reason and attr. at fixes the error's Offset
// (the error contract): b[Offset:] starts with at; "$" is len(b); "}end" is the object's closing brace (the last '}'); withOff
// gives an exact offset. An empty at with no withOff checks bounds only.
type decodeCase struct {
	name     string
	schema   string
	in       string
	want     []event.Value
	ts       int64
	unknown  int
	reserved bool
	reason   event.DecodeReason
	attr     string
	at       string
	off      int
	hasOff   bool
}

// deep nests n arrays: "[[…]]".
func deep(n int) string { return strings.Repeat("[", n) + strings.Repeat("]", n) }

// deepObj nests n objects: {"a":{"a":…1…}}.
func deepObj(n int) string { return strings.Repeat(`{"a":`, n) + "1" + strings.Repeat("}", n) }

// handCases is one sub-test per row of the decode rule's table and per rule, each expectation written out.
var handCases = []decodeCase{
	// string (the decode rule's table; the U+FFFD rule)
	accepts("string/plain", "S", `{"v":"alice"}`, vStr("alice")),
	accepts("string/empty", "S", `{"v":""}`, vStr("")),
	accepts("string/simple escapes", "S", `{"v":"a\"b\\c\/d\b\f\n\r\t"}`, vStr("a\"b\\c/d\b\f\n\r\t")),
	accepts("string/u escapes", "S", `{"v":"\u00e9\u4E2D\u0041"}`, vStr("é中A")),
	accepts("string/surrogate pair", "S", `{"v":"\ud83d\ude00"}`, vStr("😀")),
	accepts("string/lone high surrogate", "S", `{"v":"\ud83d"}`, vStr("�")),
	accepts("string/lone low surrogate", "S", `{"v":"\ude00x"}`, vStr("�x")),
	accepts("string/high then a non-surrogate escape", "S", `{"v":"\ud83dA"}`, vStr("�A")),
	accepts("string/high then high", "S", `{"v":"\ud83d\ud83d"}`, vStr("��")),
	accepts("string/high then plain text", "S", `{"v":"\ud83dab"}`, vStr("�ab")),
	accepts("string/escaped NUL", "S", `{"v":"a\u0000b"}`, vStr("a\x00b")),
	accepts("string/raw multibyte", "S", "{\"v\":\"é中😀\"}", vStr("é中😀")),
	accepts("string/raw DEL", "S", "{\"v\":\"\x7f\"}", vStr("\x7f")),
	accepts("string/malformed byte", "S", "{\"v\":\"a\xffb\"}", vStr("a�b")),
	accepts("string/truncated sequence, one U+FFFD per byte", "S", "{\"v\":\"a\xe2\x82\"}", vStr("a��")),
	accepts("string/encoded surrogate, one U+FFFD per byte", "S", "{\"v\":\"\xed\xa0\x80\"}", vStr("���")),
	accepts("string/overlong encoding", "S", "{\"v\":\"\xc0\xaf\"}", vStr("��")),
	accepts("string/above U+10FFFF", "S", "{\"v\":\"\xf4\x90\x80\x80\"}", vStr("����")),
	accepts("string/invisible code point kept", "S", `{"v":"a​b"}`, vStr("a​b")),
	rejects("string/raw control character", "S", "{\"v\":\"a\x01b\"}", syn, "", "\x01"),
	rejects("string/raw newline", "S", "{\"v\":\"a\nb\"}", syn, "", "\n"),
	rejects("string/unknown escape", "S", `{"v":"\x41"}`, syn, "", "x41"),
	rejects("string/short u escape", "S", `{"v":"\u12"}`, syn, "", `"}`),
	rejects("string/number", "S", `{"v":5}`, typ, "v", "5}"),
	rejects("string/bool", "S", `{"v":true}`, typ, "v", "true"),
	rejects("string/object", "S", `{"v":{"x":"y"}}`, typ, "v", `{"x"`),
	rejects("string/null", "S", `{"v":null}`, null, "v", "null"),
	rejects("string/absent", "S", `{}`, miss, "v", "}end"),

	// int (the decode rule's table)
	accepts("int/plain", "I", `{"n":42}`, vInt(42)),
	accepts("int/negative zero", "I", `{"n":-0}`, vInt(0)),
	accepts("int/max", "I", `{"n":9223372036854775807}`, vInt(math.MaxInt64)),
	accepts("int/min", "I", `{"n":-9223372036854775808}`, vInt(math.MinInt64)),
	accepts("int/2^53+1 kept exact", "I", `{"n":9007199254740993}`, vInt(9007199254740993)),
	accepts("int/-(2^53+1) kept exact", "I", `{"n":-9007199254740993}`, vInt(-9007199254740993)),
	rejects("int/fraction", "I", `{"n":1.0}`, typ, "n", "1.0"),
	rejects("int/negative zero fraction", "I", `{"n":-0.0}`, typ, "n", "-0.0"),
	rejects("int/exponent", "I", `{"n":1e3}`, typ, "n", "1e3"),
	rejects("int/overflow", "I", `{"n":9223372036854775808}`, typ, "n", "9223372036854775808"),
	rejects("int/underflow", "I", `{"n":-9223372036854775809}`, typ, "n", "-9223372036854775809"),
	rejects("int/huge", "I", `{"n":123456789012345678901234567890}`, typ, "n", "123456789012345678901234567890"),
	rejects("int/string, no coercion", "I", `{"n":"5"}`, typ, "n", `"5"`),
	rejects("int/bool", "I", `{"n":true}`, typ, "n", "true"),
	rejects("int/leading zero is syntax", "I", `{"n":01}`, syn, "", "1}"),
	rejects("int/plus sign is syntax", "I", `{"n":+1}`, syn, "", "+1"),

	// float (the decode rule's table)
	accepts("float/plain", "F", `{"f":1.5}`, vFloat(1.5)),
	accepts("float/integer literal", "F", `{"f":3}`, vFloat(3)),
	accepts("float/exponent", "F", `{"f":-2.5E-3}`, vFloat(-0.0025)),
	accepts("float/negative zero stays -0", "F", `{"f":-0}`, vFloat(math.Copysign(0, -1))),
	accepts("float/negative zero fraction", "F", `{"f":-0.0}`, vFloat(math.Copysign(0, -1))),
	accepts("float/positive zero", "F", `{"f":0}`, vFloat(0)),
	accepts("float/max", "F", `{"f":1.7976931348623157e308}`, vFloat(math.MaxFloat64)),
	accepts("float/smallest denormal", "F", `{"f":5e-324}`, vFloat(math.SmallestNonzeroFloat64)),
	accepts("float/underflow to zero", "F", `{"f":1e-400}`, vFloat(0)),
	accepts("float/2^53+1 rounds to even", "F", `{"f":9007199254740993}`, vFloat(9007199254740992)),
	rejects("float/overflow", "F", `{"f":1e400}`, typ, "f", "1e400"),
	rejects("float/negative overflow", "F", `{"f":-1e400}`, typ, "f", "-1e400"),
	rejects("float/just above max", "F", `{"f":1.7976931348623159e308}`, typ, "f", "1.79"),
	rejects("float/string", "F", `{"f":"1.5"}`, typ, "f", `"1.5"`),
	rejects("float/NaN is syntax", "F", `{"f":NaN}`, syn, "", "NaN"),
	rejects("float/leading dot is syntax", "F", `{"f":.5}`, syn, "", ".5"),

	// bool (the decode rule's table)
	accepts("bool/true", "B", `{"b":true}`, vBool(true)),
	accepts("bool/false", "B", `{"b":false}`, vBool(false)),
	rejects("bool/string", "B", `{"b":"true"}`, typ, "b", `"true"`),
	rejects("bool/number", "B", `{"b":1}`, typ, "b", "1}"),
	rejects("bool/capitalised is syntax", "B", `{"b":True}`, syn, "", "True"),

	// timestamp (the decode rule's table; input forms; SEM §1.1)
	accepts("timestamp/Z", "T", `{"ts":"2026-11-04T10:00:00Z"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/offset and nanoseconds to UTC ms", "T", `{"ts":"2026-11-04T10:00:00.123456789+02:00"}`,
		vTs(ms20261104T08_123)).withTs(ms20261104T08_123),
	accepts("timestamp/positive half-hour offset", "T", `{"ts":"2026-11-04T15:30:00+05:30"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/negative offset", "T", `{"ts":"2026-11-04T05:00:00-05:00"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/one fraction digit", "T", `{"ts":"2026-11-04T10:00:00.1Z"}`, vTs(ms20261104T10+100)).withTs(ms20261104T10 + 100),
	accepts("timestamp/sub-ms rounds down", "T", `{"ts":"2026-11-04T10:00:00.0009999Z"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/pre-1970 rounds toward minus infinity", "T", `{"ts":"1969-12-31T23:59:59.9995Z"}`, vTs(-1)).withTs(-1),
	accepts("timestamp/pre-1970 tiny fraction", "T", `{"ts":"1969-12-31T23:59:59.0001Z"}`, vTs(-1000)).withTs(-1000),
	accepts("timestamp/the epoch", "T", `{"ts":"1970-01-01T00:00:00Z"}`, vTs(0)).withTs(0),
	accepts("timestamp/leap day", "T", `{"ts":"2024-02-29T00:00:00Z"}`, vTs(ms20240229)).withTs(ms20240229),
	accepts("timestamp/year 1", "T", `{"ts":"0001-01-01T00:00:00Z"}`, vTs(ms00010101)).withTs(ms00010101),
	accepts("timestamp/year 9999", "T", `{"ts":"9999-12-31T23:59:59.999999999Z"}`, vTs(ms99991231)).withTs(ms99991231),
	accepts("timestamp/escaped text", "T", `{"ts":"2026-11-04T10\u003a00:00Z"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/not the time attribute: Ts 0", "TA", `{"at":"2026-11-04T10:00:00Z"}`, vTs(ms20261104T10)),
	rejects("timestamp/a number is an error", "T", `{"ts":1762243200123}`, typ, "ts", "1762243200123"),
	rejects("timestamp/Feb 30", "T", `{"ts":"2026-02-30T00:00:00Z"}`, typ, "ts", `"2026-02-30`),
	rejects("timestamp/Feb 29 outside a leap year", "T", `{"ts":"2023-02-29T00:00:00Z"}`, typ, "ts", `"2023`),
	accepts("timestamp/lowercase t", "T", `{"ts":"2026-11-04t10:00:00Z"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/lowercase z", "T", `{"ts":"2026-11-04T10:00:00z"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/lowercase t and z with a fraction", "T", `{"ts":"2026-11-04t10:00:00.5z"}`, vTs(ms20261104T10+500)).withTs(ms20261104T10 + 500),
	accepts("timestamp/escaped lowercase t", "T", `{"ts":"2026-11-04\u007410:00:00Z"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/minus zero offset is UTC", "T", `{"ts":"2026-11-04T10:00:00-00:00"}`, vTs(ms20261104T10)).withTs(ms20261104T10),
	accepts("timestamp/offset +23:59", "T", `{"ts":"2026-11-04T10:00:00+23:59"}`, vTs(ms20261104T10-86340000)).withTs(ms20261104T10 - 86340000),
	accepts("timestamp/leap second reads as :59.999", "T", `{"ts":"2016-12-31T23:59:60Z"}`, vTs(ms20161231T235959_999)).withTs(ms20161231T235959_999),
	accepts("timestamp/leap second with a fraction and an offset", "T", `{"ts":"2016-12-31T23:59:60.5+01:00"}`,
		vTs(ms20161231T225959_999)).withTs(ms20161231T225959_999),
	accepts("timestamp/leap second, any fraction", "T", `{"ts":"2016-12-31T23:59:60.0001Z"}`, vTs(ms20161231T235959_999)).withTs(ms20161231T235959_999),
	accepts("timestamp/leap second in any minute", "T", `{"ts":"2026-11-04T23:59:60Z"}`, vTs(ms20261104T235959_999)).withTs(ms20261104T235959_999),
	accepts("timestamp/ten fraction digits, past the third dropped", "T", `{"ts":"2026-11-04T10:00:00.9999999999Z"}`,
		vTs(ms20261104T10+999)).withTs(ms20261104T10 + 999),
	accepts("timestamp/year 0, a leap year", "T", `{"ts":"0000-01-01T00:00:00Z"}`, vTs(ms00000101)).withTs(ms00000101),
	accepts("timestamp/Feb 29 of 2000", "T", `{"ts":"2000-02-29T00:00:00Z"}`, vTs(ms20000229)).withTs(ms20000229),
	// Read by its UTC instant, which lies past 9999 (10000-01-01T23:58:59Z).
	rejects("timestamp/year 9999 west of UTC is past RFC 3339's years in UTC", "T", `{"ts":"9999-12-31T23:59:59-23:59"}`, typ, "ts", `"9999`),
	rejects("timestamp/offset +24:00", "T", `{"ts":"2026-11-04T10:00:00+24:00"}`, typ, "ts", `"2026`),
	rejects("timestamp/offset minute 60", "T", `{"ts":"2026-11-04T10:00:00+00:60"}`, typ, "ts", `"2026`),
	rejects("timestamp/offset without a colon", "T", `{"ts":"2026-11-04T10:00:00+0200"}`, typ, "ts", `"2026`),
	rejects("timestamp/comma fraction", "T", `{"ts":"2026-11-04T10:00:00,5Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/one-digit hour", "T", `{"ts":"2026-11-04T1:00:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/one-digit minute", "T", `{"ts":"2026-11-04T10:0:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/one-digit month", "T", `{"ts":"2026-1-04T10:00:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/five-digit year", "T", `{"ts":"12026-11-04T10:00:00Z"}`, typ, "ts", `"1202`),
	rejects("timestamp/empty fraction", "T", `{"ts":"2026-11-04T10:00:00.Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/leading space", "T", `{"ts":" 2026-11-04T10:00:00Z"}`, typ, "ts", `" 2026`),
	rejects("timestamp/trailing space", "T", `{"ts":"2026-11-04T10:00:00Z "}`, typ, "ts", `"2026`),
	rejects("timestamp/Feb 29 of 1900", "T", `{"ts":"1900-02-29T00:00:00Z"}`, typ, "ts", `"1900`),
	rejects("timestamp/April 31", "T", `{"ts":"2026-04-31T00:00:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/second 61", "T", `{"ts":"2026-11-04T10:00:61Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/fullwidth digit", "T", `{"ts":"２026-11-04T10:00:00Z"}`, typ, "ts", `"２`),
	rejects("timestamp/no seconds", "T", `{"ts":"2026-11-04T10:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/no offset", "T", `{"ts":"2026-11-04T10:00:00"}`, typ, "ts", `"2026`),
	rejects("timestamp/space for T", "T", `{"ts":"2026-11-04 10:00:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/hour 24", "T", `{"ts":"2026-11-04T24:00:00Z"}`, typ, "ts", `"2026`),
	rejects("timestamp/empty", "T", `{"ts":""}`, typ, "ts", `""`),
	rejects("timestamp/malformed UTF-8 inside", "T", "{\"ts\":\"2026-11-04T10:00:00\xffZ\"}", typ, "ts", `"2026`),
	rejects("timestamp/bool", "T", `{"ts":true}`, typ, "ts", "true"),
	rejects("timestamp/time attribute null", "T", `{"ts":null}`, null, "ts", "null"),
	rejects("timestamp/time attribute absent", "T", `{"x":1}`, miss, "ts", "}end"),
	rejects("timestamp/optional time attribute absent", "Topt", `{"msg":"hi"}`, miss, "ts", "}end"),
	rejects("timestamp/optional time attribute null", "Topt", `{"ts":null,"msg":"hi"}`, null, "ts", "null"),
	accepts("timestamp/optional time attribute present", "Topt", `{"ts":"2026-11-04T10:00:00Z"}`,
		vTs(ms20261104T10), vNull(event.TString)).withTs(ms20261104T10),

	// duration (the decode rule's table; input forms)
	accepts("duration/90000 ms", "D", `{"d":90000}`, vDur(90000)),
	accepts("duration/negative", "D", `{"d":-1}`, vDur(-1)),
	accepts("duration/max", "D", `{"d":9223372036854775807}`, vDur(math.MaxInt64)),
	accepts("duration/min", "D", `{"d":-9223372036854775808}`, vDur(math.MinInt64)),
	rejects("duration/fraction", "D", `{"d":1.5}`, typ, "d", "1.5"),
	rejects("duration/exponent", "D", `{"d":9e4}`, typ, "d", "9e4"),
	rejects("duration/overflow", "D", `{"d":9223372036854775808}`, typ, "d", "9223"),
	rejects("duration/text", "D", `{"d":"90s"}`, typ, "d", `"90s"`),

	// object (the decode rule's table; input forms), cleaned at decode into cleanObject's stored form: compact, member
	// order and every token's text kept, malformed UTF-8 replaced with U+FFFD
	accepts("object/stored compact", "O", `{"o":{"a":[1, 2]}}`, vObj(`{"a":[1,2]}`)),
	accepts("object/array with inner whitespace compacted", "O", "{\"o\":[ 1 ,\n{\"b\" : null} ]}", vObj(`[1,{"b":null}]`)),
	accepts("object/empty", "O", `{"o":{}}`, vObj(`{}`)),
	accepts("object/empty array", "O", `{"o":[]}`, vObj(`[]`)),
	accepts("object/surrounding whitespace is not kept", "O", "{\"o\" :\t {\"a\":1}  \n}", vObj(`{"a":1}`)),
	accepts("object/escapes kept as written", "O", `{"o":{"k":"é\n"}}`, vObj(`{"k":"é\n"}`)),
	// "\xff" is one malformed byte: one U+FFFD (EF BF BD), raw, not an escape
	accepts("object/malformed UTF-8 replaced", "O", "{\"o\":{\"k\":\"\xff\"}}", vObj("{\"k\":\"\uFFFD\"}")),
	accepts("object/inner repeated keys kept", "O", `{"o":{"a":1,"a":2}}`, vObj(`{"a":1,"a":2}`)),
	accepts("object/nesting at the limit", "O", `{"o":`+deep(9999)+`}`, vObj(deep(9999))),
	accepts("object/object nesting at the limit", "O", `{"o":`+deepObj(9999)+`}`, vObj(deepObj(9999))),
	rejects("object/nesting past the limit", "O", `{"o":`+deep(10000)+`}`, syn, "", "").withOff(5 + 9999),
	rejects("object/object nesting past the limit", "O", `{"o":`+deepObj(10000)+`}`, syn, "", "").withOff(5 + 9999*5),
	rejects("object/string", "O", `{"o":"x"}`, typ, "o", `"x"`),
	rejects("object/JSON text in a string", "O", `{"o":"{}"}`, typ, "o", `"{}"`),
	rejects("object/number", "O", `{"o":1}`, typ, "o", "1}"),
	rejects("object/bool", "O", `{"o":false}`, typ, "o", "false"),
	rejects("object/null", "O", `{"o":null}`, null, "o", "null"),
	rejects("object/trailing comma inside is syntax", "O", `{"o":[1,]}`, syn, "", "]}"),

	// optional attributes (the decode rule's step 3)
	accepts("optional/all absent", "Opt", `{}`, vNull(event.TString), vNull(event.TInt), vNull(event.TObject)),
	accepts("optional/all null", "Opt", `{"v":null,"n":null,"o":null}`, vNull(event.TString), vNull(event.TInt), vNull(event.TObject)),
	accepts("optional/mixed", "Opt", `{"n":7}`, vNull(event.TString), vInt(7), vNull(event.TObject)),
	rejects("optional/a wrong type is still DecodeType", "Opt", `{"n":"x"}`, typ, "n", `"x"`),

	// repeated keys (last key wins; earlier occurrences are checked for syntax only)
	accepts("repeat/last wins", "U", `{"user":"alice","user":"root"}`, vStr("root")),
	accepts("repeat/invalid then valid", "I", `{"n":"oops","n":5}`, vInt(5)),
	accepts("repeat/null then valid", "I", `{"n":null,"n":5}`, vInt(5)),
	accepts("repeat/nested earlier occurrence", "I", `{"n":{"deep":[1,{"x":null}]},"n":7}`, vInt(7)),
	accepts("repeat/escaped key repeats the plain one", "U", `{"user":"alice","\u0075ser":"root"}`, vStr("root")),
	rejects("repeat/valid then invalid", "I", `{"n":5,"n":"oops"}`, typ, "n", `"oops"`),
	rejects("repeat/valid then null", "I", `{"n":5,"n":null}`, null, "n", "null"),
	rejects("repeat/an earlier occurrence is still syntax-checked", "I", `{"n":01,"n":5}`, syn, "", `1,"n"`),
	rejects("repeat/an earlier occurrence past the depth limit", "O", `{"o":`+deep(10000)+`,"o":{}}`, syn, "", "").withOff(5 + 9999),

	// unknown keys (the decode rule's step 2), counted per occurrence
	accepts("unknown/counted per occurrence", "S", `{"v":"a","extra":1,"extra":{"x":[1]},"V":true}`, vStr("a")).withUnknown(3),
	accepts("unknown/nested at the limit", "S", `{"x":`+deep(9999)+`,"v":"a"}`, vStr("a")).withUnknown(1),
	accepts("unknown/malformed UTF-8 in the key", "S", "{\"v\":\"a\",\"k\xff\":1}", vStr("a")).withUnknown(1),
	accepts("unknown/escaped key matches a declared name", "S", `{"\u0076":"a"}`, vStr("a")),
	rejects("unknown/nested past the limit", "S", `{"x":`+deep(10000)+`,"v":"a"}`, syn, "", "").withOff(5 + 9999),
	rejects("unknown/names are case-sensitive", "S", `{"V":"a"}`, miss, "v", "}end"),

	// text_invisibles (SPEC §4.2; the decode rule's step 2)
	accepts("invisibles/ignored and noted", "S", `{"v":"a","text_invisibles":true}`, vStr("a")).withReserved(),
	accepts("invisibles/any JSON type", "S", `{"text_invisibles":{"x":[1,"y"]},"v":"a"}`, vStr("a")).withReserved(),
	accepts("invisibles/escaped key", "S", `{"v":"a","text\u005finvisibles":1}`, vStr("a")).withReserved(),
	accepts("invisibles/repeated", "S", `{"v":"a","text_invisibles":1,"text_invisibles":2}`, vStr("a")).withReserved(),
	accepts("invisibles/case differs: unknown", "S", `{"v":"a","Text_Invisibles":true}`, vStr("a")).withUnknown(1),
	accepts("invisibles/declared slot absent is false", "Inv", `{"s":"a"}`, vBool(false), vStr("a")),
	accepts("invisibles/declared slot ignores true", "Inv", `{"s":"a","text_invisibles":true}`, vBool(false), vStr("a")).withReserved(),
	accepts("invisibles/declared slot ignores null", "Inv", `{"text_invisibles":null,"s":"a"}`, vBool(false), vStr("a")).withReserved(),
	accepts("invisibles/declared slot ignores a wrong type", "Inv", `{"s":"a","text_invisibles":"x"}`, vBool(false), vStr("a")).withReserved(),

	// the document (the decode rule's step 1)
	accepts("document/whitespace around", "S", " \t\r\n{ \"v\" : \"a\" }\n ", vStr("a")),
	rejects("document/empty", "S", ``, syn, "", "$"),
	rejects("document/only whitespace", "S", "  \n", syn, "", "$"),
	rejects("document/null", "S", `null`, syn, "", "").withOff(0),
	rejects("document/array", "S", `[{"v":"a"}]`, syn, "", "").withOff(0),
	rejects("document/string", "S", `"v"`, syn, "", "").withOff(0),
	rejects("document/number", "S", `5`, syn, "", "").withOff(0),
	rejects("document/true", "S", `true`, syn, "", "").withOff(0),
	rejects("document/BOM", "S", "\xef\xbb\xbf{\"v\":\"a\"}", syn, "", "\xef"),
	rejects("document/trailing data", "S", `{"v":"a"}x`, syn, "", "x"),
	rejects("document/a second object", "S", `{"v":"a"} {}`, syn, "", "{}"),
	rejects("document/trailing NUL", "S", "{\"v\":\"a\"}\x00", syn, "", "\x00"),
	rejects("document/form feed is not whitespace", "S", "\f{\"v\":\"a\"}", syn, "", "\f"),
	rejects("document/truncated", "S", `{"v":"a"`, syn, "", "$"),
	rejects("document/truncated in a string", "S", `{"v":"a`, syn, "", "$"),
	rejects("document/trailing comma", "S", `{"v":"a",}`, syn, "", "}"),
	rejects("document/unquoted key", "S", `{v:"a"}`, syn, "", `v:`),
	rejects("document/single quotes", "S", `{"v":'a'}`, syn, "", "'a'"),

	// which fault is reported: syntax first, then the first attribute in schema order (the decode rule's steps 1 and 3)
	rejects("precedence/missing before a later type error", "Two", `{"b":5}`, miss, "a", "}end"),
	rejects("precedence/schema order, not payload order", "Two", `{"b":5,"a":"x"}`, typ, "a", `"x"`),
	rejects("precedence/null after a valid attribute", "Two", `{"a":1,"b":null}`, null, "b", "null"),
	rejects("precedence/syntax over an earlier type error", "Two", `{"a":"x","b":5`, syn, "", "$"),
	rejects("precedence/trailing data over a type error", "Two", `{"a":"x","b":"y"} x`, syn, "", "x"),

	// the error contract: the message never echoes more than 64 payload bytes
	rejects("message/long string for an int", "I", `{"n":"`+long200+`"}`, typ, "n", `"qz`),
	rejects("message/long unknown key then a fault", "I", `{"`+long200+`":1,"n":true}`, typ, "n", "true"),
	rejects("message/long garbage", "S", `{"v":"a"}`+long200, syn, "", "qz"),
	rejects("message/long control bytes", "S", `{"v":"`+strings.Repeat("\x01", 200)+`"}`, syn, "", "\x01").withOff(6),
	rejects("message/long malformed UTF-8 for an int", "I", `{"n":"`+strings.Repeat("\xff", 200)+`"}`, typ, "n", "\"\xff"),
	rejects("message/newlines and escapes for an int", "I", "{\"n\":\""+strings.Repeat("a\\n\\u0000\\\"", 30)+"\"}", typ, "n", `"a\n`),
	rejects("message/raw newline in a string", "S", "{\"v\":\"a\nb\n\"}", syn, "", "\nb"),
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
