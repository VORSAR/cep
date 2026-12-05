package main

import (
	"bytes"
	"testing"
)

func TestCoveredModeIsDispatchedToRunCovered(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := run(t.TempDir(), []string{"-covered", "x.json", "HEAD"}, &stdout, &stderr)
	if want := "astequal: covered is not built\nastequal: refused\n"; code != 2 || stdout.String() != want {
		t.Fatalf("astequal -covered: exit %d, stdout %q, stderr %q; want 2, %q", code, stdout.String(), stderr.String(),
			want)
	}
}
