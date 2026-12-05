package main

import (
	"os"
	"testing"
)

// TestDeferredLineMatchesTheGolden pins the deferral line's form, which the test ledger parses: the first move of a
// root test into the scenario package, whose race-repeat item waits for the next commit's row.
func TestDeferredLineMatchesTheGolden(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile("testdata/lines/deferred.txt")
	if err != nil {
		t.Fatal(err)
	}
	const name = "TestTwoInPredicatesAgreeUnderUpserts"
	line := "astequal: " + deferredRepeatLine("go:github.com/vorsar/cep."+name,
		"go:github.com/vorsar/cep/conformance/scenario."+name, repeatItem(20, []string{"nightly"}),
		"conformance/scenario") + "\n"
	if line != string(golden) {
		t.Fatalf("deferral line\n %q\nwant the golden\n %q", line, golden)
	}
}
