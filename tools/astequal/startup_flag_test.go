package main

import "testing"

// Run with go test, the case passes before the move and, moved, TestA misses the environment variable the flag's
// default, left behind, sets at start-up.
func TestMoveLeavingAFlagWhoseArgumentHasAnEffectBehindIsRefused(t *testing.T) {
	t.Parallel()
	wantStartupRefused(t, builderCase("a flag's argument", "import (\n\t\"flag\"\n\t\"os\"\n)\n",
		"var builder = flag.Bool(\"cepz\", os.Setenv(\"CEP_Z\", \"1\") == nil, \"usage\")\n", builderEffect("calls os.Setenv: …")))
}

func TestMoveLeavingAFlagWithConstantArgumentsBehindIsEqual(t *testing.T) {
	t.Parallel()
	wantNoHarnessLine(t, "import \"flag\"\n", "var builder = flag.Bool(\"cepz\", false, \"usage\")\n")
}
