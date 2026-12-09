package playback_test

// Replay's edges: the end one line past the last record, the driver's table steps, and a callback's error and an
// empty recording.

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// TestReplayEndsOneLinePastTheLastRecord: the end entry's "at" is the last record's line + 1, not the last line's:
// trailing blank lines are not steps. A log whose last lines are blank ends at its record's line + 1.
func TestReplayEndsOneLinePastTheLastRecord(t *testing.T) {
	app := readerApp(t)
	log := `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"a"}}` + "\n\n  \n"
	r, err := playback.NewReader(strings.NewReader(log), app)
	if err != nil {
		t.Fatal(err)
	}
	d, err := playback.NewDriver(app)
	if err != nil {
		t.Fatal(err)
	}
	var end int
	if err := playback.Replay(r, d, func(s *playback.Step) error {
		if s.Kind == playback.StepEnd {
			end = s.Line
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if end != 2 {
		t.Errorf("a 3-line log (one record at line 1, two blank lines): end at %d, want 2 (the last record's line + 1)", end)
	}
}

// TestDriverTableStepsPublishTheSnapshotTheNextEventCarries: a delete of a missing key and a put that replaces are table steps that publish
// a new snapshot; an event read after them carries it.
func TestDriverTableStepsPublishTheSnapshotTheNextEventCarries(t *testing.T) {
	app := readerApp(t)
	log := `{"table":"U","op":"delete","row":{"x":"nobody"}}` + "\n" + `{"table":"U","op":"put","row":{"x":"a"}}` + "\n" +
		`{"table":"U","op":"put","row":{"x":"a","n":2}}` + "\n" + `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"a"}}` + "\n"
	r, _ := playback.NewReader(strings.NewReader(log), app)
	d, _ := playback.NewDriver(app)
	var steps []playback.Step
	if err := playback.Replay(r, d, func(s *playback.Step) error { steps = append(steps, *s); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 5 || steps[3].Event.Tables != any(steps[2].Tables) || steps[0].Tables == steps[1].Tables {
		t.Fatalf("steps %d; the event's snapshot must be the last table step's", len(steps))
	}
	row, ok := steps[3].Tables.Table(1).Get([]event.Value{{Kind: event.TString, Str: "a"}})
	if !ok || row[1].I != 2 {
		t.Errorf("U[a] = %v %v, want n 2", row, ok)
	}
}

// TestReplayStopsAtTheCallbacksErrorAndAnEmptyRecordingAdvancesNothing: fn's error stops Replay at that step and is returned; a recording with no event
// drains nothing at its stop, and its End adds nothing.
func TestReplayStopsAtTheCallbacksErrorAndAnEmptyRecordingAdvancesNothing(t *testing.T) {
	app := readerApp(t)
	ev := `{"stream":"R","ts":"2026-01-01T10:00:00Z","attrs":{"k":"a"}}`
	boom := errors.New("boom")
	r, _ := playback.NewReader(strings.NewReader(ev+"\n"+ev+"\n"+ev+"\n"), app)
	d, _ := playback.NewDriver(app)
	n := 0
	if err := playback.Replay(r, d, func(*playback.Step) error {
		n++
		if n == 2 {
			return boom
		}
		return nil
	}); err != boom || n != 2 {
		t.Errorf("fn's error at step 2: Replay returned %v after %d steps", err, n)
	}
	r, _ = playback.NewReader(strings.NewReader(`{"recording":{"start":"2026-01-01T10:00:00Z"}}`+"\n"+`{"stop":true}`+"\n"), app)
	d, _ = playback.NewDriver(app)
	var kinds []playback.StepKind
	if err := playback.Replay(r, d, func(s *playback.Step) error {
		kinds = append(kinds, s.Kind)
		if len(s.Advances) != 0 {
			t.Errorf("step %v: advances %v, want none (nothing admitted, no +inf in a recording)", s.Kind, s.Advances)
		}
		return nil
	}); err != nil || len(kinds) != 3 || kinds[2] != playback.StepEnd {
		t.Errorf("an empty recording: %v %v", kinds, err)
	}
}
