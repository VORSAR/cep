package playback_test

// NewDriverWithOutputs replays a recording byte for byte.

import (
	"bytes"
	"testing"

	"github.com/vorsar/cep/internal/playback"
)

// TestDriverWithOutputsReplaysByteIdentically: the same log replayed twice through NewDriverWithOutputs gives byte-identical canonical output (example 07, per tenant, with a table record and suppressions).
func TestDriverWithOutputsReplaysByteIdentically(t *testing.T) {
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
