package playback_test

// The corpus the gate's tripwire and two-OS determinism rows run:
// examples 07, 09 and 10 and the equivalence test's app, each fed seeded recordings — seeds 1 to 20 — written by
// generateRecording (the examples) or eqGenerate (the equivalence app).

import (
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
)

// corpusProgram is one corpus program: its plan and its seeded recordings.
type corpusProgram struct {
	name string
	p    *plan.App
	log  func(seed uint64) string
}

const corpusSeeds = 20

// corpusPrograms is the corpus, in a fixed order.
func corpusPrograms(t testing.TB) []corpusProgram {
	t.Helper()
	var out []corpusProgram
	for _, name := range []string{"07-consent-gate", "09-params-and-quoting", "10-grouped-keys"} {
		src, err := os.ReadFile(filepath.Join("..", "..", "docs", "language", "examples", name+".cep"))
		if err != nil {
			t.Fatal(err)
		}
		p := buildProgram(t, name+".cep", string(src))
		out = append(out, corpusProgram{name: name, p: p, log: func(seed uint64) string { return generateRecording(p, seed) }})
	}
	return append(out, corpusProgram{name: "qa-eq", p: eqPlan(t, false), log: eqGenerate})
}

// corpusStrings is the string pool: values the corpus programs' filters test for, and one with a zero-width space.
var corpusStrings = []string{"a", "b", "t1", "t2", "alice", "bob", "prod", "staging", "admin", "read", "crm", "rogue", "x\u200by"}

// generateRecording writes a recording for p: a header at 10:00, 40 records — events on p's source streams (arrival stamps
// that never go back; event times up to 30 s behind, some stream-late; an optional attribute sometimes absent),
// puts and deletes on p's tables, ticks — then a stop.
func generateRecording(p *plan.App, seed uint64) string {
	rng := rand.New(rand.NewPCG(seed, 0xc0ffee))
	var sources []int
	for i, s := range p.Streams {
		if !s.Derived {
			sources = append(sources, i)
		}
	}
	lines := []string{fmt.Sprintf(`{"recording":{"start":%q}}`, rfc3339Millis(ldT0))}
	wall := ldT0
	for range 40 {
		wall += rng.Int64N(10 * rtSec)
		switch r := rng.IntN(100); {
		case r < 80 || len(p.Tables) == 0 && r < 95:
			sid := sources[rng.IntN(len(sources))]
			s := p.Streams[sid].Schema
			var attrs []string
			for i := range s.NumAttrs() {
				a := s.Attr(i)
				if a.Name == event.InvisiblesAttr || (a.Optional && rng.IntN(8) == 0) {
					continue
				}
				var v string
				switch a.Type {
				case event.TString:
					v = fmt.Sprintf("%q", corpusStrings[rng.IntN(len(corpusStrings))])
				case event.TInt:
					v = fmt.Sprint(rng.IntN(10))
				case event.TFloat:
					v = fmt.Sprintf("%.2f", rng.Float64())
				case event.TBool:
					v = fmt.Sprint(rng.IntN(2) == 0)
				case event.TTimestamp:
					at := wall
					if i == s.TimeAttr() {
						at -= rng.Int64N(30 * rtSec)
					}
					v = fmt.Sprintf("%q", rfc3339Millis(at))
				default:
					panic(fmt.Sprintf("generateRecording: attribute type %v", a.Type)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
				}
				attrs = append(attrs, fmt.Sprintf("%q:%s", a.Name, v))
			}
			rec := fmt.Sprintf(`{"stream":%q,"attrs":{%s}`, s.Stream(), strings.Join(attrs, ","))
			if s.TimeAttr() == event.ArrivalTime {
				rec += fmt.Sprintf(`,"ts":%q}`, rfc3339Millis(wall))
			} else {
				rec += fmt.Sprintf(`,"arrival":%q}`, rfc3339Millis(wall))
			}
			lines = append(lines, rec)
		case r < 95:
			tb := p.Tables[rng.IntN(len(p.Tables))]
			op := "put"
			if rng.IntN(3) == 0 {
				op = "delete"
			}
			lines = append(lines, fmt.Sprintf(`{"table":%q,"op":%q,"row":{%q:%q}}`, tb.Name, op, tb.Key[0], corpusStrings[rng.IntN(len(corpusStrings))]))
		default:
			lines = append(lines, fmt.Sprintf(`{"tick":%q}`, rfc3339Millis(wall)))
		}
	}
	return ldLog(append(lines, `{"stop":true}`)...)
}

// runCorpusLive runs recs live on two shards with a sink on every derived stream: the counters and the drain's result.
func runCorpusLive(t testing.TB, p *plan.App, recs []playback.Record) (runtime.Stats, runtime.DrainResult) {
	t.Helper()
	var mu sync.Mutex
	var stamps []int64
	for _, rec := range recs {
		switch rec.Kind {
		case playback.RecHeader:
			stamps = append(stamps, rec.Time)
		case playback.RecEvent:
			stamps = append(stamps, rec.Arrival)
		}
	}
	now := func() int64 {
		mu.Lock()
		defer mu.Unlock()
		if len(stamps) == 0 {
			return ldT0
		}
		v := stamps[0]
		stamps = stamps[1:]
		return v
	}
	var sinks []runtime.SinkBinding
	for i, s := range p.Streams {
		if s.Derived {
			sinks = append(sinks, runtime.SinkBinding{Stream: i, Sink: func(event.Event) error { return nil }})
		}
	}
	r, err := runtime.Start(runtime.Config{Shards: 2, Now: now}, []runtime.App{runtime.FromPlan(p, freshTables(t, p), sinks)})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	defer func() {
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	var drained runtime.DrainResult
	for _, rec := range recs {
		switch rec.Kind {
		case playback.RecEvent:
			err = r.Send(ctx, 0, rec.Event)
		case playback.RecTable:
			op := runtime.TablePut
			if rec.Op == playback.OpDelete {
				op = runtime.TableDelete
			}
			err = r.TableWrite(ctx, 0, rec.Table, op, [][]event.Value{rec.Row})
		case playback.RecTick:
			err = r.Tick(ctx, rec.Time)
		case playback.RecStop:
			drained, err = r.Drain(ctx, 0)
		}
		if err != nil {
			t.Fatalf("line %d: %v", rec.Line, err)
		}
	}
	st, err := r.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return st, drained
}

// trackedMetrics are the metrics the tripwire tracks; each MUST have an entry (zero-config-is-failure).
var trackedMetrics = []string{"outbox", "sink-depth", "drained_pending", "partial-count"}

// updateDeterminismGolden rewrites the determinism golden: go test ./internal/playback -run TestDeterminismGolden -args -update.
var updateDeterminismGolden = flag.Bool("update", false, "rewrite testdata/determinism.golden from the corpus")

// plantNondeterminism is the determinism proofs' anchor: their drivers rewrite this exact line to true in their world
// (gate/proofs/drivers/test_tripwire_planted.py, test_determinism_macos_planted.py).
const plantNondeterminism = false
