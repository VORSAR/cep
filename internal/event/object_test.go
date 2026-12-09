package event_test

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vorsar/cep/internal/event"
)

// The object rule: an object value is stored as its JSON text in compact form. Every
// whitespace byte outside a string is removed (JSON whitespace: space, tab, LF, CR); member order and every token's
// text are kept, a string's escapes included; malformed UTF-8 inside a string becomes U+FFFD, as the U+FFFD rule does for a
// string attribute (one U+FFFD per byte that does not start a valid rune, as encoding/json's Unmarshal does). Each
// expected text below is derived by hand from those rules.

// objCase is one payload's object attribute and the text the object rule stores.
type objCase struct {
	name string
	in   string // the object attribute's JSON text, placed as {"o":<in>}
	want string // Value.Obj after the decode
}

var objCases = []objCase{
	{
		// Pretty-printed with LF, tabs, spaces and CR between every token, nested objects and arrays.
		name: "pretty-printed",
		in:   "{\n\t\"id\" : 7 ,\n\t\"tags\" : [ \"a\" , \"b\" ] ,\r\n\t\"geo\" : {\n\t\t\"lat\" : 1.5 ,\n\t\t\"pts\" : [ [ 1 , 2 ] , [ ] , { } ]\n\t}\n}",
		want: `{"id":7,"tags":["a","b"],"geo":{"lat":1.5,"pts":[[1,2],[],{}]}}`,
	},
	{
		// Members stay in payload order (not sorted), a repeated inner key included.
		name: "member order kept",
		in:   `{ "z" : 1 , "a" : 2 , "m" : [ 3 ] , "a" : 4 }`,
		want: `{"z":1,"a":2,"m":[3],"a":4}`,
	},
	{
		// Escapes stay exactly as written: \u00e9 is not turned into é, a raw é is not escaped, \/ is not
		// simplified, and the escaped key stays escaped.
		name: "string escapes kept as written",
		in:   `{ "k" : "\u00e9 é \n \" \\ \/ \t \ud83d\ude00" , "\u0041" : "\u2028" }`,
		want: `{"k":"\u00e9 é \n \" \\ \/ \t \ud83d\ude00","\u0041":"\u2028"}`,
	},
	{
		// Whitespace inside a string, in keys and values, is string content: kept.
		name: "whitespace inside strings kept",
		in:   `{ "a b" : "  x   y  " , "c" : [ " " , "" ] }`,
		want: `{"a b":"  x   y  ","c":[" ",""]}`,
	},
	{
		// Every token's text is kept: a number is not reformatted (1.50 stays 1.50, 1E+2 stays 1E+2, -0 stays -0).
		name: "number text kept",
		in:   `[ 1.50 , 1E+2 , -0 , 0.0e-0 , true , false , null ]`,
		want: `[1.50,1E+2,-0,0.0e-0,true,false,null]`,
	},
	{
		// "\xff": one bad byte, one U+FFFD. "\xed\xa0\x80" is a UTF-8-encoded surrogate: none of its three bytes
		// starts a valid rune, so three U+FFFD. "\xe2\x82" is a truncated 3-byte sequence: two U+FFFD. In the key
		// too. Each U+FFFD is the raw three bytes EF BF BD, not an escape.
		name: "malformed UTF-8 replaced",
		in:   "{ \"k\xff\" : \"a\xffb\" , \"s\" : \"\xed\xa0\x80\" , \"t\" : [ \"\xe2\x82\" ] }",
		want: "{\"k\uFFFD\":\"a\uFFFDb\",\"s\":\"\uFFFD\uFFFD\uFFFD\",\"t\":[\"\uFFFD\uFFFD\"]}",
	},
	{
		// Valid UTF-8 beyond ASCII is kept: a 2-, 3- and 4-byte rune.
		name: "valid UTF-8 kept",
		in:   `{ "é" : "€ 😀" }`,
		want: `{"é":"€ 😀"}`,
	},
	{
		// Already compact and valid: stored unchanged.
		name: "already compact unchanged",
		in:   `{"a":[1,{"b":null}],"c":"x y","d":"\n"}`,
		want: `{"a":[1,{"b":null}],"c":"x y","d":"\n"}`,
	},
	{
		// An array is an object attribute's top value too.
		name: "array top value",
		in:   "[ 1 ,\n [ 2 , { } ] , \"s t\" ,\t{ \"k\" : [ ] } ]",
		want: `[1,[2,{}],"s t",{"k":[]}]`,
	},
}

// TestObjectStoredCompact decodes each case through the real Decoder and compares the stored text.
func TestObjectStoredCompact(t *testing.T) {
	t.Parallel()
	s := mustSchema(t, "O", event.ArrivalTime, req("o", event.TObject))
	d := event.NewDecoder(s)
	for _, c := range objCases {
		t.Run(c.name, func(t *testing.T) {
			payload := `{"o":` + c.in + `}`
			got, _, err := d.Decode([]byte(payload), nil)
			if err != nil {
				t.Fatalf("Decode(%q): %v", payload, err)
			}
			want := vObj(c.want)
			if len(got) != 1 || !sameValue(got[0], want) {
				t.Fatalf("Decode(%q):\n got  %v\n want %s", payload, got, showValue(want))
			}
		})
	}
}

// TestObjectMalformedUTF8AsString checks the object rule's "as for a string attribute": the bytes a string
// attribute replaces are the bytes an object's string replaces. "a\xffb\xed\xa0\x80\xe2\x82" decodes, as a string
// attribute, to "a" U+FFFD "b" then five U+FFFD (the U+FFFD rule, derived by hand as above), and inside an object to the same runes.
func TestObjectMalformedUTF8AsString(t *testing.T) {
	t.Parallel()
	const bad = "a\xffb\xed\xa0\x80\xe2\x82"
	const replaced = "a\uFFFDb\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD"
	s := mustSchema(t, "SO", event.ArrivalTime, req("s", event.TString), req("o", event.TObject))
	got, _, err := event.NewDecoder(s).Decode([]byte(`{"s":"`+bad+`","o":["`+bad+`"]}`), nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got[0].Str != replaced {
		t.Fatalf("string attribute: got %q, want %q (malformed UTF-8 becomes U+FFFD)", got[0].Str, replaced)
	}
	if want := `["` + replaced + `"]`; !sameValue(got[1], vObj(want)) {
		t.Fatalf("object attribute: got %s, want Obj %q (its compact JSON text, malformed UTF-8 replaced as in a string)", showValue(got[1]), want)
	}
}

// backslash is the one backslash this file types: each JSON escape below is written as backslash+"…".
const backslash = "\\"

// replaceBadUTF8ThenCompact is the object rule's oracle: malformed UTF-8 replaced byte by byte with U+FFFD (the U+FFFD rule), then json.Compact.
func replaceBadUTF8ThenCompact(t *testing.T, raw string) string {
	t.Helper()
	var fixed []byte
	for i := 0; i < len(raw); {
		r, n := utf8.DecodeRuneInString(raw[i:])
		if r == utf8.RuneError && n == 1 {
			fixed = utf8.AppendRune(fixed, utf8.RuneError)
		} else {
			fixed = append(fixed, raw[i:i+n]...)
		}
		i += n
	}
	var out bytes.Buffer
	if err := json.Compact(&out, fixed); err != nil {
		t.Fatalf("json.Compact(%q): %v", fixed, err)
	}
	return out.String()
}

// TestDecodeStoresRandomObjectsInTheCleanForm: generated objects with deep nesting, whitespace everywhere, escapes (an escaped
// quote and backslash next to the closing quote included) and malformed bytes at a string's very end, at an object's
// end and inside keys: the stored text equals the oracle, and the same string attribute read through the U+FFFD rule agrees on
// every replacement.
func TestDecodeStoresRandomObjectsInTheCleanForm(t *testing.T) {
	t.Parallel()
	sch, err := event.NewSchema("S", []event.Attr{{Name: "o", Type: event.TObject}, {Name: "s", Type: event.TString, Optional: true}}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	dec := event.NewDecoder(sch)
	ws := []string{"", " ", "\t", "\n", "\r", " \r\n\t "}
	strs := []string{`"a"`, `"` + backslash + `""`, `"` + backslash + backslash + `"`, `"x` + backslash + `"` + backslash + backslash + `"`, `"` + "\xff" + `"`,
		`"ab` + "\xe2\x82" + `"`, `"` + "\xed\xa0\x80" + backslash + "u0041" + `"`, `"` + backslash + "ud800" + `"`, `" { } [ ] , : "`, `""`}
	rng := rand.New(rand.NewPCG(3, 4))
	var gen func(depth int) string
	gen = func(depth int) string {
		w := func() string { return ws[rng.IntN(len(ws))] }
		if depth > 0 && rng.IntN(3) != 0 {
			n := rng.IntN(3)
			var b strings.Builder
			if rng.IntN(2) == 0 {
				b.WriteString("{" + w())
				for i := range n {
					if i > 0 {
						b.WriteString("," + w())
					}
					b.WriteString(strs[rng.IntN(len(strs))] + w() + ":" + w() + gen(depth-1) + w())
				}
				b.WriteString("}")
			} else {
				b.WriteString("[" + w())
				for i := range n {
					if i > 0 {
						b.WriteString("," + w())
					}
					b.WriteString(gen(depth-1) + w())
				}
				b.WriteString("]")
			}
			return b.String()
		}
		return []string{strs[rng.IntN(len(strs))], "-0", "1.5E+3", "true", "null", "{}", "[]"}[rng.IntN(7)]
	}
	for n := range 3000 {
		obj := gen(1 + rng.IntN(40))
		if obj[0] != '{' && obj[0] != '[' {
			obj = "[" + obj + "]"
		}
		s := strs[rng.IntN(len(strs))]
		line := `{"o":` + obj + `,"s":` + s + `}`
		vals, _, err := dec.Decode([]byte(line), nil)
		if err != nil {
			if strings.Count(obj, "[")+strings.Count(obj, "{") > 9000 {
				continue
			}
			t.Fatalf("#%d: %q: %v", n, line, err)
		}
		if got, want := vals[0].Obj.(string), replaceBadUTF8ThenCompact(t, obj); got != want {
			t.Fatalf("#%d: object %q stored as %q, want %q", n, obj, got, want)
		}
		var viaJSON string
		if err := json.Unmarshal([]byte(replaceBadUTF8ThenCompact(t, s)), &viaJSON); err == nil && !strings.Contains(s, backslash+"ud800") {
			if vals[1].Str != viaJSON {
				t.Fatalf("#%d: string %q decoded %q, encoding/json %q", n, s, vals[1].Str, viaJSON)
			}
		}
	}
}

// TestIsRecordableObjectAcceptsOnlyCleanTextWithinTheLineDepth: an object value a log line holds as it is — valid, compact, its
// UTF-8 well formed, nested within the line's limit — and nothing else.
func TestIsRecordableObjectAcceptsOnlyCleanTextWithinTheLineDepth(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		`{"a":1}`:          true,
		`[1,{"b":[]}]`:     true,
		`{ "a": 1 }`:       false,
		`{"a":`:            false,
		`{"a":1}x`:         false,
		`"a string"`:       false,
		"{\"a\":\"\xff\"}": false,
		``:                 false,
		strings.Repeat("[", 9998) + strings.Repeat("]", 9998): true,
		strings.Repeat("[", 9999) + strings.Repeat("]", 9999): false,
	} {
		if got := event.IsRecordableObject(text); got != want {
			t.Errorf("IsRecordableObject(%.30q): %v, want %v", text, got, want)
		}
	}
}
