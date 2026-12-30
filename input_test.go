package cep_test

// A stream's input (input.go): SendRow with an expired context sends nothing, each row's values are the engine's own once
// SendRow returns, and a row dated too far past its arrival is counted as rejected, live and in the recording's replay.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// TestSendRowValuesAreTheEnginesOnceSent: 10,000 rows in order, each its own values; the sink sees
// exactly 0…9999 in order (a reused slice would corrupt them, and -race would see it).
func TestSendRowValuesAreTheEnginesOnceSent(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	const n = 10000
	for i := 0; i < n; i++ {
		fcSend(t, ctx, in, fcRow(fmt.Sprint(i), int64(i), fcAt(float64(i))))
	}
	fcStop(t, ctx, h)
	recs := sink.Received()
	if len(recs) != n {
		t.Fatalf("%d outputs; want %d", len(recs), n)
	}
	for i, rec := range recs {
		if rec.Values[0] != fmt.Sprint(i) {
			t.Fatalf("output %d is %v; want %d", i, rec.Values[0], i)
		}
	}
}

// TestSendRowWithAnExpiredContextSendsNothing: an expired ctx on SendRow is its error, nothing sent.
func TestSendRowWithAnExpiredContextSendsNothing(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{Intake: 1, SinkQueue: 1})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	expired, cancel := context.WithDeadline(ctx, time.Unix(0, 0))
	defer cancel()
	if err := fcInput(t, h, "S").SendRow(expired, "", fcRow("a", 1, fcAt(1))); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("SendRow with an expired ctx: %v; want DeadlineExceeded", err)
	}
	fcStop(t, ctx, h)
	if n := len(sink.Received()); n != 0 {
		t.Errorf("%d outputs; want 0", n)
	}
}

// TestARowDatedAYearAheadIsRejectedLiveAndInTheReplay: a row dated a year past fcT0, far ahead of the clock, then ten
// rows dated 1–10 s past fcT0, hours before the clock, on a stream bounded by 1 min. Live, the first is rejected without
// an error to the caller and the ten are forwarded, none late: a rejected row does not take the stream's time to the
// clock. The recording holds the first as a rejected line of reason "type" on the time attribute t, and its replay gives
// the live outputs and counters.
func TestARowDatedAYearAheadIsRejectedLiveAndInTheReplay(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	var buf bytes.Buffer
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithRecording(&buf))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	fcSend(t, ctx, in, fcRow("ahead", 0, fcAt(365*24*3600)))
	for i := range 10 {
		fcSend(t, ctx, in, fcRow(fmt.Sprint(i+1), int64(i+1), fcAt(float64(i+1))))
	}
	fcStop(t, ctx, h)

	st := fcStats(t, ctx, h)
	if want := (cep.StreamStats{Rejected: 1}); st.Streams["S"] != want {
		t.Errorf("live S %+v; want %+v", st.Streams["S"], want)
	}
	live := sink.Received()
	if len(live) != 10 {
		t.Fatalf("%d live outputs; want the 10 rows after the rejected one", len(live))
	}
	for i, rec := range live {
		if want := fmt.Sprint(i + 1); rec.Values[0] != want {
			t.Errorf("output %d is %v; want %s", i, rec.Values[0], want)
		}
	}

	const rejected = `{"arrival":"2026-01-01T03:00:00.000Z","rejected":{"attr":"t","reason":"type"},"stream":"S"}`
	if lines := strings.Split(buf.String(), "\n"); st.Recording.Failed || len(lines) < 2 || lines[1] != rejected {
		t.Fatalf("Recording %+v:\n%s\nwant its second line %s", st.Recording, buf.String(), rejected)
	}

	p := fcPlan(t, fcFwdSrc)
	var replayed [][]byte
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
	rd, err := playback.NewReader(bytes.NewReader(buf.Bytes()), p)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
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
	if rs := d.Stats().Streams[0][0]; rs.Rejected != 1 || rs.Late != 0 || rs.Unknown != 0 || rs.FlagOverrides != 0 {
		t.Errorf("replayed S %+v; want the live counters: Rejected 1, every other 0", rs)
	}
}
