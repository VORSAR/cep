package runtime_test

// Start recovers a NewBody that panics inside Start into an error.

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/runtime"
)

// TestStartRecoversNewBodyPanic: a NewBody that panics makes Start return an error, never panic its caller.
func TestStartRecoversNewBodyPanic(t *testing.T) {
	app := emittingApp(t, func(event.Event) error { return nil })
	app.Rules[0].NewBody = func(runtime.Emit) partition.Body { panic("a planner bug") } //nolint:forbidigo // PERMANENT reason="a planted panic: the test proves the engine recovers or reports it" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
	var err error
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("Start panicked: %v, want an error", p)
			}
		}()
		_, err = runtime.Start(runtime.Config{Shards: 2, Now: rtNow}, []runtime.App{app})
	}()
	if err == nil {
		t.Fatal("Start with a panicking NewBody returned no error")
	}
}
