package playback_test

// The helpers of the tests that replay a parsed program through NewDriverWithOutputs: the App a recording is read
// against, a replayed output, the replay of a log's lines, and a consent grant line.

import (
	"fmt"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
)

// playbackAppOf is the format layer's view of p (its streams and tables).
func playbackAppOf(p *plan.App) *playback.App {
	a := &playback.App{}
	for _, s := range p.Streams {
		a.Streams = append(a.Streams, playback.Stream{Schema: s.Schema, Delay: s.Delay, IdleAfter: s.IdleAfter, Derived: s.Derived})
	}
	for _, tb := range p.Tables {
		a.Tables = append(a.Tables, playback.Table{Name: tb.Name, Attrs: tb.Attrs, Key: tb.Key})
	}
	return a
}

// replayedOutput is one output with the log line whose step emitted it.
type replayedOutput struct {
	Line int
	Ev   event.Event
}

func (o replayedOutput) String() string {
	return fmt.Sprintf("line %d: s%d @%s %v", o.Line, o.Ev.StreamID, rfc3339Millis(o.Ev.Ts), o.Ev.Values)
}

// replayWithLines replays log through NewDriverWithOutputs step by step (End included), recording each output with its step's
// line, and every step.
func replayWithLines(t testing.TB, p *plan.App, log string) ([]replayedOutput, []playback.Step) {
	t.Helper()
	var outs []replayedOutput
	line := 0
	var d *playback.Driver
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("playback.NewDriverWithOutputs panicked: %v", r)
			}
		}()
		var err error
		d, err = playback.NewDriverWithOutputs(p, func(e event.Event) { outs = append(outs, replayedOutput{Line: line, Ev: e}) })
		if err != nil {
			t.Fatalf("NewDriverWithOutputs: %v", err)
		}
	}()
	r := ldReader(t, playbackAppOf(p), log)
	var steps []playback.Step
	for {
		rec, err := r.Next()
		if ldEOF(err) {
			break
		}
		if err != nil {
			t.Fatalf("Reader: %v", err)
		}
		line = rec.Line
		steps = append(steps, d.Step(rec))
	}
	line = -1 // the End step
	steps = append(steps, d.End())
	return outs, steps
}

// consentGrantLine is an 07 ConsentGrants line (appId "" → absent: null).
func consentGrantLine(at int64, tenant, app, extra string) string {
	attrs := fmt.Sprintf(`"tenantId":%q,"grantedBy":"admin","ts":%q`, tenant, rfc3339Millis(ldT0+at))
	if app != "" {
		attrs += fmt.Sprintf(`,"appId":%q`, app)
	}
	return fmt.Sprintf(`{"stream":"ConsentGrants","attrs":{%s}%s}`, attrs, extra)
}
