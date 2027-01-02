package cep_test

// The recording: WithRecording, and its replay through playback.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	cepio "github.com/vorsar/cep/io"
)

func fcAgentEvents() [][4]any {
	return [][4]any{
		{"a1", 0.9, "prod", fcAt(1)}, {"a2", 0.8, "prod", fcAt(1800)},
		{"a1", 0.9, "prod", fcAt(5401)}, {"a2", 0.8, "prod", fcAt(5401.001)},
	}
}

// TestRecordingIsOffUnlessAsked: a plain deploy records nothing; with WithRecording the header is first and the
// stop record last.
func TestRecordingIsOffUnlessAsked(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src := fcExample(t, "09-params-and-quoting.cep")
	_, bind := fcSink("RiskAlerts")
	plain := fcDeploy(t, ctx, r, "plain", src, bind)
	var buf bytes.Buffer
	rec := fcDeploy(t, ctx, r, "rec", src, bind, cep.WithRecording(&buf))
	for _, h := range []*cep.AppHandle{plain, rec} {
		fcStart(t, ctx, h)
		in := fcInput(t, h, "agent-events")
		for _, e := range fcAgentEvents() {
			fcSend(t, ctx, in, fcAgentEvent(e[0].(string), e[1].(float64), e[2].(string), e[3].(int64)))
		}
		fcStop(t, ctx, h)
	}
	if st := fcStats(t, ctx, plain); st.Recording.Records != 0 {
		t.Errorf("plain Recording %+v; want Records 0", st.Recording)
	}
	if st := fcStats(t, ctx, rec); st.Recording.Records != 6 || st.Recording.Failed {
		t.Errorf("recorded Recording %+v; want 6 records (header, 4 events, stop), not failed", st.Recording)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 6 || !strings.Contains(lines[0], `"recording"`) || !strings.Contains(lines[5], `"stop"`) {
		t.Errorf("recording:\n%s\nwant 6 lines, the header first and the stop last", buf.String())
	}
}

// TestRecordingReplaysToTheLiveOutputs (the replay equivalence, through the facade): replaying the recording through
// playback gives the live sink's outputs, canonical bytes equal, in order.
func TestRecordingReplaysToTheLiveOutputs(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src := fcExample(t, "09-params-and-quoting.cep")
	sink, bind := fcSink("RiskAlerts")
	var buf bytes.Buffer
	h := fcDeploy(t, ctx, r, "09", src, bind, cep.WithRecording(&buf))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "agent-events")
	for _, e := range fcAgentEvents() {
		fcSend(t, ctx, in, fcAgentEvent(e[0].(string), e[1].(float64), e[2].(string), e[3].(int64)))
	}
	fcStop(t, ctx, h)
	live := sink.Received()
	if len(live) != 2 {
		t.Fatalf("%d live outputs; want 2 (example 09's second expect)", len(live))
	}
	p := fcPlan(t, src)
	var replayed [][]byte
	out := func(e event.Event) {
		b, err := playback.AppendEvent(nil, p.Streams[e.StreamID].Schema, e)
		if err != nil {
			t.Errorf("AppendEvent: %v", err)
		}
		replayed = append(replayed, b)
	}
	rd, err := playback.NewReader(bytes.NewReader(buf.Bytes()), p)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	d, err := playback.NewDriverWithOutputs(p, out)
	if err != nil {
		t.Fatalf("NewDriverWithOutputs: %v", err)
	}
	if err := playback.Replay(rd, d, func(*playback.Step) error { return nil }); err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if len(replayed) != len(live) {
		t.Fatalf("%d replayed outputs; want %d", len(replayed), len(live))
	}
	for i := range live {
		if string(replayed[i]) != string(live[i].Canonical) {
			t.Errorf("output %d: replay %s; live %s", i, replayed[i], live[i].Canonical)
		}
	}
}

// fullDiskWriter is a recording writer that refuses every write.
type fullDiskWriter struct{}

func (fullDiskWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestRecordingWithBatchesTablesAndASourceReplays: a recorded app fed by
// a source (rows in batches, each closed by EndBatch), by Input, with starting table rows and an Upsert mid-run;
// replaying its recording through internal/playback gives the live outputs byte for byte and the same per-stream
// counters, Batches included.
func TestRecordingWithBatchesTablesAndASourceReplays(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	trow := func(k string) func(cepio.RowWriter) error {
		return func(w cepio.RowWriter) error {
			w.SetString(w.AttrIndex("k"), k)
			w.SetInt(w.AttrIndex("v"), 1)
			return nil
		}
	}
	emitted := make(chan struct{})
	src := fcFuncSource(func(ctx context.Context, emit cepio.Emitter) error {
		defer close(emitted)
		for b := range 3 {
			id := fmt.Sprintf("b%d", b)
			for j := range 4 {
				k := fmt.Sprintf("k%d", (b*4+j)%5)
				if err := emit.Emit(ctx, id, fcKey(k, fcAt(float64(b*4+j+1)))); err != nil {
					return err
				}
			}
			if err := emit.EndBatch(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
	sink, bind := fcSink("O")
	var buf bytes.Buffer
	h := fcDeploy(t, ctx, r, "rec", fcTableSrc, bind, cep.WithRecording(&buf), cep.WithSource("S", src),
		cep.WithTableRows("T", trow("k0"), trow("k1")))
	fcStart(t, ctx, h)
	select {
	case <-emitted:
	case <-ctx.Done():
		t.Fatal("the source did not finish emitting before the ceiling")
	}
	tb, err := h.Table("T")
	if err != nil {
		t.Fatal(err)
	}
	if err := tb.Upsert(ctx, trow("k2")); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	in := fcInput(t, h, "S")
	for j, k := range []string{"k2", "k3", "k4"} {
		if err := in.SendRow(ctx, "i1", fcKey(k, fcAt(float64(20+j)))); err != nil {
			t.Fatalf("SendRow: %v", err)
		}
	}
	if err := in.EndBatch(ctx, "i1"); err != nil {
		t.Fatalf("EndBatch: %v", err)
	}
	fcStop(t, ctx, h)
	live := sink.Received()
	st := fcStats(t, ctx, h)
	if st.Recording.Failed {
		t.Fatalf("recording failed: %+v", st.Recording)
	}
	p := fcPlan(t, fcTableSrc)
	var replayed [][]byte
	rd, err := playback.NewReader(bytes.NewReader(buf.Bytes()), p)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	d, err := playback.NewDriverWithOutputs(p, func(e event.Event) {
		b, err := playback.AppendEvent(nil, p.Streams[e.StreamID].Schema, e)
		if err != nil {
			t.Errorf("AppendEvent: %v", err)
		}
		replayed = append(replayed, b)
	})
	if err != nil {
		t.Fatalf("NewDriverWithOutputs: %v", err)
	}
	if err := playback.Replay(rd, d, func(*playback.Step) error { return nil }); err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if len(replayed) != len(live) || len(live) == 0 {
		t.Fatalf("%d replayed outputs, %d live; want equal and non-zero", len(replayed), len(live))
	}
	for i := range live {
		if string(replayed[i]) != string(live[i].Canonical) {
			t.Errorf("output %d: replay %s; live %s", i, replayed[i], live[i].Canonical)
		}
	}
	rs := d.Stats().Streams[0][0]
	ls := st.Streams["S"]
	if ls.Batches != 4 || rs.Batches != ls.Batches || rs.Late != ls.Late || rs.Rejected != ls.Rejected || rs.AfterDrain != ls.AfterDrain {
		t.Errorf("stream S: live %+v; replay %+v; want Batches 4 and every counter equal", ls, rs)
	}
}

// TestRecordingWriterErrorMarksTheRecordingFailed (guard): a recording writer that errors marks the recording failed with its
// reason; the app's outputs are delivered all the same, and Stop, Undeploy and Close return nil.
func TestRecordingWriterErrorMarksTheRecordingFailed(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "recerr", fcFwdSrc, bind, cep.WithRecording(fullDiskWriter{}))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i := range 3 {
		fcSend(t, ctx, in, fcRow("a", int64(i), fcAt(float64(i+1))))
	}
	fcStop(t, ctx, h)
	st := fcStats(t, ctx, h)
	if !st.Recording.Failed || !strings.Contains(st.Recording.FailReason, "disk full") {
		t.Errorf("Recording %+v; want Failed with the writer's error", st.Recording)
	}
	if n := len(sink.Received()); n != 3 {
		t.Errorf("%d outputs; want 3 (a failed recording drops no output)", n)
	}
	if err := h.Undeploy(ctx); err != nil {
		t.Errorf("Undeploy: %v", err)
	}
}

// typedNilWriter is a recording writer that refuses every write with a nil pointer in a non-nil error, as a writer does
// that returns its own error variable without a check: the error's Error panics.
type typedNilWriter struct{}

func (typedNilWriter) Write([]byte) (int, error) {
	var err *os.PathError
	return 0, err
}

// TestARecordingWritersErrorWithoutATextIsNamedByItsType: an error of the recording's writer whose own Error panics
// fails the recording, which names the error's type; the process goes on and every output is delivered.
func TestARecordingWritersErrorWithoutATextIsNamedByItsType(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "typednil", fcFwdSrc, bind, cep.WithRecording(typedNilWriter{}))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i := range 3 {
		fcSend(t, ctx, in, fcRow("a", int64(i), fcAt(float64(i+1))))
	}
	fcStop(t, ctx, h)
	if st, want := fcStats(t, ctx, h), (cep.RecordingStats{Failed: true, FailReason: "*fs.PathError"}); st.Recording != want {
		t.Errorf("Recording %+v; want %+v", st.Recording, want)
	}
	if n := len(sink.Received()); n != 3 {
		t.Errorf("%d outputs; want 3 (a failed recording drops no output)", n)
	}
}

// panickingWriter is a recording writer whose Write panics; called receives once for each call.
type panickingWriter struct{ called chan struct{} }

func (w panickingWriter) Write([]byte) (int, error) {
	w.called <- struct{}{}
	panic("the recording's writer broke") //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S4.1b-2
}

// TestAPanicInTheLastFlushOfARecordingIsSurvived: a buffered recording writes nothing until its last flush when the app
// is never stopped. Close with a context that has ended gives up on the app, and its recording flushes as the
// runtime ends: a writer that panics there does not end the process, and a second Close finds every goroutine returned.
func TestAPanicInTheLastFlushOfARecordingIsSurvived(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	w := panickingWriter{called: make(chan struct{}, 8)}
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "flushpanic", fcFwdSrc, bind, cep.WithRecording(bufio.NewWriter(w)))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "S"), fcRow("a", 1, fcAt(1)))
	if st := fcStats(t, ctx, h); st.Recording.Failed {
		t.Fatalf("Recording %+v before the Close; want it not failed, its lines in the buffer", st.Recording)
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.Close(ended); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close with an ended context: %v; want context.Canceled", err)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("the second Close: %v; want nil, every goroutine returned", err)
	}
	if n := len(w.called); n != 1 {
		t.Errorf("the writer was called %d times; want once, by the last flush", n)
	}
}
