package playback_test

// The determinism golden: the corpus replayed gives the committed golden byte for byte, on every OS the gate runs it.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
)

// TestDeterminismGolden is the T4 determinism row: the corpus replayed through NewDriverWithOutputs gives, byte for
// byte, the committed golden — on Linux in CI and on macOS. The -update flag rewrites the golden; plantNondeterminism,
// set true, plants a nondeterminism in this path — 64 keys in map iteration order — for the gate's proof.
func TestDeterminismGolden(t *testing.T) {
	var b strings.Builder
	for _, prog := range corpusPrograms(t) {
		for seed := uint64(1); seed <= corpusSeeds; seed++ {
			var lines []string
			d, err := playback.NewDriverWithOutputs(prog.p, func(e event.Event) {
				line, err := playback.AppendEvent(nil, prog.p.Streams[e.StreamID].Schema, e)
				if err != nil {
					t.Fatalf("%s seed %d: %v", prog.name, seed, err)
				}
				lines = append(lines, string(line))
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, rec := range readAllRecords(t, prog.p, prog.log(seed)) {
				d.Step(rec)
			}
			d.End()
			for _, l := range lines {
				fmt.Fprintf(&b, "%s %d %s\n", prog.name, seed, l)
			}
		}
	}
	if plantNondeterminism {
		keys := map[string]bool{}
		for i := range 64 {
			keys[fmt.Sprintf("k%02d", i)] = true
		}
		for k := range keys {
			fmt.Fprintf(&b, "plant %s\n", k)
		}
	}
	golden := filepath.Join("testdata", "determinism.golden")
	if *updateDeterminismGolden {
		if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (-args -update writes it)", err)
	}
	if got := b.String(); got != string(want) {
		g, w := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := range min(len(g), len(w)) {
			if g[i] != w[i] {
				t.Fatalf("the replayed corpus differs from %s at line %d:\n got  %s\n want %s", golden, i+1, g[i], w[i])
			}
		}
		t.Fatalf("the replayed corpus has %d lines, %s %d", len(g), golden, len(w))
	}
}
