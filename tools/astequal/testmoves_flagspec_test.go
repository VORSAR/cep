package main

import "testing"

const flagAndOs = "import (\n\t\"flag\"\n\t\"os\"\n)\n"

func TestMoveLeavingAFlagSpecWithAnEffectfulValueBehindIsRefused(t *testing.T) {
	t.Parallel()
	wantStartupRefused(t, builderCase("a mixed flag spec", flagAndOs, "var n, setErr = flag.Int(\"n\", 1, \"usage\"), os.Setenv(\"X\", \"1\")\n",
		[2]string{"setErr", "calls os.Setenv: …"}))
}

func TestMoveLeavingAFlagSpecWithAnEffectFreeValueBehindIsEqual(t *testing.T) {
	t.Parallel()
	wantNoHarnessLine(t, "import \"flag\"\n", "var n, label = flag.Int(\"n\", 1, \"usage\"), \"x\"\n")
}
