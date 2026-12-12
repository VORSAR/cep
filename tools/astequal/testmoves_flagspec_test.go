package main

import (
	"slices"
	"strings"
	"testing"
)

const flagAndOs = "import (\n\t\"flag\"\n\t\"os\"\n)\n"

func TestMoveLeavingAFlagSpecWithAnEffectfulValueBehindDiffers(t *testing.T) {
	t.Parallel()
	lines := stayingBuilderLines(t, flagAndOs, "var n, setErr = flag.Int(\"n\", 1, \"usage\"), os.Setenv(\"X\", \"1\")\n")
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasSuffix(l, "; its start-up calls os.Setenv") }) {
		t.Errorf("lines %q, want one naming the start-up's os.Setenv", lines)
	}
}

func TestMoveLeavingAFlagSpecWithAnEffectFreeValueBehindIsEqual(t *testing.T) {
	t.Parallel()
	wantNoHarnessLine(t, "import \"flag\"\n", "var n, label = flag.Int(\"n\", 1, \"usage\"), \"x\"\n")
}
