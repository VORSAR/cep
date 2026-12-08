package event_test

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// rfc3339Disagreements documents every class of form on which the strict reference and
// time.Parse(time.RFC3339Nano, s) disagree (the strict reader: checked against time.Parse where both accept, against the
// grammar where they do not). refOnly: the reference accepts and time.Parse refuses; otherwise the reverse.
var rfc3339Disagreements = []struct {
	name    string
	refOnly bool
	match   func(s string) bool
}{
	{"lowercase t or z: RFC 3339 §5.6 allows them, time.Parse refuses them", true,
		func(s string) bool { return len(s) > 10 && (s[10] == 't' || strings.HasSuffix(s, "z")) }},
	{"a leap second :60: RFC 3339 allows it, time.Parse refuses it", true,
		func(s string) bool { return len(s) > 18 && s[17:19] == "60" }},
	{"a comma before the fraction: time.Parse accepts it, RFC 3339 does not", false,
		func(s string) bool { return strings.Contains(s, ",") }},
	{"a one-digit hour: time.Parse's layout accepts it, RFC 3339 does not", false,
		func(s string) bool { return len(s) > 12 && s[12] == ':' }},
	{"an offset hour above 23 or minute above 59: time.Parse accepts it, RFC 3339 does not", false,
		func(s string) bool {
			if len(s) < 6 {
				return false
			}
			o := s[len(s)-6:]
			return (o[0] == '+' || o[0] == '-') && o[3] == ':' && (o[1:3] > "23" || o[4:6] > "59")
		}},
}

// rfc3339Forms is every timestamp text the decoder's tests use, decoded from JSON, plus extra edge forms.
func rfc3339Forms(t *testing.T) []string {
	t.Helper()
	var forms []string
	add := func(lit string) {
		var s string
		if json.Unmarshal([]byte(lit), &s) == nil {
			forms = append(forms, s)
		}
	}
	for _, lit := range tsForms {
		add(lit)
	}
	for _, lit := range validFor[event.TTimestamp] {
		add(lit)
	}
	for _, c := range handCases {
		var m map[string]json.RawMessage
		if json.Unmarshal([]byte(c.in), &m) == nil {
			for _, k := range []string{"ts", "at", "t"} {
				if raw, ok := m[k]; ok {
					add(string(raw))
				}
			}
		}
	}
	s := mustSchema(t, "ts", event.ArrivalTime, req("t", event.TTimestamp))
	g := &payloadGen{r: rand.New(rand.NewPCG(3339, 5)), s: s}
	for range 3000 {
		add(g.value(event.TTimestamp))
	}
	return append(forms, "2026-11-04T10:00:00.5z", "2016-12-31T23:59:60.5+01:00", "2026-11-04T10:00:00+25:00",
		"2026-11-04T10:00:00+00:99", "2026-11-04T10:00:00-24:00", "2026-11-04T1:00:00z", "0000-02-29T00:00:00Z",
		"0000-02-29T00:00:00z", "2026-11-04T10:00:00.Z", "2026-11-04T10:00:00Z ", " 2026-11-04T10:00:00Z")
}

// TestTheTimestampOracleAgreesWithTimeParse checks the oracle's strict reader against time.Parse(time.RFC3339Nano):
// equal milliseconds on every form both accept, and every disagreement in a documented class of
// rfc3339Disagreements, each class seen at least once (so the documentation stays live).
func TestTheTimestampOracleAgreesWithTimeParse(t *testing.T) {
	t.Parallel()
	forms := rfc3339Forms(t)
	seen := make([]int, len(rfc3339Disagreements))
	both := 0
	for _, s := range forms {
		ref, refOK := oracleRFC3339Ms(s)
		tm, err := time.Parse(time.RFC3339Nano, s)
		goOK := err == nil
		switch {
		case refOK && goOK:
			both++
			if ref != tm.UnixMilli() {
				t.Errorf("%q: the reference reads %d ms, time.Parse %d ms", s, ref, tm.UnixMilli())
			}
		case refOK != goOK:
			found := false
			for i, d := range rfc3339Disagreements {
				if d.refOnly == refOK && d.match(s) {
					seen[i]++
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%q: an undocumented disagreement: the reference accepts=%v, time.Parse accepts=%v (%v)", s, refOK, goOK, err)
			}
		}
	}
	for i, d := range rfc3339Disagreements {
		if seen[i] == 0 {
			t.Errorf("the documented disagreement %q never occurred over %d forms", d.name, len(forms))
		}
		t.Logf("%d forms: %s", seen[i], d.name)
	}
	if both < 1000 {
		t.Errorf("only %d of %d forms were accepted by both; want at least 1000", both, len(forms))
	}
}
