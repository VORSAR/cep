package event

import (
	"testing"
)

// The payload shapes that stress the object walkers and the scanner: a heavily indented object for the walkers, and an
// escape-dense string, a \u-dense string and a document with many members for the scanner. Each input is built once,
// before its benchmark's loop.

// BenchmarkCleanIndentedObject: cleanObject, CleanObjectLen and compactAndValid over indentedObject.
func BenchmarkCleanIndentedObject(b *testing.B) {
	in := indentedObject()
	b.Run("cleanObject", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = cleanObject(in)
		}
	})
	b.Run("CleanLen", func(b *testing.B) {
		n := 0
		b.ReportAllocs()
		for b.Loop() {
			n += CleanObjectLen(in)
		}
		_ = n
	})
	b.Run("compactAndValid", func(b *testing.B) {
		n := 0
		b.ReportAllocs()
		for b.Loop() {
			if compactAndValid(in) {
				n++
			}
		}
		_ = n
	})
}

// benchScannerValue runs (*scanner).value over in, a fresh scanner each, after checking it is accepted whole.
func benchScannerValue(b *testing.B, in []byte) {
	b.Helper()
	if s := (scanner{b: in}); s.value() != nil || s.i != len(in) {
		b.Fatalf("%q not accepted whole", in)
	}
	b.ReportAllocs()
	for b.Loop() {
		s := scanner{b: in}
		_ = s.value()
	}
}

// BenchmarkScannerEscapeDenseString: (*scanner).value over escapeDenseString.
func BenchmarkScannerEscapeDenseString(b *testing.B) { benchScannerValue(b, escapeDenseString()) }

// BenchmarkScannerUnicodeDenseString: (*scanner).value over unicodeDenseString.
func BenchmarkScannerUnicodeDenseString(b *testing.B) { benchScannerValue(b, unicodeDenseString()) }

// BenchmarkScannerManyMembers: (*scanner).document over manyMembers' payload, recording each member into spans
// built once.
func BenchmarkScannerManyMembers(b *testing.B) {
	schema, payload := manyMembers(b)
	d := NewDecoder(schema)
	spans, _ := leafSpans(b, d, payload)
	var info Decoded
	b.ReportAllocs()
	for b.Loop() {
		info = Decoded{}
		s := scanner{b: payload}
		_, _ = s.document(d, spans, &info)
	}
}
