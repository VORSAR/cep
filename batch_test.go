package cep_test

// The batch-close signal: EndBatch through an Input, counted and recorded; and what a batch id may be.

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/playback"
)

// TestEndBatchIsRecordedAndCounted: 3 rows in batch b1, EndBatch b1 and b2 → Batches 2; the recording holds the
// batch_end record after the batch's last event; EndBatch("") is an error; after Stop it is ErrStopped and AfterDrain.
func TestEndBatchIsRecordedAndCounted(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var buf bytes.Buffer
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithRecording(&buf))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i := 1; i <= 3; i++ {
		if err := in.SendRow(ctx, "b1", fcRow("a", int64(i), fcAt(float64(i)))); err != nil {
			t.Fatalf("SendRow: %v", err)
		}
	}
	if err := in.EndBatch(ctx, "b1"); err != nil {
		t.Fatalf("EndBatch(b1): %v", err)
	}
	if err := in.EndBatch(ctx, "b2"); err != nil {
		t.Fatalf("EndBatch(b2): %v", err)
	}
	if err := in.EndBatch(ctx, ""); err == nil {
		t.Error("EndBatch(\"\"): nil; want an error")
	}
	fcStop(t, ctx, h)
	if err := in.EndBatch(ctx, "b3"); !errors.Is(err, cep.ErrStopped) {
		t.Errorf("EndBatch after Stop: %v; want ErrStopped", err)
	}
	if n := len(sink.Received()); n != 3 {
		t.Errorf("%d outputs; want 3 (the signal changes no output)", n)
	}
	st := fcStats(t, ctx, h)
	if ss := st.Streams["S"]; ss.Batches != 2 || ss.AfterDrain != 1 {
		t.Errorf("Streams[S] %+v; want Batches 2, AfterDrain 1", ss)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var events, batchEnd int
	for i, l := range lines {
		if strings.Contains(l, `"batch_end":"b1"`) {
			batchEnd = i
			if !strings.Contains(l, `"stream":"S"`) {
				t.Errorf("batch_end line %q; want the stream named", l)
			}
		}
		if strings.Contains(l, `"batch":"b1"`) || (batchEnd == 0 && strings.Contains(l, `"event"`)) {
			events = i
		}
	}
	if batchEnd == 0 || batchEnd < events {
		t.Errorf("recording:\n%s\nwant the batch_end record for b1 after the batch's last event", buf.String())
	}
	if !strings.Contains(buf.String(), `"batch_end":"b2"`) {
		t.Errorf("recording lacks the batch_end record for b2")
	}
}

// TestABatchIDIsRecordedExactlyOrRefused: SendRow and EndBatch refuse an id that a recording cannot copy, and the
// refusal changes no counter and no record; every id they take, up to the longest, reads back from the recording as
// it was given. Once the app is stopped, such an id is not counted in AfterDrain either.
func TestABatchIDIsRecordedExactlyOrRefused(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var buf bytes.Buffer
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithRecording(&buf))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	const malformed, longest = "b\xff", 2_796_159 // a recording line's 16 MiB less 256 and the name S, over six
	plain, nuls := strings.Repeat("b", longest+1), strings.Repeat("\x00", longest+1)
	taken := []string{"b\uFFFD", "b\x00", plain[:longest], nuls[:longest]}

	for i, id := range taken[:2] {
		if err := in.SendRow(ctx, id, fcRow("a", int64(i), fcAt(1))); err != nil {
			t.Fatalf("SendRow in the batch %q: %v; want nil", id, err)
		}
	}
	if err := in.SendRow(ctx, malformed, fcRow("a", 2, fcAt(1))); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("SendRow in a batch of malformed UTF-8: %v; want refused for it", err)
	}
	for _, id := range taken {
		if err := in.EndBatch(ctx, id); err != nil {
			t.Fatalf("EndBatch of an id of %d bytes: %v; want nil", len(id), err)
		}
	}
	for id, want := range map[string]string{malformed: "UTF-8", plain: "2796159", nuls: "2796159"} {
		if err := in.EndBatch(ctx, id); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("EndBatch of an id of %d bytes: %v; want refused, the error holding %q", len(id), err, want)
		}
	}
	fcStop(t, ctx, h)
	for _, id := range []string{malformed, plain, "b3"} {
		if err := in.EndBatch(ctx, id); !errors.Is(err, cep.ErrStopped) {
			t.Errorf("EndBatch after Stop, an id of %d bytes: %v; want ErrStopped", len(id), err)
		}
	}

	st := fcStats(t, ctx, h)
	if ss := st.Streams["S"]; ss != (cep.StreamStats{Batches: 4, AfterDrain: 1}) {
		t.Errorf("Streams[S] %+v; want Batches 4, AfterDrain 1 (b3) and every other 0", ss)
	}
	if st.Recording.Failed || st.Recording.Records != 8 {
		t.Errorf("Recording %+v; want 8 records (header, 2 events, 4 batch ends, stop), not failed", st.Recording)
	}
	rows, ends := fcRecordedBatches(t, buf.Bytes())
	for what, got := range map[string][2][]string{"rows": {rows, taken[:2]}, "batch ends": {ends, taken}} {
		if !slices.Equal(got[0], got[1]) {
			t.Errorf("the recording's %s: %d batch ids; want the %d given, byte for byte", what, len(got[0]), len(got[1]))
		}
	}
}

// fcRecordedBatches reads a recording of fcFwdSrc: the batch ids of its rows and of its batch ends, in order.
func fcRecordedBatches(t *testing.T, recording []byte) (rows, ends []string) {
	t.Helper()
	rd, err := playback.NewReader(bytes.NewReader(recording), fcPlan(t, fcFwdSrc))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	for {
		rec, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return rows, ends
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch rec.Kind {
		case playback.RecEvent:
			rows = append(rows, rec.Event.BatchID)
		case playback.RecBatchEnd:
			ends = append(ends, rec.Batch)
		}
	}
}
