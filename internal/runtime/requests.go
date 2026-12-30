package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/vorsar/cep/internal/event"
)

func (r *Runtime) isStopped() bool {
	select {
	case <-r.stopped:
		return true
	default:
		return false
	}
}

func (r *Runtime) appOf(app AppID) (*appState, error) {
	if r.isStopped() {
		return nil, ErrClosed
	}
	apps := r.appList()
	if app < 0 || int(app) >= len(apps) {
		return nil, fmt.Errorf("runtime: no app %d", app)
	}
	if apps[app] == nil || appPhase(apps[app].phase.Load()) == phaseRemoved {
		return nil, ErrRemoved
	}
	return apps[app], nil
}

// gate is every entry point's caller-side check: the app's phase, then the drain flag.
func (r *Runtime) gate(app AppID) (*appState, error) {
	a, err := r.appOf(app)
	if err != nil {
		return nil, err
	}
	switch appPhase(a.phase.Load()) {
	case phaseInactive:
		return nil, ErrInactive
	case phaseDraining:
		return nil, ErrDrained // the phase changes before the sources are cancelled
	case phaseRemoved:
		return nil, ErrRemoved
	}
	if a.draining.Load() {
		return nil, ErrDrained
	}
	return a, nil
}

// enqueue hands it to the intake. This is the one place where an arrival takes its stamp: before it waits, so what it
// then waits in the intake for a held-up router (a sink that hangs, a full mailbox), or for room there, makes it no
// later. What its source holds back meanwhile can still be late: tick gives it an interval, SEMANTICS §2.1 the limit.
// Waiting senders are served in the order they came, so the stamps in the intake are in order but for the moment
// between a caller's reading the clock and its item's being queued: the router raises one that comes out of order to
// the last (raiseStamp), so no lock holds the callers apart here.
func (r *Runtime) enqueue(ctx context.Context, it item) error {
	if err := ctx.Err(); err != nil { // an expired context queues nothing: select would pick at random
		return err
	}
	switch it.kind {
	case iTick: // brings its own time
	case iWrite, iBatchEnd, iActivate, iQuiet, iDrain, iRemove, iStats: // the router stamps none of these
	default:
		// Events, rejected inputs, an app being added, and every kind not named above: a stamp nobody reads costs one
		// clock read, but an item the router stamps and nobody gave a time would silently count as old as the one before.
		it.now = r.cfg.Now()
	}
	select {
	case r.intake <- it:
		return nil
	case <-r.stopped:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runtime) request(ctx context.Context, it item) (reply, error) {
	it.reply = make(chan reply, 1)
	if err := r.enqueue(ctx, it); err != nil {
		return reply{}, err
	}
	return r.await(ctx, it.reply)
}

func (r *Runtime) await(ctx context.Context, ch chan reply) (reply, error) {
	select {
	case rep := <-ch:
		return rep, rep.err
	case <-r.stopped:
		return reply{}, ErrClosed
	case <-ctx.Done():
		return reply{}, ctx.Err()
	}
}

// awaitSignal waits for ch to close: ErrClosed once Close has stopped the runtime, ctx's error at its deadline.
func (r *Runtime) awaitSignal(ctx context.Context, ch <-chan struct{}) error {
	select {
	case <-ch:
		return nil
	case <-r.stopped:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// awaitMarkers waits, in order, for every marker to close, as awaitSignal waits for one.
func (r *Runtime) awaitMarkers(ctx context.Context, markers []chan struct{}) error {
	for _, m := range markers {
		if err := r.awaitSignal(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

// Closed says Close has begun: the facade checks it before reading a program (a Deploy after Close is ErrClosed).
func (r *Runtime) Closed() bool { return r.isStopped() || r.inflight.closed() }

// Tick hands a wall tick to the intake, behind every event already there.
func (r *Runtime) Tick(ctx context.Context, now int64) error {
	if !event.TimestampInRange(now) {
		return fmt.Errorf("runtime: Tick at %d ms: outside the years 0000-9999, which a recording cannot write", now)
	}
	if r.isStopped() {
		return ErrClosed
	}
	return r.enqueue(ctx, item{kind: iTick, now: now})
}

// TableWrite applies rows to one of app's tables in intake order and returns once the router has applied
// them: put rows are whole rows; delete rows are key values, in key order.
func (r *Runtime) TableWrite(ctx context.Context, app AppID, tableID int, op TableOp, rows [][]event.Value) error {
	a, err := r.gate(app)
	if err != nil {
		return err
	}
	// The declarations, read past the gate: Remove keeps the Set and empties it (completeRemove), so they stay valid.
	if a.app.Tables == nil || tableID < 0 || tableID >= a.app.Tables.Len() || (op != TablePut && op != TableDelete) {
		return fmt.Errorf("runtime: app %d: no table %d, or an unknown operation", app, tableID)
	}
	tb := a.app.Tables.Table(tableID)
	if err := CheckRows(tb.Name(), tb.Attrs(), rows); err != nil {
		return fmt.Errorf("runtime: app %d table %d: %w", app, tableID, err)
	}
	_, err = r.request(ctx, item{kind: iWrite, app: app, table: tableID, op: op, rows: rows})
	return err
}

// tick is the internal ticker (Config.TickEvery): a wall tick into the intake, behind the events before it, and the
// next one an interval after the router has handled it. So one tick is under way at a time. A next one taken while the
// first still waited would come in right behind it once a held-up router goes on, ahead of what a source could not hand
// in meanwhile, and would take the time that source waited for room for its silence.
func (r *Runtime) tick() {
	defer r.wg.Done()
	t := time.NewTimer(r.cfg.TickEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
		case <-r.stopped:
			return
		}
		if _, err := r.request(context.Background(), item{kind: iTick, now: r.cfg.Now()}); err != nil {
			return // ErrClosed, wherever Close found it
		}
		t.Reset(r.cfg.TickEvery)
	}
}

// stopping says the runtime is stopped (isStopped: Close has closed r.stopped): a loop checks it first, so nothing
// starts after the stop.
func (r *Runtime) stopping() bool { return r.isStopped() }
