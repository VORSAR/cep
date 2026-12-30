package playback_test

// The limits of a live recording: every value the Go entry points or SendPayload accept is one a recording line can
// hold and the reader can read back, live and replay agree, and the recording's counts match its lines.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// invisiblesKeySrc keys a rate-limited rule on a part that is the stream's declared text_invisibles slot. Every read of
// the name, the key part included, is the engine's flag (a caller's Invisibles is overwritten). The caller's slot
// value differs by path: a typed Send carries it, a payload or a replayed line holds false (the decoder fills the
// reserved slot with false; the typed line leaves it out), so a key built from that value would split live from replay.
const invisiblesKeySrc = `language cep/0.1;

stream S (k string, text_invisibles bool, ts timestamp)
  time ts watermark bounded 1 min;

stream O (p1 string, p2 bool, ts timestamp);

rule R
  intent 'The first event per key and flag every ten minutes.'
  partition by (k, text_invisibles) of S ttl 30 min
  from S
  select k as p1, text_invisibles as p2
  output first every 10 min
  insert into O;
`

// TestATextInvisiblesKeyPartReplaysAsLive: two typed Sends of key "a", the caller's text_invisibles slot true then
// false, both over clean text (the flag is false for both). Live and replay agree, and both events share one
// instance: the key part named text_invisibles is the flag, false for both, so the second is suppressed.
func TestATextInvisiblesKeyPartReplaysAsLive(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "invis-key.cep", invisiblesKeySrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	for i, slot := range []bool{true, false} {
		ts := ldT0 + int64(i)*ldSec
		e := event.Event{StreamID: 0, Ts: ts, Values: []event.Value{ldStr("a"), {Kind: event.TBool, B: slot}, {Kind: event.TTimestamp, T: ts}}}
		if err := live.r.Send(live.ctx, 0, e); err != nil {
			t.Fatalf("Send: %v", err)
		}
	}
	res := live.finish()
	log := w.text()
	replay := replayWithOutputs(t, p, log)
	o := streamIndex(t, p, "O")
	if !slices.Equal(res.outs[o], replay.outs[o]) {
		t.Errorf("live ≠ replay for a key part on the declared text_invisibles slot: the router keys on the caller's slot value, the recording drops it\nlive   %v\nreplay %v\nrecording:\n%s", res.outs[o], replay.outs[o], log)
	}
	if len(res.outs[o]) != 1 {
		t.Errorf("live gave %d outputs %v; want 1: the key part text_invisibles is the engine's flag (false for both), not the caller's slot", len(res.outs[o]), res.outs[o])
	}
}

// forwardSrc forwards every S event, with a table the recording records.
const forwardSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

table Block (k string) primary key (k);

stream O (k string, ts timestamp);

rule Fwd
  intent 'Every event not blocked.'
  from S[k not in Block]
  select k
  insert into O;
`

// TestAPayloadWhoseCleanedTextOutgrowsTheLineIsRejectedOrReplays: a payload well under SendPayload's length limit whose string holds
// 6 MiB of malformed UTF-8 bytes. CleanObject replaces each byte by U+FFFD (three bytes), so the cleaned line would
// be about 18 MiB, past the reader's 16 MiB limit. Every payload the intake accepts is one the reader can read back:
// the payload is rejected (syntax) or recorded so that it replays; it never ends the recording.
func TestAPayloadWhoseCleanedTextOutgrowsTheLineIsRejectedOrReplays(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "fwd.cep", forwardSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	bad := strings.Repeat("\xff", 6<<20)
	payload := fmt.Sprintf(`{"k":"%s","ts":%q}`, bad, rfc3339Millis(ldT0))
	live.payload(0, payload)
	live.payload(0, fmt.Sprintf(`{"k":"b","ts":%q}`, rfc3339Millis(ldT0+ldSec)))
	res := live.finish()
	rs := res.stats.Recording[0]
	ss := streamStatsOf(t, res.stats, 0)
	if rs.Failed {
		t.Fatalf("a %d-byte payload SendPayload accepted (Rejected %d) ended the recording: %q; an accepted payload is one the reader can read back", len(payload), ss.Rejected, rs.Err)
	}
	replay := replayWithOutputs(t, p, w.text())
	o := streamIndex(t, p, "O")
	if len(res.outs[o]) != len(replay.outs[o]) {
		t.Errorf("live %d outputs, replay %d; want the same", len(res.outs[o]), len(replay.outs[o]))
	}
}

// TestTableWriteOfARowLongerThanARecordingLineIsRefusedOrRecorded: a row whose string is longer than a recording line holds is refused by
// TableWrite, or the recording holds it; an accepted row never ends the recording. Send refuses such an event
// (lineBound): the Go entry points refuse every value a recording cannot copy exactly.
func TestTableWriteOfARowLongerThanARecordingLineIsRefusedOrRecorded(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "fwd.cep", forwardSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	big := strings.Repeat("x", event.MaxLogLine)
	err := live.r.TableWrite(live.ctx, 0, 0, runtime.TablePut, [][]event.Value{{ldStr(big)}})
	live.payload(0, fmt.Sprintf(`{"k":"b","ts":%q}`, rfc3339Millis(ldT0)))
	res := live.finish()
	if rs := res.stats.Recording[0]; err == nil && rs.Failed {
		t.Errorf("TableWrite accepted a %d-byte string (err nil) that the recording cannot hold: Recording %+v; want TableWrite to refuse it, or the recording to hold it", len(big), rs)
	}
}

// TestRecordingStatsCountOneRecordPerWrittenLine: Recording.Records counts the records written — every line, the header and the
// stop included. A table write is one table line per row, and a write of no rows is none, so Records equals the
// recording's lines. (Three rows and an empty write: were Records one per Recorder call, two rows would cancel the
// empty write's extra count.)
func TestRecordingStatsCountOneRecordPerWrittenLine(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "fwd.cep", forwardSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	if err := live.r.TableWrite(live.ctx, 0, 0, runtime.TablePut, [][]event.Value{{ldStr("x")}, {ldStr("y")}, {ldStr("z")}}); err != nil {
		t.Fatalf("TableWrite: %v", err)
	}
	if err := live.r.TableWrite(live.ctx, 0, 0, runtime.TableDelete, nil); err != nil {
		t.Fatalf("TableWrite (no rows): %v", err)
	}
	live.payload(0, fmt.Sprintf(`{"k":"b","ts":%q}`, rfc3339Millis(ldT0)))
	res := live.finish()
	log := w.text()
	lines := int64(strings.Count(log, "\n"))
	if rs := res.stats.Recording[0]; rs.Records != lines {
		t.Errorf("Recording.Records %d, but the recording holds %d lines:\n%s", rs.Records, lines, log)
	}
}

// TestSendOfABatchIDLongerThanARecordingLineIsRefusedOrRecorded: Send's line bound ("Send also refuses an event whose recording line could
// exceed the log-line limit") counts e.BatchID, which the typed line writes as "batch": a typed Send with a BatchID
// longer than a line is refused, or the recording holds it; it never ends the recording.
func TestSendOfABatchIDLongerThanARecordingLineIsRefusedOrRecorded(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "fwd.cep", forwardSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	e := event.Event{StreamID: 0, Ts: ldT0, BatchID: strings.Repeat("b", event.MaxLogLine), Values: []event.Value{ldStr("a"), {Kind: event.TTimestamp, T: ldT0}}}
	err := live.r.Send(live.ctx, 0, e)
	res := live.finish()
	if rs := res.stats.Recording[0]; err == nil && rs.Failed {
		t.Errorf("Send accepted an event (err nil) whose BatchID the recording cannot hold: Recording %+v; want Send to refuse it, or the recording to hold it", rs)
	}
}

// objectSrc: S carries an optional object; Fwd forwards it, so a replayed object is compared byte for byte.
const objectSrc = `language cep/0.1;

stream S (k string, o object optional, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, o object optional, ts timestamp);

rule Fwd
  intent 'Every event with its object.'
  from S
  select k, o
  insert into O;
`

// TestTheDeepestAcceptedPayloadAndObjectRecordAndReplay: the deepest payload SendPayload accepts
// (9,996 levels, here inside an undeclared member and inside the object attribute) and the deepest object value Send
// accepts are recorded and replayed to the live run's outputs and counters; one level more is rejected and counted by
// SendPayload, and refused by Send.
func TestTheDeepestAcceptedPayloadAndObjectRecordAndReplay(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "obj.cep", objectSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	live.payload(0, fmt.Sprintf(`{"k":"u","x":%s,"ts":%q}`, nestedArray(event.MaxDepth-5), rfc3339Millis(ldT0)))
	live.payload(0, fmt.Sprintf(`{"k":"o","o":%s,"ts":%q}`, nestedArray(event.MaxDepth-5), rfc3339Millis(ldT0+ldSec)))
	live.payload(0, fmt.Sprintf(`{"k":"o","o":%s,"ts":%q}`, nestedArray(event.MaxDepth-4), rfc3339Millis(ldT0+ldSec)))
	typed := func(n int, at int64) event.Event {
		return event.Event{StreamID: 0, Ts: at, Values: []event.Value{ldStr("t"), {Kind: event.TObject, Obj: nestedArray(n)}, {Kind: event.TTimestamp, T: at}}}
	}
	if err := live.r.Send(live.ctx, 0, typed(event.MaxDepth-5, ldT0+2*ldSec)); err != nil {
		t.Errorf("Send of an object %d deep: %v; want accepted", event.MaxDepth-5, err)
	}
	if err := live.r.Send(live.ctx, 0, typed(event.MaxDepth-4, ldT0+3*ldSec)); err == nil {
		t.Errorf("Send of an object %d deep: accepted; want refused", event.MaxDepth-4)
	}
	res := live.finish()
	if rs := res.stats.Recording[0]; rs.Failed {
		t.Fatalf("the recording failed: %s", rs.Err)
	}
	replay := replayWithOutputs(t, p, w.text())
	o := streamIndex(t, p, "O")
	if len(res.outs[o]) != 3 || !slices.Equal(res.outs[o], replay.outs[o]) {
		t.Errorf("live %d outputs, replay %d; want 3, equal byte for byte", len(res.outs[o]), len(replay.outs[o]))
	}
	assertCountersEqual(t, res, replay, len(p.Streams), len(p.Rules))
	if ss := streamStatsOf(t, res.stats, 0); ss.Unknown != 1 || ss.Rejected != 1 {
		t.Errorf("live S %+v; want Unknown 1, Rejected 1", ss)
	}
}

// nestedArray is a JSON array nested n deep.
func nestedArray(n int) string { return strings.Repeat("[", n) + strings.Repeat("]", n) }

// TestAnAlertHoldingTheDeepestAcceptedEventReadsBack: a log line of an alert whose evidence holds an event wraps the
// event's attributes in four levels (the line, its attrs, the list, the entry). Around the deepest payload the intake
// takes, that is a line encoding/json and the log reader's scanner still read; one level more, and neither does.
func TestAnAlertHoldingTheDeepestAcceptedEventReadsBack(t *testing.T) {
	t.Parallel()
	s, err := event.NewSchema("line", []event.Attr{ldAttr("attrs", event.TObject)}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	line := func(payloadDepth int) []byte { // the payload's own object is one of its levels
		return []byte(`{"attrs":{"evidence":[{"attrs":{"o":` + nestedArray(payloadDepth-1) + `}}]}}`)
	}
	readers := map[string]func([]byte) error{
		"encoding/json": func(b []byte) error { var v any; return json.Unmarshal(b, &v) },
		"the log reader's scanner": func(b []byte) error {
			_, _, err := event.NewDecoder(s).Decode(b, nil)
			return err
		},
	}
	for name, read := range readers {
		if err := read(line(event.MaxIntakeDepth)); err != nil {
			t.Errorf("%s: an alert around a payload %d deep: %v; want it read", name, event.MaxIntakeDepth, err)
		}
		if err := read(line(event.MaxIntakeDepth + 1)); err == nil {
			t.Errorf("%s: an alert around a payload %d deep was read; want the nesting limit's error", name, event.MaxIntakeDepth+1)
		}
	}
}

// TestARecordedEventNestedToTheLogLimitReplays: reading is not held to the intake's limit. A recording's event line
// nested to the log's own limit (the line and its attrs around an object 9,998 deep) is read and replayed; one level
// more is refused.
func TestARecordedEventNestedToTheLogLimitReplays(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "obj.cep", objectSrc)
	log := func(depth int) string {
		return ldLog(recordingHeaderLine(ldT0), fmt.Sprintf(`{"arrival":%q,"attrs":{"k":"o","o":%s,"ts":%q},"stream":"S"}`,
			rfc3339Millis(ldT0), nestedArray(depth), rfc3339Millis(ldT0)))
	}
	res := replayWithOutputs(t, p, log(event.MaxDepth-2))
	if outs := res.outs[streamIndex(t, p, "O")]; len(outs) != 1 || !strings.Contains(outs[0], nestedArray(event.MaxDepth-2)) {
		t.Errorf("%d outputs; want 1, holding the object %d deep", len(outs), event.MaxDepth-2)
	}
	r := ldReader(t, playbackAppOf(p), log(event.MaxDepth-1))
	if _, err := r.Next(); err != nil {
		t.Fatalf("the header: %v; want it read", err)
	}
	if _, err := r.Next(); err == nil || !strings.Contains(err.Error(), "nested deeper than 10000") {
		t.Errorf("a line %d deep: %v; want the nesting limit's fault", event.MaxDepth+1, err)
	}
}

// keyedRecordingSrc: a two-part keyed, rate-limited rule and a key-less forwarder on one stream, so per-key order and
// suppression both depend on intake order.
const keyedRecordingSrc = `language cep/0.1;

stream S (a string, b int, note string optional, ts timestamp)
  time ts watermark bounded 1 hour;

stream O (p1 string, p2 int, ts timestamp);
stream F (p1 string, p2 int, note string optional, ts timestamp);

rule Keyed
  intent 'The first event per (a, b) every ten seconds.'
  partition by (a, b) of S ttl 1 hour
  from S
  select a as p1, b as p2
  output first every 10 sec
  insert into O;

rule All
  intent 'Every accepted event.'
  from S
  select a as p1, b as p2, note
  insert into F;
`

// TestConcurrentPayloadSendsReplayToTheLiveOutputs (event.Decoder is safe for concurrent use): eight
// goroutines SendPayload at once on four shards — good payloads, rejected ones, unknown keys, payload
// text_invisibles, invisible characters — and the recording, which is the intake's order, replays to the live run's
// per-key outputs and exact counters. Run with -race.
func TestConcurrentPayloadSendsReplayToTheLiveOutputs(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "keyed.cep", keyedRecordingSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 4, newSteppingClock(pastEveryDate, 7).now, playback.NewRecorder(w, p))
	const workers, each = 8, 150
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for g := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range each {
				ts := rfc3339Millis(ldT0 + int64(i)*ldSec)
				var js string
				switch i % 5 {
				case 0:
					js = fmt.Sprintf(`{"a":"g%d","b":%d,"ts":%q}`, g%3, i%4, ts)
				case 1:
					js = fmt.Sprintf(`{"a":"g%d","ts":%q}`, g%3, ts) // rejected: b missing
				case 2:
					js = fmt.Sprintf(`{"a":"g%d","b":%d,"zz":[1,{"q":2}],"ts":%q}`, g%3, i%4, ts)
				case 3:
					js = fmt.Sprintf(`{"a":"g%d","b":%d,"note":"x%sy","text_invisibles":true,"ts":%q}`, g%3, i%4, zeroWidthSpaceEscape, ts)
				default:
					js = fmt.Sprintf(`{ "a" : "g%d" , "b" : %d , "ts" : %q }`, g%3, i%4, ts)
				}
				buf := []byte(js)
				if err := live.r.SendPayload(live.ctx, 0, 0, buf); err != nil {
					errs <- err
					return
				}
				for j := range buf { // the caller may reuse payload once SendPayload returns
					buf[j] = 'X'
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("SendPayload: %v", err)
	}
	res := live.finish()
	if rs := res.stats.Recording[0]; rs.Failed {
		t.Fatalf("the recording failed: %s", rs.Err)
	}
	replay := replayWithOutputs(t, p, w.text())
	if d := firstPerKeyDifference(t, p, res, replay, 2); d != "" {
		t.Errorf("live ≠ replay per key: %s", d)
	}
	assertCountersEqual(t, res, replay, len(p.Streams), len(p.Rules))
	want := runtime.StreamStats{Rejected: workers * each / 5, Unknown: workers * each / 5, FlagOverrides: workers * each / 5}
	if ss := streamStatsOf(t, res.stats, 0); ss != want {
		t.Errorf("live S %+v; want %+v", ss, want)
	}
}

// TestATickPastTheYear9999NeverLeavesAnUnreadableRecording: Runtime.Tick takes any int64. A tick past the year 9999 would raise the
// stamp to a time RFC 3339 cannot hold, so Tick refuses it or the recording ends at it (the Go entry points refuse
// every value a recording cannot copy exactly; a recording that cannot be written stops): a recording whose Stats
// say it is sound always reads back.
func TestATickPastTheYear9999NeverLeavesAnUnreadableRecording(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "fwd.cep", forwardSrc)
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	live.payload(0, fmt.Sprintf(`{"k":"a","ts":%q}`, rfc3339Millis(ldT0)))
	const y10000 int64 = 253402300800000 // 10000-01-01T00:00:00Z
	tickErr := live.r.Tick(live.ctx, y10000)
	live.payload(0, fmt.Sprintf(`{"k":"b","ts":%q}`, rfc3339Millis(ldT0+ldSec)))
	res := live.finish()
	if tickErr != nil || res.stats.Recording[0].Failed {
		return // refused, or the recording ended at it: both keep the recording readable
	}
	log := w.text()
	r := ldReader(t, playbackAppOf(p), log)
	for {
		_, err := r.Next()
		if ldEOF(err) {
			return
		}
		if err != nil {
			t.Errorf("Tick(10000-01-01) was accepted and the recording reports %+v, but it does not read back: %v\nrecording:\n%s", res.stats.Recording[0], err, log)
			return
		}
	}
}
