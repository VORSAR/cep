package playback_test

// A recording's arrival stamps: the deployment's start floors every stamp, so the reader accepts every line.

import (
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/internal/playback"
)

// nowFromStamps is a Config.Now that hands out the given stamps in order, then repeats the last.
func nowFromStamps(stamps ...int64) func() int64 {
	var mu sync.Mutex
	i := 0
	return func() int64 {
		mu.Lock()
		defer mu.Unlock()
		v := stamps[min(i, len(stamps)-1)]
		i++
		return v
	}
}

// TestRecordingStampsNeverFallBelowTheStart: the deployment's start floors every stamp, so a
// tick below it and a wall clock that steps back after Start record no line the reader refuses; the replay of the
// recording gives the live outputs.
func TestRecordingStampsNeverFallBelowTheStart(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "arrival.cep", arrivalStreamProgram)
	w := &memoryRecording{}
	start := ldT0 + 10*ldSec
	live := startLive(t, p, 1, nowFromStamps(start, start-ldSec, start-2*ldSec, start+ldSec), playback.NewRecorder(w, p))
	if err := live.r.Tick(live.ctx, start-5*ldSec); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	for _, k := range []string{"a", "b", "c"} {
		if err := live.r.Send(live.ctx, 0, typedArrivalEvent(k, 0)); err != nil {
			t.Fatalf("Send %s: %v", k, err)
		}
	}
	res := live.finish()
	replay := replayWithOutputs(t, p, w.text())
	o := streamIndex(t, p, "O")
	if strings.Join(res.outs[o], "\n") != strings.Join(replay.outs[o], "\n") || len(res.outs[o]) != 3 {
		t.Errorf("live %v\nreplay %v\nrecording:\n%s", res.outs[o], replay.outs[o], w.text())
	}
}
