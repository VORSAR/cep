package playback

import (
	"testing"
)

// hpRepeat is an endless log: prefix once, then line and its newline forever, so Next always has the same record.
type hpRepeat struct {
	data []byte
	off  int
	loop int
}

func newRepeatingLog(prefix, line string) *hpRepeat {
	return &hpRepeat{data: []byte(prefix + line + "\n"), loop: len(prefix)}
}

func (r *hpRepeat) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		c := copy(p[n:], r.data[r.off:])
		n += c
		r.off += c
		if r.off == len(r.data) {
			r.off = r.loop
		}
	}
	return n, nil
}

// recordLine is one of the replay path's fixed records, read against readerTestApp: S(k string, ts timestamp) timed by ts,
// A(k string) of `time arrival`, and the table T(k string, v int) keyed by k.
type recordLine struct {
	name      string
	recording bool // read after the recording header
	kind      RecordKind
	line      string
}

// recordLinesPerKind are eight record kinds, each a line Next can read again and again: a repeated arrival or tick
// is not earlier than the previous one.
func recordLinesPerKind() []recordLine {
	return []recordLine{
		{"fixture_event", false, RecEvent, `{"attrs":{"k":"ab","ts":"` + recordingStart + `"},"stream":"S"}`},
		{"arrival_event", false, RecEvent, `{"attrs":{"k":"ab"},"stream":"A","ts":"` + recordingStart + `"}`},
		{"recording_event", true, RecEvent, `{"arrival":"` + recordingStart + `","attrs":{"k":"ab","ts":"` + recordingStart + `"},"stream":"S"}`},
		{"table_put", false, RecTable, `{"op":"put","row":{"k":"a","v":1},"table":"T"}`},
		{"table_delete", false, RecTable, `{"op":"delete","row":{"k":"a"},"table":"T"}`},
		{"batch_end", false, RecBatchEnd, `{"batch_end":"b","stream":"S"}`},
		{"tick", true, RecTick, `{"tick":"` + recordingStart + `"}`},
		{"rejected", true, RecRejected, `{"arrival":"` + recordingStart + `","rejected":{"attr":"k","reason":"type"},"stream":"S"}`},
	}
}

// repeatingReader is a Reader over c's line repeated forever, past the recording header for a recording kind.
func repeatingReader(t testing.TB, c recordLine) *Reader {
	t.Helper()
	prefix := ""
	if c.recording {
		prefix = recordingHeader + "\n"
	}
	rd, err := NewReader(newRepeatingLog(prefix, c.line), readerTestApp(t))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	if c.recording {
		if rec, err := rd.Next(); err != nil || rec.Kind != RecHeader {
			t.Fatalf("the header: %+v, %v", rec, err)
		}
	}
	return rd
}

func BenchmarkReaderNext(b *testing.B) {
	for _, c := range recordLinesPerKind() {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			rd := repeatingReader(b, c)
			for b.Loop() {
				if _, err := rd.Next(); err != nil {
					b.Fatalf("Next: %v", err)
				}
			}
		})
	}
}

func BenchmarkReadLine(b *testing.B) {
	b.ReportAllocs()
	rd := repeatingReader(b, recordLinesPerKind()[2])
	for b.Loop() {
		if _, err := rd.readLine(); err != nil {
			b.Fatalf("readLine: %v", err)
		}
	}
}
