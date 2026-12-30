package cep_test

// A rule with a pattern through the public API: its alert comes while the app runs.

import (
	"context"
	"testing"
	"time"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// agentAction is one row of the kill switch's stream AgentActions, dated ms after 10:00, in session s1 and without an
// exception; destination "" is null.
func agentAction(at int64, agent, eventID, action, resource, destination string) func(cepio.RowWriter) error {
	return func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("agentId"), agent)
		w.SetString(w.AttrIndex("sessionId"), "s1")
		w.SetString(w.AttrIndex("eventId"), eventID)
		w.SetString(w.AttrIndex("action"), action)
		w.SetString(w.AttrIndex("resource"), resource)
		w.SetNull(w.AttrIndex("destination"))
		if destination != "" {
			w.SetString(w.AttrIndex("destination"), destination)
		}
		w.SetBool(w.AttrIndex("hasSendGrant"), false)
		w.SetTimestamp(w.AttrIndex("ts"), fcAt(10*3600)+at)
		return nil
	}
}

// TestKillSwitchAlertsBeforeStop: the shipped kill switch, given a sensitive read at 10:00 and a send at 10:03, alerts
// once another agent's harmless read, dated past 10:05, has taken the clock, two minutes behind the newest record, past
// the send; the app still runs then. The alert is dated at the send and holds both records whole, and the stop adds no
// second one.
func TestKillSwitchAlertsBeforeStop(t *testing.T) {
	t.Parallel()
	const minute = 60_000
	ctx := fcCeiling(t)
	eleven := time.UnixMilli(fcAt(11 * 3600)).UTC() // no record is dated ahead of it
	r := fcNew(t, cep.Config{Now: func() time.Time { return eleven }})
	received, alerted := &inmemory.Sink{}, make(chan struct{}, 1)
	sink := &fcFuncSink{mode: cepio.Append, write: func(ctx context.Context, e cepio.OutEvent) error {
		err := received.Write(ctx, e)
		select {
		case alerted <- struct{}{}:
		default: // an earlier alert is still unread
		}
		return err
	}}
	h := fcDeploy(t, ctx, r, "kill switch", fcExample(t, "01-agent-kill-switch.cep"), cep.WithSink("AgentKillSwitch", sink))
	fcStart(t, ctx, h)
	sensitive, err := h.Table("SensitiveResources")
	if err != nil {
		t.Fatal(err)
	}
	if err := sensitive.Upsert(ctx, func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("resource"), "vault")
		return nil
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	in := fcInput(t, h, "AgentActions")
	fcSend(t, ctx, in, agentAction(0, "a1", "r1", "read", "vault", ""))
	fcSend(t, ctx, in, agentAction(3*minute, "a1", "e1", "send", "vault", "outside"))
	fcSend(t, ctx, in, agentAction(5*minute+1, "a2", "u1", "read", "wiki", ""))
	select {
	case <-alerted:
	case <-ctx.Done():
		t.Fatalf("no alert before the stop: %v (state: the sink receiving the alert)", ctx.Err())
	}
	const want = `{"attrs":{"agentId":"a1","evidence":[` +
		`{"attrs":{"action":"read","agentId":"a1","destination":null,"eventId":"r1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:00:00.000Z"},"step":"read","stream":"AgentActions"},` +
		`{"attrs":{"action":"send","agentId":"a1","destination":"outside","eventId":"e1","hasSendGrant":false,"resource":"vault","sessionId":"s1","ts":"2026-01-01T10:03:00.000Z"},"step":"egress","stream":"AgentActions"}],` +
		`"reason":"sensitive-read-then-unapproved-egress","sessionId":"s1","ts":"2026-01-01T10:03:00.000Z"},"stream":"AgentKillSwitch","ts":"2026-01-01T10:03:00.000Z"}`
	if got := received.Received(); len(got) != 1 || string(got[0].Canonical) != want {
		t.Errorf("before the stop the sink has %d alerts, the first of\n%s\nwant one,\n%s", len(got), firstCanonical(got), want)
	}
	if rep := fcStop(t, ctx, h); rep.UnfiredTimers != 0 || len(rep.SourceErrors) != 0 {
		t.Errorf("the stop's report %+v; want nothing unfired and no error", rep)
	}
	if n := len(received.Received()); n != 1 {
		t.Errorf("%d alerts after the stop, want the same one", n)
	}
}

// firstCanonical is the first record's canonical form, or "" without one.
func firstCanonical(records []inmemory.Record) string {
	if len(records) == 0 {
		return ""
	}
	return string(records[0].Canonical)
}
