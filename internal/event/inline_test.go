package event_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestHotPathHelpersInline pins the compiler's choice to inline the scanner's and the encoder's hot-path helpers: the
// hot path's speed rests on it, and a toolchain whose inliner budget differs could stop inlining one with every other
// test green. It asks the go command on PATH (the pinned one under the gate) for its inlining decisions on this
// package's own files.
func TestHotPathHelpersInline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "build", "-gcflags=-m", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build -gcflags=-m .: %v\n%s", err, out)
	}
	for _, want := range []struct{ file, name string }{
		{"scanner.go", "isHex4"},
		{"object.go", "skipSpace"},
		{"encode.go", "appendObject"},
	} {
		found, said := false, ""
		for line := range strings.Lines(string(out)) {
			line = strings.TrimSuffix(line, "\n")
			path, _, _ := strings.Cut(line, ":")
			if (path != want.file && !strings.HasSuffix(path, "/"+want.file)) || !strings.Contains(line, want.name) {
				continue
			}
			said += line + "\n"
			found = found || strings.HasSuffix(line, ": can inline "+want.name)
		}
		if !found {
			t.Errorf("%s: %s is not inlined; the compiler's lines naming it:\n%s", want.file, want.name, said)
		}
	}
}
