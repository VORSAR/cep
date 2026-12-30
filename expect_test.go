package cep_test

// Deploy's expect stage through the facade: the sandbox the expect blocks run in touches nothing live; the stage
// sits before bind, so a refused or cancelled deploy calls no connector factory; a construct this release cannot run
// is refused with an error wrapping errors.ErrUnsupported.

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
)

// exGrant fills 07's ConsentGrants.
func exGrant(tenant, app string, ts int64) func(cepio.RowWriter) error {
	return func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("tenantId"), tenant)
		w.SetString(w.AttrIndex("appId"), app)
		w.SetString(w.AttrIndex("grantedBy"), "admin")
		w.SetTimestamp(w.AttrIndex("ts"), ts)
		return nil
	}
}

// TestExpectSandboxTouchesNothingLive (rule 6).
func TestExpectSandboxTouchesNothingLive(t *testing.T) {
	t.Parallel()
	// guard: a Go-bound source is never opened and a Go-bound sink never written during Deploy.
	t.Run("bound source and sink untouched", func(t *testing.T) {
		t.Parallel()
		ctx := fcCeiling(t)
		r := fcNew(t, cep.Config{})
		var opens, writes atomic.Int64
		src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
			opens.Add(1)
			<-sctx.Done()
			return nil
		})
		sink := &fcFuncSink{mode: cepio.Append, write: func(context.Context, cepio.OutEvent) error {
			writes.Add(1)
			return nil
		}}
		fcDeploy(t, ctx, r, "07", fcExample(t, ex07), cep.WithSource("ConsentGrants", src), cep.WithSink("ConsentAlerts", sink))
		if opens.Load() != 0 || writes.Load() != 0 {
			t.Errorf("during Deploy: %d source opens, %d sink writes; want none (the blocks' alerts stay in the sandbox)", opens.Load(), writes.Load())
		}
	})
	// guard: the deployment's recording holds nothing of the blocks: empty after Deploy; header and stop only
	// after a Start and a Stop with no events.
	t.Run("recording holds nothing of the blocks", func(t *testing.T) {
		t.Parallel()
		ctx := fcCeiling(t)
		r := fcNew(t, cep.Config{})
		var buf bytes.Buffer
		_, bind := fcSink("ConsentAlerts")
		h := fcDeploy(t, ctx, r, "07", fcExample(t, ex07), bind, cep.WithRecording(&buf))
		if buf.Len() != 0 {
			t.Errorf("after Deploy the recording holds %q; want nothing", buf.String())
		}
		fcStart(t, ctx, h)
		fcStop(t, ctx, h)
		if st := fcStats(t, ctx, h); st.Recording.Records != 2 || st.Recording.Failed {
			t.Errorf("Recording %+v; want 2 records (header, stop), not failed:\n%s", st.Recording, buf.String())
		}
		if strings.Contains(buf.String(), "rogue") || strings.Contains(buf.String(), "crm") {
			t.Errorf("the recording carries a block's value:\n%s", buf.String())
		}
	})
	// guard: 07's blocks seed RegisteredApps with crm in their sandboxes; the live table stays empty, so a live
	// grant for crm alerts.
	t.Run("live table empty", func(t *testing.T) {
		t.Parallel()
		ctx := fcCeiling(t)
		r := fcNew(t, cep.Config{})
		sink, bind := fcSink("ConsentAlerts")
		h := fcDeploy(t, ctx, r, "07", fcExample(t, ex07), bind)
		fcStart(t, ctx, h)
		fcSend(t, ctx, fcInput(t, h, "ConsentGrants"), exGrant("t1", "crm", fcAt(1)))
		fcStop(t, ctx, h)
		recs := sink.Received()
		if len(recs) != 1 || !strings.Contains(string(recs[0].Canonical), `"crm"`) {
			t.Errorf("live outputs %v; want one alert for crm (a block's `given table` row is not in the deployed app)", recs)
		}
	})
	// a Deploy refused with E-EXP-001 returns no handle, and its bound source and sink are never used.
	t.Run("refused deploy registers no app", func(t *testing.T) {
		t.Parallel()
		ctx := fcCeiling(t)
		r := fcNew(t, cep.Config{})
		var opens, writes atomic.Int64
		src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
			opens.Add(1)
			<-sctx.Done()
			return nil
		})
		sink := &fcFuncSink{mode: cepio.Append, write: func(context.Context, cepio.OutEvent) error {
			writes.Add(1)
			return nil
		}}
		bad := exPlant(t, fcExample(t, ex07), "then ConsentAlerts [ ]", "then ConsentAlerts [ {tenantId: 't1'} ]")
		h, err := r.Deploy(ctx, "07", bad, cep.WithSource("ConsentGrants", src), cep.WithSink("ConsentAlerts", sink))
		exRefused(t, bad, h, err, exWant{2, "UnknownAppConsent", "", 1})
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
		if opens.Load() != 0 || writes.Load() != 0 {
			t.Errorf("%d source opens, %d sink writes; want none", opens.Load(), writes.Load())
		}
	})
}

// A failing block refuses the deploy before bind: the factory is never called.
func TestRefusedDeployCallsNoFactory(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	bad := exPlant(t, efAnnotated(t), "then ConsentAlerts [ ]", "then ConsentAlerts [ {tenantId: 't1'} ]")
	f := &efCounting{}
	h, err := r.Deploy(ctx, "07", bad, cep.WithConnectors(f))
	exRefused(t, bad, h, err, exWant{2, "UnknownAppConsent", "", 1})
	if n, m := f.sources.Load(), f.sinks.Load(); n != 0 || m != 0 {
		t.Errorf("the factory built %d sources and %d sinks for a refused deploy; want none (the expect stage runs before bind)", n, m)
	}
}

// A deploy whose ctx has ended (after the checks, before bind) calls no factory and returns the ctx's error. The
// program's every block passes, so only the ctx can stop it.
func TestCancelledDeployCallsNoFactory(t *testing.T) {
	t.Parallel()
	r := fcNew(t, cep.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := &efCounting{}
	h, err := r.Deploy(ctx, "07", efAnnotated(t), cep.WithConnectors(f))
	if h != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("Deploy with a cancelled ctx: handle %v, %v; want no handle and context.Canceled", h != nil, err)
	}
	if n, m := f.sources.Load(), f.sinks.Load(); n != 0 || m != 0 {
		t.Errorf("the factory built %d sources and %d sinks for a cancelled deploy; want none (ctx before bind)", n, m)
	}
}

// Not built yet is public: example 01 with a timed absence added is refused with errors.ErrUnsupported; example 07 with
// a typo is a refusal of another kind.
func TestOnlyAnUnbuiltFeatureIsErrUnsupported(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	const within = "  within ${kill_window}\n"
	absence := exPlant(t, fcExample(t, "01-agent-kill-switch.cep"), within,
		"    and not AgentActions[action == 'revoke'] for 3 min\n"+within)
	h, err := r.Deploy(ctx, "01 with a timed absence", absence, cep.WithConnectors(&efOpen{}))
	if h != nil || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Deploy(01 with a timed absence): handle %v, %v; want no handle and an error wrapping errors.ErrUnsupported", h != nil, err)
	}
	typo := exPlant(t, fcExample(t, ex07), "from ConsentGrants[", "from ConsentGrant[")
	h, err = r.Deploy(ctx, "07 with a typo", typo)
	if h != nil || err == nil || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Deploy(07 with a typo): handle %v, %v; want a refusal that is not errors.ErrUnsupported", h != nil, err)
	}
}

// efOpen builds an inert source and sink for any type, so 01's annotations never decide its refusal.
type efOpen struct{}

func (efOpen) Source(string, map[string]string) (cepio.Source, error) {
	return fcFuncSource(func(sctx context.Context, _ cepio.Emitter) error { <-sctx.Done(); return nil }), nil
}

func (efOpen) Sink(string, map[string]string) (cepio.Sink, error) {
	return &fcFuncSink{mode: cepio.Append, write: func(context.Context, cepio.OutEvent) error { return nil }}, nil
}
