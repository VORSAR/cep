package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
)

// Remove unregisters a drained or inactive app: the router drops its routes, every shard frees its state, each sink
// flusher and the recorder goroutine return after their last marker (the queues are never closed), the slot is nil.
// Removing an active app is an error; removing twice is ErrRemoved.
//
// Once the removal is queued, Remove waits for the router's answer whatever ctx does, so no app is removed behind a
// caller that gave up; Close unblocks the wait.
func (r *Runtime) Remove(ctx context.Context, app AppID) error {
	return r.remove(ctx, app, r.requestCommitted)
}

// remove is Remove with ask as its way to the router: requestCommitted, or request for Close, which has to answer at
// its deadline and may give up on a queued removal, since the runtime it then stops ends with every app in it.
func (r *Runtime) remove(ctx context.Context, app AppID, ask func(context.Context, item) (reply, error)) error {
	a, err := r.appOf(app)
	if err != nil {
		return err
	}
	if f := r.removeFault; f != nil { // the package's tests only
		if err := f(app); err != nil {
			return err
		}
	}
	switch appPhase(a.phase.Load()) {
	case phaseActive:
		return fmt.Errorf("%w (app %d)", ErrActive, app)
	case phaseRemoved:
		return ErrRemoved
	}
	rep, err := ask(ctx, item{kind: iRemove, app: app}) // the router refuses a second removal
	if err != nil {
		return err
	}
	a.phase.Store(int32(phaseRemoved))
	a.cancelSrc()
	// The sinks' context ends here, before the flushers are awaited: the app is being
	// discarded, so a Write still blocked on its context returns, the last marker passes, and the flusher returns.
	a.notifyRemoved()
	if err := r.awaitMarkers(ctx, rep.markers); err != nil {
		return err
	}
	if rep.recMarker != nil {
		return r.awaitSignal(ctx, rep.recMarker)
	}
	return nil
}

// notifyRemoved runs the app's OnRemoved at most once, through the sync.Once Remove and Close share.
func (a *appState) notifyRemoved() {
	a.removed.Do(func() {
		if a.onRemoved != nil {
			a.onRemoved()
		}
	})
}

// Close drains every active app and removes every app in reverse id order, then stops the router, the shards and
// the ticker. Past ctx's deadline it signals every goroutine and returns ctx.Err(); a Write or a run that never
// returns keeps its goroutine. Only the first Close does this, and only its own ctx ends it early; the removals that
// failed before are joined to its error. A later one waits, until its own ctx's deadline, for the first to stop the
// runtime and for every goroutine to return: nil once they have, ctx's error otherwise.
func (r *Runtime) Close(ctx context.Context) error {
	// The in-flight gate first: no Add or Activate begins from here, in the first Close and in every other.
	idle, first := r.inflight.close()
	if !first {
		return r.awaitReturned(ctx)
	}
	early, failed := r.shutDown(ctx, idle)
	late := r.awaitReturned(ctx)
	err := cmp.Or(early, late)
	if len(failed) == 0 {
		return err // what ended it early as it is, or nil
	}
	if err != nil && !errors.Is(err, ctx.Err()) { // a removal's own, which failed as ctx ended
		failed = append(failed, ctx.Err())
	}
	return errors.Join(append([]error{err}, failed...)...) // a removal that failed is reported, never dropped
}

// shutDown is the first Close's work: the wait for the calls inside the in-flight gate, every app closed in reverse id
// order unless that wait met ctx's deadline, then the runtime stopped. early is the ctx error that ended it early,
// failed the removals that failed without one.
func (r *Runtime) shutDown(ctx context.Context, idle <-chan struct{}) (early error, failed []error) {
	// The Adds and Activates inside finish before the apps are listed. Waited on with ctx: the router may be waiting on
	// a stuck sink.
	select {
	case <-idle:
	case <-ctx.Done():
		early = ctx.Err()
	}
	if early == nil {
		early, failed = r.closeApps(ctx)
	}
	r.stopRuntime()
	go func() { r.wg.Wait(); close(r.returned) }() // nothing joins wg once the runtime is stopped
	return early, failed
}

// closeApps drains every started app and removes every app not yet removed, in reverse id order, until the first ctx
// error, which it returns with the removals that failed without one.
func (r *Runtime) closeApps(ctx context.Context) (first error, failed []error) {
	apps := r.appList()
	for id := len(apps) - 1; id >= 0 && first == nil; id-- {
		a := apps[id]
		if a == nil || appPhase(a.phase.Load()) == phaseRemoved {
			continue
		}
		stop, fail := r.closeApp(ctx, id, a)
		first = stop
		if fail != nil {
			failed = append(failed, fail)
		}
	}
	return first, failed
}

// closeApp drains app id if the router started it, then removes it: stop is the error that ends Close's loop (a
// failure at ctx's deadline), failed a removal that failed without one. An Undeploy that got there first, at either
// step, is nothing to report: stop is then ctx's own error, which is nil while ctx goes on.
func (r *Runtime) closeApp(ctx context.Context, id int, a *appState) (stop, failed error) {
	if a.started.Load() { // activated by the router, whatever the caller-side phase reads
		switch _, err := r.Drain(ctx, AppID(id)); {
		case errors.Is(err, ErrRemoved):
			return ctx.Err(), nil
		case err != nil && ctx.Err() != nil:
			return err, nil
		}
	}
	switch err := r.remove(ctx, AppID(id), r.request); { // ctx ends the wait for the router's answer too
	case err == nil:
		return nil, nil
	case errors.Is(err, ErrRemoved):
		return ctx.Err(), nil
	case ctx.Err() != nil:
		return err, nil
	default:
		return nil, fmt.Errorf("runtime: Close: app %d: %w", id, err)
	}
}

// stopRuntime closes r.stopped under inflight.mu, then ends every app's sink context and runs its OnRemoved if no
// Remove did.
func (r *Runtime) stopRuntime() {
	r.inflight.mu.Lock() // excludes Activate's and Run's goroutine starts, and the router's listing of an added app
	close(r.stopped)
	r.inflight.mu.Unlock()
	for _, a := range r.appList() {
		if a != nil {
			a.cancelSrc()
			a.notifyRemoved()
		}
	}
}

// awaitReturned waits, until ctx's deadline, for every goroutine the runtime started to have returned: nil once they
// have, whether or not ctx has ended too.
func (r *Runtime) awaitReturned(ctx context.Context) error {
	select {
	case <-r.returned:
		return nil
	case <-ctx.Done():
	}
	select { // with both there, the wait above picks either
	case <-r.returned:
		return nil
	default:
		return ctx.Err()
	}
}
