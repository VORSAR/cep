package runtime

import (
	"context"
	"errors"
	"fmt"
)

// Drain runs the drain barrier for app: the app's input ends; every output produced before the barrier has been
// through its sink when it returns. For an active app the ticks stop first, then the source context is cancelled
// and every Run goroutine awaited until ctx's deadline; a run
// that did not return makes Drain return the stuck count wrapped in ctx.Err() without the barrier (the input is
// refused from here; a repeated Drain runs the barrier without waiting again). A Drain that finds another one at this
// waits for it, until its own ctx's deadline or, with ErrClosed, until Close has stopped the runtime. A never-activated
// app is drained at once: nothing was delivered, nothing is recorded. A second Drain of a drained app returns the same
// result.
//
// The app's phase is draining while any Drain of it is in flight, and for good once one has queued an item (the
// quiet item or the drain item). A Drain that returns an error having queued nothing leaves the app as it is without
// that Drain: draining if another Drain is in flight or has queued an item, else taking input if Activate has
// started the app's flushers and recorder, else inactive.
func (r *Runtime) Drain(ctx context.Context, app AppID) (DrainResult, error) {
	a, err := r.appOf(app)
	if err != nil {
		return DrainResult{}, err
	}
	if appPhase(a.phase.Load()) == phaseRemoved {
		return DrainResult{}, ErrRemoved
	}
	a.holdDraining()
	var runs []error
	if a.started.Load() {
		runs, err = r.awaitRuns(ctx, a)
		if err != nil {
			a.releaseDraining() // a no-op once the quiet item is queued: the app stays draining
			return DrainResult{Runs: runs}, err
		}
	}
	ch, err := r.queueDrain(ctx, a, app)
	if err != nil {
		return DrainResult{Runs: runs}, err
	}
	rep, err := r.await(ctx, ch)
	if err != nil {
		return DrainResult{Runs: runs}, err
	}
	if err := r.awaitMarkers(ctx, rep.markers); err != nil {
		return DrainResult{Runs: runs}, err
	}
	// every alert is out: the recording is waited for only until the deadline
	r.awaitRecordingStop(ctx, a, rep.recMarker)
	return DrainResult{Pending: rep.pending, Runs: runs}, nil
}

// markDraining moves an inactive or active app to phaseDraining; a removed app stays removed.
func (a *appState) markDraining() {
	if !a.phase.CompareAndSwap(int32(phaseInactive), int32(phaseDraining)) {
		a.phase.CompareAndSwap(int32(phaseActive), int32(phaseDraining))
	}
}

// holdDraining begins a Drain: the phase moves to draining at once, before any lock, so the input is refused from
// here; then the Drain is counted in a.holds under runMu and the phase is moved again, because a releaseDraining
// that ran between the first move and the lock may have put it back. From then on, whatever this Drain waits for, no
// other one's releaseDraining moves the phase.
func (a *appState) holdDraining() {
	a.markDraining()
	a.runMu.Lock()
	defer a.runMu.Unlock()
	a.holds++
	a.markDraining()
}

// releaseDraining ends a Drain that queued nothing. Once a Drain has queued the quiet item
// the app is quieted and stays draining. Otherwise this Drain's hold is given up, and when it was the last one the
// drain flag is cleared and the phase restored. A Drain that queued its drain item never calls this, so its hold
// keeps the app draining. A Drain that has queued the quiet item and not yet set waited holds the app too, so whoever
// gives up meanwhile is not the last.
func (a *appState) releaseDraining() {
	a.runMu.Lock()
	defer a.runMu.Unlock()
	if a.waited {
		return
	}
	a.holds--
	if a.holds > 0 {
		return // another Drain is in flight, or queued its drain item: the phase is its to keep
	}
	a.draining.Store(false)
	a.restorePhase()
}

// restorePhase moves a draining app back to what Activate has made it, read now and not when the Drain began: to
// inactive, then on to active once Activate's last step has started the app's flushers and recorder (a.opened), and
// not merely once the router has activated it (a.started), so the input never opens before they run. The read comes
// after the move, so an Activate whose own move to active met phaseDraining is finished here. An active app reads
// inactive for an instant on the way: a call landing in it is refused as not activated, as it was refused as
// drained just before. The caller holds runMu.
func (a *appState) restorePhase() {
	a.phase.CompareAndSwap(int32(phaseDraining), int32(phaseInactive))
	if a.opened.Load() {
		a.phase.CompareAndSwap(int32(phaseInactive), int32(phaseActive))
	}
}

// queueDrain sets the drain flag, then queues the drain item and returns its reply channel. When nothing was queued
// it gives up this Drain's hold, which clears the flag and restores the phase once no Drain holds the app.
func (r *Runtime) queueDrain(ctx context.Context, a *appState, app AppID) (chan reply, error) {
	a.draining.Store(true)
	it := item{kind: iDrain, app: app, reply: make(chan reply, 1)}
	if err := r.enqueue(ctx, it); err != nil {
		a.releaseDraining() // nothing was queued by this Drain
		return nil, err
	}
	return it.reply, nil
}

// awaitRecordingStop waits for the recording's marker m, if there is one, until ctx's deadline: a marker still open
// at the deadline cuts the recording.
func (r *Runtime) awaitRecordingStop(ctx context.Context, a *appState, m chan struct{}) {
	if m != nil {
		if r.recordingWait != nil { // the package's tests only
			r.recordingWait()
		}
		select {
		case <-m:
		case <-r.stopped:
		case <-ctx.Done():
			select {
			case <-m: // written as the deadline passed: complete
			default: // a live recording's stop, or a stopped recording's queued records, still unwritten
				a.rec.cut()
			}
		}
	}
}

// takeRunTurn waits for the app's one turn at waiting for its runs, until ctx's deadline or until Close has stopped
// the runtime. Whoever has it gives it back (leaveRunTurn). A free turn is taken whether or not ctx has ended: a
// repeated Drain then still reports the runs.
func (r *Runtime) takeRunTurn(ctx context.Context, a *appState) error {
	select {
	case a.runTurn <- struct{}{}:
		return nil
	default:
	}
	select {
	case a.runTurn <- struct{}{}:
		return nil
	case <-r.stopped:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *appState) leaveRunTurn() { <-a.runTurn }

// quieted says a Drain has queued the quiet item and listed the runs. Only the Drain whose turn it is asks.
func (a *appState) quieted() bool {
	a.runMu.Lock()
	defer a.runMu.Unlock()
	return a.waited
}

// endRuns refuses every later Run, asks the runs to end and returns them. Run adds to the list and looks at waited in
// one step under runMu, so a run is in the list returned, which changes no more, or never starts.
func (a *appState) endRuns() []*runState {
	a.runMu.Lock()
	a.waited = true
	list := a.runs
	a.runMu.Unlock()
	a.cancelSrc()
	return list
}

// awaitRuns quiets the ticks, cancels the source context and waits for every Run goroutine, once per app and one Drain
// at a time: whoever comes meanwhile waits for its turn. A repeated Drain gets the collected returns at once.
func (r *Runtime) awaitRuns(ctx context.Context, a *appState) ([]error, error) {
	if err := r.takeRunTurn(ctx, a); err != nil {
		return nil, err // nothing queued by this Drain
	}
	defer a.leaveRunTurn()
	again := a.quieted()
	if !again { // the ticks stop before the sources
		if err := r.enqueue(ctx, item{kind: iQuiet, app: a.id}); err != nil {
			return nil, err // nothing queued: Drain leaves the app live, or the turn to the next
		}
	}
	list := a.endRuns()
	runs := make([]error, len(list))
	stuck := 0
	for i, rs := range list {
		if again { // a repeated Drain runs the barrier without waiting for the runs again
			select {
			case <-rs.done:
				runs[i] = runReturn(rs.err)
			default:
			}
			continue
		}
		select {
		case <-rs.done:
			runs[i] = runReturn(rs.err)
		case <-ctx.Done():
			stuck++
		}
	}
	if stuck > 0 {
		return runs, fmt.Errorf("runtime: app %d: %d source goroutine(s) did not return before the deadline: %w", a.id, stuck,
			ctx.Err())
	}
	return runs, nil
}

// runReturn is a run's return as Drain reports it: context.Canceled, the cancel Drain sent, reads as nil.
func runReturn(err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
