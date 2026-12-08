package event_test

import (
	"math/rand/v2"
	"strings"

	"github.com/vorsar/cep/internal/event"
)

// payloadGen builds the differential's payloads for one schema: a valid payload, then at most one mutation.
type payloadGen struct {
	r *rand.Rand
	s event.Schema
}

// member is one member of the payload object: key is the text between the key's quotes (it may hold escapes);
// val is raw JSON text, deliberately invalid in some mutations.
type member struct{ key, val string }

// Valid JSON values per attribute type, before mutation.
var validFor = map[event.Type][]string{
	event.TString: {`""`, `"alice"`, `"a\"b\\c\/d\b\f\n\r\t"`, `"\u00e9\u4e2d"`, `"\ud83d\ude00"`, "\"é中😀\"",
		`"text_invisibles"`, `"null"`, `"5"`, `"​"`, `"{}"`, `"\u0000"`},
	event.TInt: {`0`, `-0`, `1`, `-1`, `42`, `9223372036854775807`, `-9223372036854775808`, `9007199254740993`,
		`-9007199254740993`, `9007199254740992`},
	event.TFloat: {`0`, `-0`, `-0.0`, `0.0`, `1.5`, `-2.25e-3`, `1E2`, `1e+2`, `1e308`, `1.7976931348623157e308`,
		`-1.7976931348623157e308`, `5e-324`, `2e-324`, `1e-400`, `9007199254740993`, `123456789012345678901234567890`,
		`0.1`, `2.2250738585072014e-308`, `42`},
	event.TBool: {`true`, `false`},
	event.TTimestamp: {`"2026-11-04T10:00:00Z"`, `"2026-11-04T10:00:00.123456789+02:00"`, `"1969-12-31T23:59:59.9995Z"`,
		`"1970-01-01T00:00:00Z"`, `"2026-11-04T10:00:00.1Z"`, `"2026-11-04T15:30:00+05:30"`, `"2026-11-04T05:00:00-05:00"`,
		`"0001-01-01T00:00:00Z"`, `"9999-12-31T23:59:59.999999999Z"`, `"2024-02-29T00:00:00Z"`,
		`"2026-11-04T10:00:00Z"`, `"1900-01-01T00:00:00.5-00:00"`},
	event.TDuration: {`0`, `90000`, `-1`, `9223372036854775807`, `-9223372036854775808`, `3600000`},
	event.TObject: {`{}`, `[]`, `{"a":[1, 2]}`, `[ 1 , {"b" : null} ]`, `{"a":{"b":{"c":[true,false,null,"é"]}}}`,
		"{\"k\":\"\xff\"}", `{"a":1,"a":2}`, `[[[]]]`, `{"text_invisibles":true}`, "{\n\t\"x\" : [ ]\n}"},
}

// Syntactically valid JSON values that are wrong for each attribute type (the decode rule: no coercion; out of range).
var invalidFor = map[event.Type][]string{
	event.TString: {`5`, `-1.5`, `true`, `false`, `{}`, `[]`, `{"a":"b"}`, `["x"]`},
	event.TInt: {`1.0`, `-0.0`, `1e3`, `1E+2`, `9223372036854775808`, `-9223372036854775809`,
		`123456789012345678901234567890`, `0.5`, `"5"`, `true`, `{}`, `[]`, `1e400`},
	event.TFloat:     {`1e400`, `-1e400`, `1.7976931348623159e308`, `"1.5"`, `true`, `{}`, `[1.5]`, `"NaN"`},
	event.TBool:      {`"true"`, `1`, `0`, `{}`, `[]`, `"false"`},
	event.TTimestamp: {`1762243200123`, `0`, `"2026-02-30T00:00:00Z"`, `"bad"`, `""`, `true`, `{}`, `["2026-11-04T10:00:00Z"]`, `"2026-11-04"`},
	event.TDuration:  {`1.5`, `"90s"`, `9e4`, `9223372036854775808`, `true`, `{}`, `"90000"`},
	event.TObject:    {`"x"`, `"{}"`, `1`, `-0`, `true`, `false`, `""`},
}

// Values that break the document's syntax wherever they stand.
var syntaxBad = []string{`01`, `+1`, `.5`, `1.`, `-`, `1e`, `NaN`, `Infinity`, `-Infinity`, `True`, `nul`, `'a'`,
	`"abc`, `"\x"`, `"\u12"`, `[1,]`, `{"a":1,}`, `{"a"}`, `{1:2}`, `[1 2]`, `0x10`, `1_000`, ``, `-01`, `1.e3`,
	`1e+`, `"\uD83D\u"`, `tRue`, "\"a\tb\"", `"\U0041"`, `"\'"`}

// RFC 3339 edge forms (input forms, the strict reader): valid, invalid, and the ones time.Parse reads differently
// from the strict reader. The oracle (oracleRFC3339Ms) decides.
var tsForms = []string{`"2026-11-04T10:00:00Z"`, `"2026-11-04t10:00:00Z"`, `"2026-11-04T10:00:00z"`,
	`"2026-11-04T10:00Z"`, `"2026-02-30T00:00:00Z"`, `"2026-11-04T10:00:00"`, `"2026-11-04 10:00:00Z"`,
	`"2026-11-04T10:00:00.Z"`, `"2026-11-04T10:00:00.1234567891Z"`, `"2026-11-04T10:00:00,123Z"`,
	`"2026-11-04T24:00:00Z"`, `"2026-11-04T23:59:60Z"`, `"2026-11-04T10:00:00+24:00"`, `"2026-11-04T10:00:00+0200"`,
	`"+2026-11-04T10:00:00Z"`, `"12026-11-04T10:00:00Z"`, `"2026-1-04T10:00:00Z"`, `" 2026-11-04T10:00:00Z"`,
	`"2026-11-04T10:00:00Z "`, `""`, `"2026-11-04T10:00:00-00:00"`, `"2026-11-04T10:00:00+23:59"`,
	`"2026-11-04T10:00:00+00:60"`, `"2026-13-01T00:00:00Z"`, `"2026-00-10T00:00:00Z"`, `"2026-11-00T00:00:00Z"`,
	`"2023-02-29T00:00:00Z"`, `"1900-02-29T00:00:00Z"`, `"2000-02-29T00:00:00Z"`, `"2026-11-04T10:00:00.000Z"`,
	`"2026-11-04T10:00:00.999999999-23:59"`, `"2026-11-04T1:00:00Z"`, `"0000-01-01T00:00:00Z"`,
	`"1969-12-31T23:59:59.999999999Z"`, `"1969-12-31T23:59:59.0000001Z"`, `"1960-06-15T12:34:56.7891-11:30"`,
	`"2026-11-04T10:00:00.1+02:00"`, `"2026-11-04T10:00:00.12Z"`, `"2026-11-04T10:00:00.123Z"`,
	`"2026-11-04T10:00:00.1234Z"`, `"2026-11-04T10:00:00.12345Z"`, `"2026-11-04T10:00:00.123456Z"`,
	`"2026-11-04T10:00:00.1234567Z"`, `"2026-11-04T10:00:00.12345678Z"`, `"2026-11-04T10:00:00.123456789Z"`,
	`"2026-11-04T10:00:00.5Z"`, "\"2026-11-04T10:00:00\xffZ\"", `"2026-11-04T10:00:00Z\u0000"`,
	`"2026-W45-3T10:00:00Z"`, `"20261104T100000Z"`, `1762243200123`, `1.7622432e12`,
	`"2026-11-04t10:00:00.5z"`, `"2016-12-31T23:59:60Z"`, `"2016-12-31T23:59:60.5+01:00"`, `"2016-12-31T23:59:60.999999z"`,
	`"2026-11-04T10:30:60-05:30"`, `"2026-11-04T10:00:61Z"`, `"2026-11-04T10:00:00,5Z"`, `"2026-11-04T10:0:00Z"`,
	`"2026-11-04T10:00:0Z"`, `"2026-11-4T10:00:00Z"`, `"2026-11-04T10:00:00+1:00"`, `"2026-11-04T10:00:00+25:00"`,
	`"2026-11-04T10:00:00-24:00"`, `"0000-02-29T00:00:00Z"`, `"2026-04-31T00:00:00Z"`, `"2026-11-04T10:00:00.9999999999Z"`,
	`"9999-12-31T23:59:59-23:59"`, `"0000-01-01T00:00:00+23:59"`, `"２026-11-04T10:00:00Z"`, `"2026-11-04T10:00:00Zz"`,
	`"2026-11-04T10:00:00+02:00Z"`, `"2026-11-04\u007410:00:00\u007a"`, `"2026-11-04T10:00:00.5"`}

var intExtremes = []string{`9223372036854775807`, `-9223372036854775808`, `9223372036854775808`,
	`-9223372036854775809`, `9007199254740993`, `-9007199254740993`, `-0`, `1.0`, `1e3`, `0e0`, `-0e-0`, `00`,
	`18446744073709551615`, `99999999999999999999`, `1E18`, `-1`, `0.0`}

var floatExtremes = []string{`1e400`, `-1e400`, `1e-400`, `-1e-400`, `5e-324`, `4.9e-324`, `2.4703282292062327e-324`,
	`2.4703282292062328e-324`, `1.7976931348623157e308`, `1.7976931348623158e308`, `1.7976931348623159e308`, `-0`,
	`-0.0`, `0e-999`, "1" + strings.Repeat("0", 400), "0." + strings.Repeat("0", 400) + "1",
	`123456789012345678901234567890e-10`, strings.Repeat("9", 800), `-0e0`, `0.30000000000000004`,
	`9007199254740993`, `9007199254740995`, `1e23`, `8.98846567431158e307`}

var escapedStrings = []string{`"\ud83d"`, `"\ude00x"`, `"\ud83dA"`, `"\ud83d\ud83d"`, `"\ud83d\ude00"`,
	`"\u0000"`, `"\u001F"`, `"\uffff"`, `"\ufffe"`, `"\ud800\udc00"`, `"\udbff\udfff"`, `"a\\u0041"`, `"\""`,
	`"\\"`, `"\"`, `"\ud83d\\ude00"`, `"\udc00\ud800"`, `"\u00"`, `"\uZZZZ"`, `"\ud83d\u12"`, `"\/\/"`}

var badUTF8 = []string{"\xff", "\xfe", "\x80", "\xc0\xaf", "\xe2\x82", "\xed\xa0\x80", "\xf4\x90\x80\x80",
	"\xf0\x9f\x98", "\xc3", "\xef\xbf\xbf", "\xef\xbb\xbf", "\xf8\x88\x80\x80\x80", "\xe0\x80\xaf"}

var unknownKeys = []string{"extra", "x", "", "V", "S", "user ", `user2`, `é`, "nested", "a.b",
	"text_invisible", "TS", `\ud83d`, "k\xff"}

var invisiblesKeys = []string{event.InvisiblesAttr, `\u0074ext_invisibles`, `text_invisible\u0073`}

var nestedValues = []string{`{"a":{"b":[1,2,{"c":null}]}}`, deep(50), deepObj(50), `[{"x":[{"y":[]}]}]`,
	"{\"\xff\":\"\xfe\"}", `{"a":"\ud83d"}`, `[1e400, 01e0]`}

var trailingBytes = []string{" ", "\n", "\t\r\n ", "x", "{}", ",", "\x00", "]", "}", "null", " {\"a\":1}", "\f", "\xef\xbb\xbf",
	"/", "//c", "\v", "\xc2\xa0"}

var leadingBytes = []string{" ", "\n\t", "\r\n", "\xef\xbb\xbf", "\f", "\v", "\xc2\xa0", "x", "[", "\x00", " "}

var topLevelDocuments = []string{"", " ", "null", " null ", "[]", `[{}]`, `"s"`, `5`, `-0`, `true`, `false`, "{", "}", "{}",
	" {} ", `{"":1}`, `{"a":1}`, "[", `"`, "nul", "\xef\xbb\xbf{}", "{}{}", `{"a"}`, `{,}`, `{"a":1}}`, "\n"}

var flipBytes = []byte{'"', '\\', '{', '}', '[', ']', ',', ':', ' ', 'n', '0', '-', '.', 'e', 0x00, 0x1f, 0x7f, 0x80,
	0xff, 'u', 't', 'Z'}

var validWS = []string{"", "", "", "", "", " ", "\n", "\t", "\r\n", "  "}

// stringPieces are the pieces payloadGen.value builds a random string value from: raw runes, and escapes written as text.
var stringPieces = []string{"a", "Z", "0", " ", "é", "中", "😀", `\n`, `\"`, `\\`, `\u00e9`, `\ud83d\ude00`, `​`, "\x7f", `\/`}

// The mutation classes, each applied at most once to a valid payload.
var mutationClasses = []string{"valid", "valid", "typeswap", "null", "absent", "repeat-valid-then-invalid",
	"repeat-invalid-then-valid", "repeat-valid-valid", "repeat-syntax", "unknown", "invisibles", "escapes", "utf8",
	"control", "int-extreme", "float-extreme", "rfc3339", "nesting", "trailing", "leading", "toplevel", "truncate",
	"byte-flip", "byte-delete", "byte-insert", "key-escape", "key-case", "syntax-value"}
