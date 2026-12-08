package playback_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/vorsar/cep/internal/playback"
)

// TestOnArrivalPurgesOnItsStreamsAdmission: a plain rule forgets a key on its own stream's
// admission watermark, never on the floors the virtual clock or idleness raise, so a purge never re-opens a
// suppression. The scenario (10:00 is 0): T@10:00, then S{a}@08:30 → alert; S{a}@08:32 → suppressed (inside 5 min).
// On the rule clock (the virtual floor, 09:00 here) the key would be purged at once and 08:32 would alert again. Then
// T@10:20 and S{a}@08:33 → still suppressed; S{a}@10:00 → alert (S's admission 09:00 is past 08:33 + 10 min: purged,
// and 10:00 is past the interval anyway). Exactly the written rule's alerts: 08:30 and 10:00.
func TestOnArrivalPurgesOnItsStreamsAdmission(t *testing.T) {
	t.Parallel()
	p := pbBuild(t, "qa-d1.cep", laggingStreamSrc)
	log := ldLog(
		laggingStreamLine("T", 0, "x"),
		laggingStreamLine("S", -90*ldMin, "a"),
		laggingStreamLine("S", -88*ldMin, "a"),
		laggingStreamLine("T", 20*ldMin, "x"),
		laggingStreamLine("S", -87*ldMin, "a"),
		laggingStreamLine("S", 0, "a"),
	)
	outs, _ := pbReplay(t, p, log)
	var got []string
	for _, o := range outs {
		got = append(got, ldRFC(o.Ev.Ts))
	}
	want := []string{ldRFC(ldT0 - 90*ldMin), ldRFC(ldT0)}
	if !slices.Equal(got, want) {
		t.Errorf("alerts %v, want %v (one per 5 min per key, by the written rule)", got, want)
	}
}

// TestPlanDriverReplaysByteIdentically: the same log replayed twice through NewDriverWithOutputs gives byte-identical canonical output (example 07, per tenant, with a table record and suppressions).
func TestPlanDriverReplaysByteIdentically(t *testing.T) {
	t.Parallel()
	p := pbBuild(t, "07", pbExample(t, "07-consent-gate.cep"))
	put := `{"table":"RegisteredApps","op":"put","row":{"appId":"crm"}}`
	log := ldLog(put,
		pbGrant(0, "t1", "rogue", ""), pbGrant(ldMin, "t2", "", ""), pbGrant(2*ldMin, "t1", "crm", ""),
		pbGrant(3*ldMin, "t1", "x", ""), pbGrant(6*ldMin, "t2", "y", ""), pbGrant(30*ldMin, "t1", "z", ""))
	encode := func() []byte {
		outs, _ := pbReplay(t, p, log)
		var b []byte
		for _, o := range outs {
			var err error
			if b, err = playback.AppendEvent(b, p.Streams[o.Ev.StreamID].Schema, o.Ev); err != nil {
				t.Fatalf("AppendEvent: %v", err)
			}
			b = append(b, '\n')
		}
		return b
	}
	first, second := encode(), encode()
	if len(first) == 0 || !bytes.Equal(first, second) {
		t.Errorf("two replays differ or are empty:\n%s\n---\n%s", first, second)
	}
}
