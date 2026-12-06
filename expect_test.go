package cep_test

// Deploy's expect stage through the facade: the sandbox the expect blocks run in touches nothing live.

import (
	"bytes"
	"context"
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
