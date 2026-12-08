package event

import (
	"fmt"
	"strings"
	"testing"
)

// leafSpans scans payload whole for d and returns each attribute's span and the closing brace's offset, the state
// (*Decoder).value reads.
func leafSpans(tb testing.TB, d *Decoder, payload []byte) ([]span, int) {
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

// leafSyntaxFaults are the rows of TestScannerFaultsEachOperand (scanner_operands_test.go) that end in a scanner
// syntax fault before the whole payload is read as one value: 16 of its 28 rows. The other 12 are 4 accepted
// objects and 8 numbers that scan whole and are then refused as no object at offset 0.
var leafSyntaxFaults = [][]byte{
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
