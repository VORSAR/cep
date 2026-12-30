package cep_test

// A rule with a pattern through the public API: its alert comes while the app runs.

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

// sentAction is one record of the kill switch's stream and the time its source has it, both in ms after 10:00.
type sentAction struct {
	at, dated                                     int64
	agent, eventID, action, resource, destination string
}

// TestKillSwitchAlertsAfterItsWebhookHangs: the shipped kill switch's own webhook hangs for 180 s, longer than its
// stream's 2 minutes, while the queue to it is full, so the engine stands still. Meanwhile an agent reads what is
// sensitive and sends it out. Once the webhook answers, that send alerts too and nothing is late, whether its records
// waited in the engine's queue or their source, which hands in one at a time, had to hold them back: neither is the
// source's silence. The ticker runs on synctest's clock, which moves only once every goroutine waits, and the engine's
// clock moves with it.
func TestKillSwitchAlertsAfterItsWebhookHangs(t *testing.T) {
	t.Parallel()
	const sec = int64(1000)
	harmless := func(at, dated int64) sentAction { return sentAction{at, dated, "z", "u", "read", "wiki", ""} }
	// One second out of order, this record leaves the stream's clock where it is, so the tick behind it finds that clock
	// as the last record before the hang left it.
	stuck := harmless(125*sec+500, 124*sec)
	everySecond := []sentAction{stuck}
	for at := 126*sec + 500; at < 305*sec; at += sec {
		everySecond = append(everySecond, harmless(at, at))
	}
	everySecond[30].agent, everySecond[30].resource = "a1", "vault"
	everySecond[31].agent, everySecond[31].action, everySecond[31].destination = "a1", "send", "outside"

	for name, c := range map[string]struct {
		intake int
		sent   []sentAction // while the webhook hangs
	}{
		"its records wait in the queue": {intake: 1024, sent: []sentAction{
			stuck,
			{126*sec + 500, 126*sec + 500, "a1", "r1", "read", "vault", ""},
			{127*sec + 500, 127*sec + 500, "a1", "e1", "send", "vault", "outside"},
		}},
		"the queue is full and its source holds them back": {intake: 1, sent: everySecond},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
				t.Cleanup(cancel)
				var now atomic.Int64 // the engine's clock, in ms after 10:00
				until := func(at int64) {
					for now.Load() < at {
						now.Add(sec / 2)
						synctest.Sleep(time.Second / 2)
					}
				}
				// One shard gives out every alert of one step of the clock together. Of six, the webhook holds the first,
				// its queue the second, and the engine waits with the rest.
				r := fcNew(t, cep.Config{Shards: 1, SinkQueue: 1, Intake: c.intake, TickEvery: time.Second,
					Now: func() time.Time { return time.UnixMilli(fcAt(10*3600) + now.Load()) }})
				received, answer, calls := &inmemory.Sink{}, make(chan struct{}), atomic.Int64{}
				release := sync.OnceFunc(func() { close(answer) })
				t.Cleanup(release)
				sink := &fcFuncSink{mode: cepio.Append, write: func(ctx context.Context, e cepio.OutEvent) error {
					calls.Add(1)
					<-answer
					return received.Write(ctx, e)
				}}
				h := fcDeploy(t, ctx, r, "kill switch", fcExample(t, "01-agent-kill-switch.cep"),
					cep.WithSink("AgentKillSwitch", sink), cep.WithTableRows("SensitiveResources", func(w cepio.RowWriter) error {
						w.SetString(w.AttrIndex("resource"), "vault")
						return nil
					}))
				fcStart(t, ctx, h)
				in := fcInput(t, h, "AgentActions")
				send := func(a sentAction) error {
					return in.SendRow(ctx, "", agentAction(a.dated, a.agent, a.eventID, a.action, a.resource, a.destination))
				}

				var before []sentAction
				for i := range 6 {
					agent := fmt.Sprintf("b%d", i)
					before = append(before, sentAction{sec, 0, agent, "r", "read", "vault", ""},
						sentAction{sec, sec, agent, "e", "send", "vault", "outside"})
				}
				// Less than a minute apart, so no tick moves the clock. The last one does, past the six sends.
				before = append(before, harmless(50*sec, 50*sec), harmless(100*sec, 100*sec), harmless(125*sec, 125*sec))
				for _, a := range before {
					until(a.at)
					if err := send(a); err != nil {
						t.Fatalf("SendRow at %d ms: %v", a.at, err)
					}
				}
				synctest.Wait()
				if n := calls.Load(); n != 1 {
					t.Fatalf("%d calls of the webhook; want it to hold the first of six alerts", n)
				}

				backlog, sent := make(chan sentAction, len(c.sent)), make(chan error, 1)
				go func() {
					for a := range backlog {
						if err := send(a); err != nil {
							sent <- err
							return
						}
					}
					sent <- nil
				}()
				for _, a := range c.sent {
					until(a.at)
					backlog <- a
				}
				close(backlog)
				until((125 + 180) * sec)
				release()
				if err := <-sent; err != nil {
					t.Fatalf("the source's SendRow: %v", err)
				}
				fcStop(t, ctx, h)

				var agents []any
				for _, rec := range received.Received() {
					agents = append(agents, rec.Values[0])
				}
				if want := []any{"b0", "b1", "b2", "b3", "b4", "b5", "a1"}; !slices.Equal(agents, want) {
					t.Errorf("alerts for %v; want %v", agents, want)
				}
				st := fcStats(t, ctx, h)
				if late, rule := st.Streams["AgentActions"].Late, st.Rules["AgentKillSwitch"]; late != 0 || rule.ConstructLate != 0 {
					t.Errorf("Late %d, ConstructLate %d; want 0 and 0", late, rule.ConstructLate)
				}
			})
		})
	}
}

// firstCanonical is the first record's canonical form, or "" without one.
func firstCanonical(records []inmemory.Record) string {
	if len(records) == 0 {
		return ""
	}
	return string(records[0].Canonical)
}
