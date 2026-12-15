package main

import (
	"strings"
	"testing"
)

// The normal mode runs the startup-effects rule over the whole tree at root, not only the listed files: a planted
// init function in an unlisted test file is a finding, after the listed files' findings, and a clean tree adds none.
func TestArchcheckStartupEffectsRule(t *testing.T) {
	t.Parallel()
	const listed = "internal/model/x.go"
	gomod := "module github.com/vorsar/cep\n\ngo 1.27\n"
	t.Run("a planted init function is red", func(t *testing.T) {
		t.Parallel()
		root := cliRoot(t, nil, nil, nil, map[string]string{"go.mod": gomod, listed: "package model\n",
			"internal/event/e_test.go": "package event\n\nfunc init() {}\n"})
		code, out := runCLI(t, root, false, listed)
		want := "failed: internal/event/e_test.go:3: startup-effects: init function; cep's Go code has no init " +
			"functions\nGATE_COVERED 1\n"
		if code != 1 || !strings.HasSuffix(out, want) {
			t.Fatalf("cli: exit %d, output %q; want exit 1 ending %q", code, out, want)
		}
	})
	t.Run("a variable with a start-up effect is red", func(t *testing.T) {
		t.Parallel()
		root := cliRoot(t, nil, nil, nil, map[string]string{"go.mod": gomod, listed: "package model\n",
			"internal/event/e.go": "package event\n\nvar n = 1\n\nvar m = func() int { n = 2; return n }()\n"})
		code, out := runCLI(t, root, false, listed)
		want := "failed: internal/event/e.go:5: startup-effects: m has a start-up effect: writes " +
			"github.com/vorsar/cep/internal/event.n\nGATE_COVERED 1\n"
		if code != 1 || !strings.HasSuffix(out, want) {
			t.Fatalf("cli: exit %d, output %q; want exit 1 ending %q", code, out, want)
		}
	})
	t.Run("a clean tree stays green", func(t *testing.T) {
		t.Parallel()
		root := cliRoot(t, nil, nil, nil, map[string]string{"go.mod": gomod, listed: "package model\n",
			"internal/event/e.go": "package event\n\nvar n = []int{1}\n\nvar m = len(n)\n"})
		if code, out := runCLI(t, root, false, listed); code != 0 || out != "GATE_COVERED 1\n" {
			t.Fatalf("cli: exit %d, output %q; want exit 0 and GATE_COVERED 1 alone", code, out)
		}
	})
}
