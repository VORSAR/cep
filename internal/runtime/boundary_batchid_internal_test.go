package runtime

// A batch id is held to the rule of every value: a recording can copy it exactly, or its call is refused. Send and
// BatchEnd on a built runtime (no goroutines), whose intake the test reads.

import (
	"errors"
	"strings"
	"testing"
)

// bcLongestID is the most bytes a batch end's id may have on a stream whose name has one to six bytes: a recording
// line's 16,777,216 bytes less 256 for the envelope and less the name, over the six bytes an escape takes at worst.
const bcLongestID = 2_796_159

// bcEndBatch ends batch id on stream and checks the outcome: an error holding want (and nothing queued), or, with
// want "", the batch end queued under that id.
func bcEndBatch(t *testing.T, r *Runtime, stream int, id, want string) {
	t.Helper()
	err := r.BatchEnd(ceilingCtx(t), 0, stream, id)
	it, queued := bcTaken(r)
	switch {
	case want == "" && (err != nil || it.kind != iBatchEnd || it.batch != id):
		t.Fatalf("BatchEnd: %v, queued %v (kind %d); want nil and the batch end with its id", err, queued, it.kind)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want) || queued):
		t.Fatalf("BatchEnd: %v, queued %v; want an error holding %q and nothing queued", err, queued, want)
	}
}

// Malformed UTF-8 would be written as U+FFFD, so two ids would become one; U+FFFD itself and a NUL are written
// exactly. The answer is the same with a recording and without one.
func TestSendAndBatchEndRefuseABatchIDOfMalformedUTF8(t *testing.T) {
	t.Parallel()
	const refused = "the batch id holds malformed UTF-8, which a recording would replace with U+FFFD"
	for name, row := range map[string]struct{ id, want string }{
		"no character starts so": {"b\xff", refused},
		"a character cut short":  {"b\xe2\x82", refused},
		"U+FFFD":                 {"b\uFFFD", ""},
		"NUL":                    {"b\x00", ""},
		"several-byte":           {"b\u20ac\U0001F600", ""},
	} {
		for recording, rec := range map[string]Recorder{"recorded": acceptingRecorder{}, "not recorded": nil} {
			t.Run(name+", "+recording, func(t *testing.T) {
				t.Parallel()
				r := bcBuild(t, 3, rec)
				e := bcEv(1)
				e.BatchID = row.id
				bcSend(t, r, e, row.want)
				bcEndBatch(t, r, 0, row.id, row.want)
			})
		}
	}
}

// The longest id is the longest that fits a recording line with every byte escaped at worst, whatever its bytes are;
// it depends on the stream's name, and the error says it.
func TestBatchEndRefusesABatchIDPastTheLongestThatFitsARecordingLine(t *testing.T) {
	t.Parallel()
	plain, nuls := strings.Repeat("b", bcLongestID+1), strings.Repeat("\x00", bcLongestID+1)
	for name, row := range map[string]struct {
		stream  string
		longest int
		want    string
	}{
		"a name of one byte":    {"s", bcLongestID, "has 2796160 bytes; the most on this stream is 2796159"},
		"a name of seven bytes": {"sensors", bcLongestID - 1, "has 2796159 bytes; the most on this stream is 2796158"},
	} {
		for recording, rec := range map[string]Recorder{"recorded": acceptingRecorder{}, "not recorded": nil} {
			t.Run(name+", "+recording, func(t *testing.T) {
				t.Parallel()
				r := bcBuildStream(t, row.stream, 3, rec)
				for _, id := range []string{plain, nuls} {
					bcEndBatch(t, r, 0, id[:row.longest], "")
					bcEndBatch(t, r, 0, id[:row.longest+1], row.want)
				}
			})
		}
	}
}

// A call with several faults is told the first of this order: no id, the app's phase, the stream, the id's text, the
// id's length.
func TestBatchEndNamesItsFirstFault(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		phase  appPhase
		stream int
		id     string
		want   string
	}{
		"no id before the phase":         {phaseInactive, 1, "", "an empty batch id cannot end a batch"},
		"the phase before the stream":    {phaseInactive, 1, "b\xff", ErrInactive.Error()},
		"the drain before the stream":    {phaseDraining, 1, "b\xff", ErrDrained.Error()},
		"the stream before the text":     {phaseActive, 1, "b\xff", "stream 1 is not a source stream"},
		"no such stream before the text": {phaseActive, 2, "b\xff", "stream 2 is not a source stream"},
		"a negative stream":              {phaseActive, -1, "b\xff", "stream -1 is not a source stream"},
		"the text before the length":     {phaseActive, 0, strings.Repeat("\xff", bcLongestID+1), "malformed UTF-8"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := bcBuild(t, 3, nil)
			r.appList()[0].phase.Store(int32(row.phase))
			bcEndBatch(t, r, row.stream, row.id, row.want)
		})
	}
}

// While an app drains a batch end is refused, and queued all the same for the router to count, but only when the app
// could have taken it: an id no recording can hold stays out of the recording then too.
func TestBatchEndQueuesNoRefusedIDWhileTheAppDrains(t *testing.T) {
	t.Parallel()
	r := bcBuild(t, 3, acceptingRecorder{})
	a := r.appList()[0]
	a.phase.Store(int32(phaseDraining))
	a.draining.Store(true)
	for name, id := range map[string]string{"malformed": "b\xff", "too long": strings.Repeat("b", bcLongestID+1)} {
		if err := r.BatchEnd(ceilingCtx(t), 0, 0, id); !errors.Is(err, ErrDrained) {
			t.Errorf("BatchEnd, %s: %v; want ErrDrained", name, err)
		}
		if it, queued := bcTaken(r); queued {
			t.Errorf("BatchEnd, %s: queued an id of %d bytes; want nothing queued", name, len(it.batch))
		}
	}
	for _, id := range []string{"b1", strings.Repeat("b", bcLongestID)} { // the queue takes what could be recorded
		err := r.BatchEnd(ceilingCtx(t), 0, 0, id)
		if it, queued := bcTaken(r); !errors.Is(err, ErrDrained) || !queued || it.batch != id {
			t.Errorf("BatchEnd of an id of %d bytes: %v, queued %v; want ErrDrained and queued", len(id), err, queued)
		}
	}
}
