package cep

import (
	"context"
	"errors"
	"fmt"

	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
)

// AppHandle is one deployed app: an immutable record of its ids, names and bindings whose methods call the engine,
// which owns every goroutine, phase and counter. It is safe for concurrent use.
type AppHandle struct {
	rt       *runtime.Runtime
	id       runtime.AppID
	name     string
	plan     *plan.App
	streams  map[string]int // stream name → id
	tables   map[string]int // table name → id
	sinkRows map[string][]int
	adapters []func(ctx context.Context) runtime.Sink
	sources  []boundSource
	lints    []Diagnostic
}

// StopReport is what Stop found.
type StopReport struct {
	// alerts that were still waiting for time when the app stopped (drained_pending); a match that was still waiting for
	// an event is not one. 0 too when Stop returned an error before it could count them
	UnfiredTimers int64
	// per bound source stream: Open's non-nil return, context.Canceled excluded; nil when none
	SourceErrors map[string]error
}

// Name is the name Deploy was given: a label for diagnostics and recordings, not a key.
func (a *AppHandle) Name() string { return a.name }

// Lints are the findings that did not fail the deploy (E-NULL-002).
func (a *AppHandle) Lints() []Diagnostic { return append([]Diagnostic(nil), a.lints...) }

// Start activates the app: its sinks' flushers, its recorder (the header first) and its tables' starting rows, in one
// step of the engine; then it opens the sources, each on a goroutine the engine starts and stops. An error before the
// activation leaves the app as it was, and Start may be called again; once activated, Start fails only when a Stop,
// Undeploy or Close runs at the same time.
func (a *AppHandle) Start(ctx context.Context) error {
	if err := a.rt.Activate(ctx, a.id); err != nil {
		return mapErr(err)
	}
	runs := make([]func(context.Context) error, len(a.sources))
	for i, bs := range a.sources {
		h := newStreamInput(a.rt, a.id, bs.id, a.plan.Streams[bs.id].Schema)
		src := bs.src
		runs[i] = func(ctx context.Context) error { return src.Open(ctx, &emitter{h: h}) }
	}
	if len(runs) > 0 {
		if err := a.rt.Run(ctx, a.id, runs...); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Stop quiets the app's ticks, closes its sources, drains it and reports. A stopped app stays stopped: a restart is
// a new Deploy. Stop on a stopped app returns the same report.
//
// A restart forgets half-finished sequences: a match that still waits for an event at the stop raises no alert, and
// the new Deploy starts without it. The stopped app keeps the events of such matches in memory until Undeploy.
func (a *AppHandle) Stop(ctx context.Context) (StopReport, error) {
	res, err := a.rt.Drain(ctx, a.id)
	rep := StopReport{UnfiredTimers: res.Pending}
	for i, e := range res.Runs {
		if e != nil && i < len(a.sources) {
			if rep.SourceErrors == nil {
				rep.SourceErrors = map[string]error{}
			}
			rep.SourceErrors[a.sources[i].stream] = e
		}
	}
	return rep, mapErr(err)
}

// Undeploy stops the app if it is started and removes it; its sinks' context ends at the removal, before the
// flushers are awaited, so a Write still blocked on its context returns. A stopped app is removed without a second
// Stop. Once the engine has taken the removal, Undeploy waits for its answer even past ctx's deadline.
func (a *AppHandle) Undeploy(ctx context.Context) error {
	err := a.rt.Remove(ctx, a.id)
	if errors.Is(err, runtime.ErrActive) || errors.Is(err, runtime.ErrDrainIncomplete) {
		if _, derr := a.rt.Drain(ctx, a.id); derr != nil {
			return mapErr(derr)
		}
		err = a.rt.Remove(ctx, a.id)
	}
	return mapErr(err)
}

// Input is the programmatic feed for a source stream.
func (a *AppHandle) Input(stream string) (*StreamInput, error) {
	sid, ok := a.streams[stream]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownStream, stream)
	}
	if a.plan.Streams[sid].Derived {
		return nil, fmt.Errorf("%w: %q", ErrNotASourceStream, stream)
	}
	return newStreamInput(a.rt, a.id, sid, a.plan.Streams[sid].Schema), nil
}

// Table is the write API for a declared table.
func (a *AppHandle) Table(name string) (*Table, error) {
	tid, ok := a.tables[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownTable, name)
	}
	return tableFor(a, tid), nil
}

// Stats is a consistent cut of the app's counters, keyed by name.
func (a *AppHandle) Stats(ctx context.Context) (Stats, error) {
	st, err := a.rt.Stats(ctx)
	if err != nil {
		return Stats{}, mapErr(err)
	}
	return a.statsFrom(st), nil
}
