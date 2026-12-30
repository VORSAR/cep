package event

import (
	"testing"
)

// The leaf benchmarks of the decoder: each reaches one function and the helpers a split
// gives it, makes one pass over a fixed list per iteration, and keeps its name, so a split commit's measure is
// comparable with the original's.

// BenchmarkDecoderValue: (*Decoder).value over benchPayload's precomputed spans, every attribute: the eight keys,
// the absent optional and the reserved slot, 10 accepts.
func BenchmarkDecoderValue(b *testing.B) {
	d := NewDecoder(benchPayloadSchema(b))
	payload := []byte(benchPayload)
	spans, closing := scanSpans(b, d, payload)
	for i := range spans {
		if _, err := d.value(payload, i, spans[i], closing); err != nil {
			b.Fatalf("attribute %d: %v", i, err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		for i := range spans {
			_, _ = d.value(payload, i, spans[i], closing)
		}
	}
}

// BenchmarkDecoderValueFaults: (*Decoder).value's error paths, 10 rejects: one type fault per type (s, i, d, f, b,
// ts, o), a required attribute null (rn), a required attribute missing (rm) and the time attribute null (t, an
// optional timestamp, still refused).
func BenchmarkDecoderValueFaults(b *testing.B) {
	s, err := NewSchema("S", []Attr{
		{Name: "s", Type: TString}, {Name: "i", Type: TInt}, {Name: "d", Type: TDuration}, {Name: "f", Type: TFloat},
		{Name: "b", Type: TBool}, {Name: "ts", Type: TTimestamp}, {Name: "o", Type: TObject},
		{Name: "rn", Type: TInt}, {Name: "rm", Type: TInt}, {Name: "t", Type: TTimestamp, Optional: true},
	}, 9)
	if err != nil {
		b.Fatal(err)
	}
	d := NewDecoder(s)
	payload := []byte(`{"s":1,"i":"x","d":2.5,"f":true,"b":0,"ts":"yesterday","o":5,"rn":null,"t":null}`)
	spans, closing := scanSpans(b, d, payload)
	for i := range spans {
		if _, err := d.value(payload, i, spans[i], closing); err == nil {
			b.Fatalf("attribute %d accepted; want a fault", i)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		for i := range spans {
			_, _ = d.value(payload, i, spans[i], closing)
		}
	}
}

// BenchmarkCleanObject: cleanObject over benchObjects.
func BenchmarkCleanObject(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		for _, o := range benchObjects {
			_ = cleanObject(o)
		}
	}
}

// BenchmarkCleanObjectLen: CleanObjectLen over benchObjects.
func BenchmarkCleanObjectLen(b *testing.B) {
	n := 0
	b.ReportAllocs()
	for b.Loop() {
		for _, o := range benchObjects {
			n += CleanObjectLen(o)
		}
	}
	_ = n
}

// BenchmarkCompactAndValid: compactAndValid over benchObjects.
func BenchmarkCompactAndValid(b *testing.B) {
	n := 0
	b.ReportAllocs()
	for b.Loop() {
		for _, o := range benchObjects {
			if compactAndValid(o) {
				n++
			}
		}
	}
	_ = n
}

// BenchmarkAppendUnescaped: appendUnescaped over benchEscapedBodies, each into one reused [128]byte.
func BenchmarkAppendUnescaped(b *testing.B) {
	var buf [128]byte
	n := 0
	b.ReportAllocs()
	for b.Loop() {
		for _, in := range benchEscapedBodies {
			n += len(appendUnescaped(buf[:0], in))
		}
	}
	_ = n
}

// TestTheSurrogatePairInputIsWrittenAsTwoEscapes: benchEscapedBodies[2] is the pair's two backslash-u escapes as
// text (12 bytes), so BenchmarkAppendUnescaped and the appendUnescaped pin reach the pair's branch; it decodes to
// U+1F600.
func TestTheSurrogatePairInputIsWrittenAsTwoEscapes(t *testing.T) {
	t.Parallel()
	if in := string(benchEscapedBodies[2]); in != `\ud83d\ude00` {
		t.Fatalf("benchEscapedBodies[2] = %q; want the pair's two escapes as text", in)
	}
	if got := string(appendUnescaped(nil, benchEscapedBodies[2])); got != string(rune(0x1F600)) {
		t.Fatalf("appendUnescaped(%q) = %q; want U+1F600", benchEscapedBodies[2], got)
	}
}

// BenchmarkScannerValue: (*scanner).value over each benchJSONValues input, one sub-benchmark named by the input.
func BenchmarkScannerValue(b *testing.B) {
	for _, in := range benchJSONValues {
		b.Run(string(in), func(b *testing.B) { benchScannerValue(b, in) })
	}
}

// BenchmarkScannerDocument: (*scanner).document over benchPayload, recording each member into spans built once.
func BenchmarkScannerDocument(b *testing.B) {
	d := NewDecoder(benchPayloadSchema(b))
	payload := []byte(benchPayload)
	spans, _ := scanSpans(b, d, payload)
	var info Decoded
	b.ReportAllocs()
	for b.Loop() {
		info = Decoded{}
		s := scanner{b: payload}
		_, _ = s.document(d, spans, &info)
	}
}

// BenchmarkScannerFaults: (*scanner).document over benchSyntaxFaults, the schema of
// TestScannerReportsEachSyntaxFaultAtItsOffset, each refused.
func BenchmarkScannerFaults(b *testing.B) {
	s, err := NewSchema("S", []Attr{{Name: "a", Type: TInt, Optional: true}, {Name: "o", Type: TObject, Optional: true}},
		ArrivalTime)
	if err != nil {
		b.Fatal(err)
	}
	d := NewDecoder(s)
	spans := make([]span, s.NumAttrs())
	var info Decoded
	for _, in := range benchSyntaxFaults {
		if sc := (scanner{b: in}); func() error { _, err := sc.document(d, spans, &info); return err }() == nil {
			b.Fatalf("%q accepted; want a syntax fault", in)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, in := range benchSyntaxFaults {
			sc := scanner{b: in}
			_, _ = sc.document(d, spans, &info)
		}
	}
}

// BenchmarkParseRFC3339 measures one pass over every case of rfc3339Cases (valid and invalid, every branch).
func BenchmarkParseRFC3339(b *testing.B) {
	inputs := rfc3339Inputs()
	var sum int64
	b.ReportAllocs()
	for b.Loop() {
		for _, in := range inputs {
			ms, _ := parseRFC3339(in)
			sum += ms
		}
	}
	_ = sum
}
