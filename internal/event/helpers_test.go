package event

import (
	"fmt"
	"strings"
	"testing"
)

// benchPayload is the 8-attribute payload of BenchmarkDecoderValue, BenchmarkScannerDocument and the Decode pin.
const benchPayload = `{"s":"alpha","i":7,"d":1500,"f":2.5,"b":true,"ts":"2026-01-01T10:00:00Z","o":{"x":[1,2]},"x":null}`

// benchPayloadSchema declares the payload's eight keys, then an optional attribute the payload leaves out and the
// reserved InvisiblesAttr slot: ten attributes, each value accepted. ts is the time attribute.
func benchPayloadSchema(tb testing.TB) Schema {
	tb.Helper()
	s, err := NewSchema("S", []Attr{
		{Name: "s", Type: TString}, {Name: "i", Type: TInt}, {Name: "d", Type: TDuration}, {Name: "f", Type: TFloat},
		{Name: "b", Type: TBool}, {Name: "ts", Type: TTimestamp}, {Name: "o", Type: TObject},
		{Name: "x", Type: TString, Optional: true}, {Name: "absent", Type: TInt, Optional: true},
		{Name: InvisiblesAttr, Type: TBool},
	}, 5)
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

// scanSpans scans payload whole for d and returns each attribute's span and the closing brace's offset, the state
// (*Decoder).value reads.
func scanSpans(tb testing.TB, d *Decoder, payload []byte) ([]span, int) {
	tb.Helper()
	spans := make([]span, d.schema.NumAttrs())
	var info Decoded
	s := scanner{b: payload}
	closing, err := s.document(d, spans, &info)
	if err != nil {
		tb.Fatal(err)
	}
	return spans, closing
}

// benchObjects are the walkers' six objects: compact; spaced with a tab, a newline and a carriage return; escapes
// and é, compact; a malformed \xff; a literal U+FFFD; a valid é, spaced.
var benchObjects = [][]byte{
	[]byte(`{"a":1,"b":[true,null],"c":"x"}`),
	[]byte("{\t\"a\":\n1,\r\"b\": [true,null]}"),
	[]byte(`{"k":"a\"b\\c\/déé"}`),
	[]byte("{\"k\":\"\xffab\"}"),
	[]byte("{\"k\":\"\xef\xbf\xbd\"}"),
	[]byte(`{"é": "é"}`),
}

// benchEscapedBodies are appendUnescaped's inputs, scanned string bodies: every simple escape; a valid é (a
// multi-byte rune kept); a surrogate pair written as two \u escapes (😀); a high surrogate followed by x (U+FFFD); a
// malformed byte (U+FFFD); a 40-byte ASCII run with one \n escape.
var benchEscapedBodies = [][]byte{
	[]byte(`a\"b\\c\/d\n\t\r\b\f`),
	[]byte("é"),
	[]byte(`\ud83d\ude00`),
	[]byte(`\ud800x`),
	[]byte("\xffab"),
	[]byte(`abcdefghijklmnopqrst\nuvwxyzABCDEFGHIJKL`),
}

// benchJSONValues are (*scanner).value's inputs, each accepted whole: nested objects and arrays with every literal,
// a signed exponent and a string with é and an escape; an array of numbers and a string; a negative zero with a
// fraction and a signed exponent.
var benchJSONValues = [][]byte{
	[]byte(`{"a":{"b":[1,-2.5e+3,true,false,null]},"c":"xé\n"}`),
	[]byte(`[0,1e5,"s"]`),
	[]byte(`-0.0E-1`),
}

// benchSyntaxFaults are the rows of TestScannerReportsEachSyntaxFaultAtItsOffset (scanner_operands_test.go) that end
// in a scanner syntax fault before the whole payload is read as one value: 16 of its 28 rows. The other 12 are 4
// accepted objects and 8 numbers that scan whole and are then refused as no object at offset 0.
var benchSyntaxFaults = [][]byte{
	[]byte(`{`),
	[]byte(`{"o":{`),
	[]byte(`{"a":1,`),
	[]byte(`{"a":1,x`),
	[]byte(`{"o":{"a":1,`),
	[]byte(`{"o":{"a":1,x`),
	[]byte(`-`),
	[]byte(`/`),
	[]byte(`:`),
	[]byte(`"\`),
	[]byte(`"\u12`),
	[]byte(`"\u12g4"`),
	[]byte(`12x`),
	[]byte(`1.`),
	[]byte(`1x`),
	[]byte(`1e`),
}

// indentedObject is a pretty-printed object indented 8 spaces per level, four levels deep, six members a level (one
// of them the next level's object), its values short strings, numbers and literals: about half its bytes are
// whitespace outside strings.
func indentedObject() []byte {
	values := []string{`"alpha-value"`, `12345.678`, `true`, `"beta-value"`, `null`}
	var b []byte
	var obj func(depth int)
	obj = func(depth int) {
		pad := strings.Repeat(" ", 8*(depth+1))
		b = append(b, "{\n"...)
		for k := range 6 {
			if k > 0 {
				b = append(b, ",\n"...)
			}
			b = fmt.Appendf(b, "%s\"member%d\": ", pad, k)
			if k == 5 && depth < 3 {
				obj(depth + 1)
				continue
			}
			b = append(b, values[k%len(values)]...)
		}
		b = append(b, '\n')
		b = append(b, strings.Repeat(" ", 8*depth)...)
		b = append(b, '}')
	}
	obj(0)
	return b
}

// escapeDenseString is a JSON string of 64 runs of `ab\"cd\n`: an escaped quote or line feed every three bytes.
func escapeDenseString() []byte {
	return []byte(`"` + strings.Repeat(`ab\"cd\n`, 64) + `"`)
}

// unicodeDenseString is a JSON string of 32 runs of a, a \u escape of U+00E9, b and a surrogate pair's two \u escapes
// (U+1F600): a \u escape every few bytes, half of the escaped characters surrogate pairs.
func unicodeDenseString() []byte {
	return []byte(`"` + strings.Repeat("a\\u00e9b\\ud83d\\ude00", 32) + `"`)
}

// manyMembers is a schema of 48 optional attributes, m00 to m47, an int, a string, a float and a bool in turn, and a
// compact payload holding each once, in order.
func manyMembers(tb testing.TB) (Schema, []byte) {
	tb.Helper()
	types := []Type{TInt, TString, TFloat, TBool}
	values := []string{`-421`, `"member text"`, `3.25e-2`, `false`}
	attrs := make([]Attr, 0, 48)
	b := []byte{'{'}
	for k := range 48 {
		attrs = append(attrs, Attr{Name: fmt.Sprintf("m%02d", k), Type: types[k%4], Optional: true})
		if k > 0 {
			b = append(b, ',')
		}
		b = fmt.Appendf(b, "\"m%02d\":%s", k, values[k%4])
	}
	b = append(b, '}')
	s, err := NewSchema("Many", attrs, ArrivalTime)
	if err != nil {
		tb.Fatal(err)
	}
	return s, b
}
