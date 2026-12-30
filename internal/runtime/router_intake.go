package runtime

import (
	"fmt"
	"time"

	"github.com/vorsar/cep/internal/clock"
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/table"
)

func (rt *router) ingest(it item) {
	switch it.kind {
	case iAdd, iRemove, iActivate, iQuiet, iDrain:
		rt.ingestLifecycle(it)
	case iBatchEnd:
		rt.ingestBatchEnd(it)
	case iEvent:
		rt.ingestEvent(it)
	case iReject:
		rt.ingestReject(it)
	case iTick:
		rt.tickApps(it.now)
		if it.reply != nil { // the internal ticker's: its next interval starts here
			it.reply <- reply{}
		}
	case iWrite:
		rt.writeTable(it)
	case iStats:
		rt.statsCut(it.reply)
	}
}

// inputApp is the app a stream input reaches: nil if the app is gone, and nil, the input counted as after the drain,
// if the router has drained it. It reads the router's own a.drained, never the caller's phase, so a batch end queued
// between Stop and the drain item is still counted and recorded (known issue S3.3-1-3).
func (rt *router) inputApp(id AppID, stream int) *appState {
	a := rt.app(id)
	if a == nil || a.ing == nil {
		return nil
	}
	if a.drained {
		a.after[stream]++
		return nil
	}
	return a
}

// ingestBatchEnd counts a batch end of a live app and queues its record.
func (rt *router) ingestBatchEnd(it item) {
	a := rt.inputApp(it.app, it.stream)
	if a == nil {
		return
	}
	a.batches[it.stream]++
	a.rec.put(recItem{kind: rBatchEnd, stream: it.stream, batch: it.batch})
}

// ingestEvent runs the ingest step for an event of a live app, at the time the event was handed in (raised to the last
// stamp), and queues its record. An event dated too far past that stamp is rejected instead, as a payload that failed
// its schema is: admitted, it would wait in every rule with a clock, and hold memory, until that clock reaches its
// date.
func (rt *router) ingestEvent(it item) {
	a := rt.inputApp(it.app, it.ev.StreamID)
	if a == nil {
		return
	}
	stamp := rt.raiseStamp(it.now)
	sch, limit := a.app.Schemas[it.ev.StreamID], rt.r.cfg.maxAheadMs()
	if sch.TimeAttr() == event.ArrivalTime {
		it.ev.Ts = stamp // a stream stamped on arrival
	} else if isAhead(it.ev.Ts, stamp, limit) {
		a.reject(it.ev.StreamID, stamp, aheadFault(sch, it.ev.Ts, stamp, limit))
		return
	}
	rt.event(a, &it.ev, stamp, it.info)
	// queued after the ingest step, still in intake order: the step writes the flag into a declared text_invisibles
	// slot, and the channel hand-off orders that write before the recorder goroutine reads the event
	a.rec.put(recItem{kind: rEvent, ev: it.ev, arrival: stamp, payload: it.payload})
}

// isAhead says ts lies more than limit ms past stamp; limit is 0 or more. Two times can lie further apart than an int64
// holds: their difference then wraps below 0.
func isAhead(ts, stamp, limit int64) bool {
	distance := ts - stamp
	return ts > stamp && (distance < 0 || distance > limit)
}

// aheadFault is the fault of an event dated ts, more than limit ms past its arrival stamp: its time attribute's value
// is out of range.
func aheadFault(sch event.Schema, ts, stamp, limit int64) *event.DecodeError {
	const layout = "2006-01-02T15:04:05.000Z"
	name := sch.Attr(sch.TimeAttr()).Name
	return &event.DecodeError{Reason: event.DecodeType, Attr: name, Msg: fmt.Sprintf(
		"the time attribute %q is %s, more than %v past its arrival at %s", name, time.UnixMilli(ts).UTC().Format(layout),
		time.Duration(limit)*time.Millisecond, time.UnixMilli(stamp).UTC().Format(layout))}
}

// ingestReject rejects an input of a live app that failed its stream's schema or the format's limits.
func (rt *router) ingestReject(it item) {
	a := rt.inputApp(it.app, it.stream)
	if a == nil {
		return
	}
	a.reject(it.stream, rt.raiseStamp(it.now), it.fault)
}

// reject records an input of stream refused for fault, at its arrival stamp, and counts it in the ingest step.
func (a *appState) reject(stream int, stamp int64, fault *event.DecodeError) {
	a.rec.put(recItem{kind: rRejected, stream: stream, arrival: stamp, fault: fault})
	a.ing.Reject(stream, stamp)
}

// tickApps ticks every activated app the router still drives, in app order.
func (rt *router) tickApps(now int64) {
	r := rt.r
	stamp := rt.raiseStamp(now)
	for _, a := range r.appList() {
		// the clock starts at Start
		if a == nil || a.ing == nil || !a.activated || a.drained || a.quiet {
			continue
		}
		a.rec.put(recItem{kind: rTick, arrival: stamp}) // the raised stamp: what the ingest step uses
		rt.tickApp(a, stamp)
	}
}

// writeTable applies a table write to a live app and records each row written.
func (rt *router) writeTable(it item) {
	a := rt.app(it.app)
	if a == nil || a.ing == nil {
		it.reply <- reply{err: ErrRemoved}
		return
	}
	if a.drained {
		it.reply <- reply{err: ErrDrained}
		return
	}
	it.reply <- reply{err: a.applyWrite(it.table, it.op, it.rows)}
}

// applyWrite applies one table write to a and queues one record per row written (Records counts lines); a
// write that fails records nothing.
func (a *appState) applyWrite(table int, op TableOp, rows [][]event.Value) error {
	if err := a.write(table, op, rows); err != nil {
		return err
	}
	for _, row := range copyRows(rows) {
		a.rec.put(recItem{kind: rTable, table: table, op: op, rows: [][]event.Value{row}})
	}
	return nil
}

// event is one event's step: the ingest step (stamping e in place), the offers by key, and one message per shard,
// each a view delivered before the next step. The caller checks the app is not drained and gives the
// arrival stamp. adv is the ingest step's, valid until its next call.
func (rt *router) event(a *appState, e *event.Event, arrival int64, info event.Decoded) (late bool,
	adv []clock.WMAdvance) {
	reg := a.ing.Registry()
	before := reg.Admission(e.StreamID)
	late, adv = a.ing.Event(e, arrival, info)
	if late {
		a.late[e.StreamID]++
		return true, adv
	}
	adm := reg.Admission(e.StreamID)
	reached := min(e.Ts, a.ing.stamp)       // the ingest step has raised the stamp to e's arrival
	tables, _ := e.Tables.(*table.Snapshot) // the event's own snapshot: its walk's timers read it too
	for i := range rt.offers {
		rt.offers[i] = rt.offers[i][:0]
	}
	for _, rr := range a.byStream[e.StreamID] {
		key, ok := routeKey(rr.attrs, e.Values)
		if !ok {
			a.keyErr[rr.rule]++ // a null or NaN part: this rule's key error only (SEMANTICS §9, §10)
			continue
		}
		sid := rt.shardOf(a.id, rr.rule, rr.attrs != nil, key)
		rt.offers[sid] = append(rt.offers[sid], offer{rule: rr.rule, key: key})
	}
	for sid := range rt.r.shards {
		if len(rt.offers[sid]) == 0 && len(adv) == 0 && adm == before {
			continue
		}
		m := message{kind: mWalk, app: a.id, adv: adv, tables: tables, admStream: e.StreamID, adm: adm}
		if len(rt.offers[sid]) > 0 {
			m.ev, m.reached, m.offers = *e, reached, rt.offers[sid]
		}
		rt.deliver(sid, m)
	}
	return false, adv
}

// tickApp is one app's idle tick, shared by the router and Sync.
func (rt *router) tickApp(a *appState, stamp int64) []clock.WMAdvance {
	adv := a.ing.Tick(stamp)
	if len(adv) > 0 {
		rt.broadcast(message{kind: mWalk, app: a.id, adv: adv, tables: a.ing.Snapshot()})
	}
	return adv
}

// copyRows is a table write's rows as the record's own: the caller may reuse its slices once TableWrite returns.
func copyRows(rows [][]event.Value) [][]event.Value {
	out := make([][]event.Value, len(rows))
	for i, row := range rows {
		out[i] = append([]event.Value(nil), row...)
	}
	return out
}
