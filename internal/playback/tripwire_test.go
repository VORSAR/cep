package playback_test

// The metric tripwire: every metric it tracks has a ceiling in gate/tripwire.json, and a live run of the corpus keeps
// each high-water mark under its blocking ceiling.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// tripwireCeiling is one metric's entry in gate/tripwire.json (ADR-0015 §3.11): a ceiling
// (a number, or "none" with a reason), blocking or advisory, and per-rule overrides.
type tripwireCeiling struct {
	Ceiling  any              `json:"ceiling"`
	Blocking bool             `json:"blocking"`
	Reason   string           `json:"reason"`
	Rules    map[string]int64 `json:"rules"`
}

// TestCorpusHighWaterMarksStayUnderTheirCeilings is the T4 tripwire row: every tracked metric has a
// ceiling, and on a live run of the corpus no high-water mark is over a blocking ceiling; one over an advisory
// ceiling is reported. The ceilings are gate/tripwire.json's; the gate's proofs plant that file in their world.
func TestCorpusHighWaterMarksStayUnderTheirCeilings(t *testing.T) {
	path := filepath.Join("..", "..", "gate", "tripwire.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]tripwireCeiling
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	ceilings := map[string]tripwireCeiling{}
	for _, m := range trackedMetrics {
		c, ok := file[m]
		switch {
		case !ok:
			t.Errorf("no ceiling configured for %s (%s)", m, path)
			continue
		case c.Ceiling == "none" && c.Reason == "":
			t.Errorf("%s: ceiling none needs a reason (%s)", m, path)
			continue
		}
		ceilings[m] = c
	}
	measured := map[string]bool{}
	check := func(metric, name string, v int64) {
		measured[metric] = true
		c, ok := ceilings[metric]
		if !ok || c.Ceiling == "none" {
			return
		}
		limit, isNum := c.Ceiling.(float64)
		if !isNum {
			t.Errorf("%s: ceiling %v is neither a number nor none", metric, c.Ceiling)
			return
		}
		if o, ok := c.Rules[name]; ok {
			limit = float64(o)
		}
		if float64(v) <= limit {
			return
		}
		if c.Blocking {
			t.Errorf("%s/%s = %d, over its blocking ceiling %v", metric, name, v, limit)
		} else {
			t.Logf("advisory: %s/%s = %d, over its ceiling %v", metric, name, v, limit)
		}
	}
	for _, prog := range corpusPrograms(t) {
		for seed := uint64(1); seed <= corpusSeeds; seed++ {
			st, drained := runCorpusLive(t, prog.p, readAllRecords(t, prog.p, prog.log(seed)))
			for ri, rs := range st.Rules[0] {
				check("outbox", prog.p.Rules[ri].Name, rs.OutboxHigh)
			}
			if len(st.SinkHigh) == 0 {
				t.Fatalf("Stats.SinkHigh %v has no app 0", st.SinkHigh)
			}
			b := 0
			for _, s := range prog.p.Streams {
				if s.Derived {
					if b >= len(st.SinkHigh[0]) {
						t.Fatalf("Stats.SinkHigh[0] has %d sinks; derived stream %s has none", len(st.SinkHigh[0]), s.Schema.Stream())
					}
					check("sink-depth", s.Schema.Stream(), int64(st.SinkHigh[0][b]))
					b++
				}
			}
			check("drained_pending", prog.name, drained.Pending)
		}
	}
	for _, m := range trackedMetrics {
		if c, ok := ceilings[m]; ok && c.Ceiling != "none" && !measured[m] {
			t.Errorf("%s: a numeric ceiling and no measurement: the tripwire measures nothing for it (%s)", m, path)
		}
	}
}
