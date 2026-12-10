package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// scenarioRule opens every fault scenarioRuleFaults reports.
const scenarioRule = "conformance/scenario may import public packages only (ARCHITECTURE §3, ADR-0001); "

// scenarioRuleFaults lists each way r's entries for conformance/scenario differ from ARCHITECTURE §3's rule for it: an
// imports entry naming public packages only (the facade "", rule, io and io/*); no test_imports, external, fences or
// test_fences entry; and a test_external entry of goleak alone. archcheck finds a package's entry by its exact
// directory, so these are the only entries that can apply to it. No fault means the rules are the rule.
func scenarioRuleFaults(r *Rules) []string {
	const pkg = "conformance/scenario"
	public := []string{"", "rule", "io", "io/*"}
	testExternal := []string{"go.uber.org/goleak"}
	var faults []string
	fault := func(format string, args ...any) {
		faults = append(faults, scenarioRule+fmt.Sprintf(format, args...))
	}
	imports, ok := r.Imports[pkg]
	if !ok {
		fault("%s has no imports entry for it", RulesPath)
	}
	for _, target := range imports {
		if !slices.Contains(public, target) {
			fault("%s is not public", displayName(target))
		}
	}
	if list, ok := r.TestImports[pkg]; ok {
		fault("it has a test_imports entry %q", list)
	}
	if list, ok := r.External[pkg]; ok {
		fault("it has an external entry %q", list)
	}
	if fences, ok := r.Fences[pkg]; ok {
		fault("it has a fences entry %q", fences)
	}
	if fences, ok := r.TestFences[pkg]; ok {
		fault("it has a test_fences entry %q", fences)
	}
	switch list, ok := r.TestExternal[pkg]; {
	case !ok:
		fault("%s has no test_external entry for it, want %q", RulesPath, testExternal)
	case !slices.Equal(list, testExternal):
		fault("its test_external entry is %q, want %q", list, testExternal)
	}
	return faults
}

// TestScenarioRuleImportsOnlyPublicPackages pins the committed rules for conformance/scenario, and shows that the
// check names each way the entry could widen.
func TestScenarioRuleImportsOnlyPublicPackages(t *testing.T) {
	t.Parallel()
	t.Run("the committed entry has no fault", func(t *testing.T) {
		t.Parallel()
		if faults := scenarioRuleFaults(testRules(t)); len(faults) != 0 {
			t.Fatalf("%s:\n%s", RulesPath, strings.Join(faults, "\n"))
		}
	})
	t.Run("a widened entry is named", func(t *testing.T) {
		t.Parallel()
		r := testRules(t) // a read of its own: widening it changes no other test's rules
		r.Imports["conformance/scenario"] = append(slices.Clone(r.Imports["conformance/scenario"]), "internal/playback")
		want := []string{scenarioRule + "internal/playback is not public"}
		if got := scenarioRuleFaults(r); !slices.Equal(got, want) {
			t.Fatalf("faults %q, want %q", got, want)
		}
	})
	widenings := []struct {
		name  string
		edit  func(r *Rules)
		fault string
	}{
		{"no imports entry", func(r *Rules) { delete(r.Imports, "conformance/scenario") },
			"tools/importcheck/rules.json has no imports entry for it"},
		{"a test_imports entry", func(r *Rules) { r.TestImports["conformance/scenario"] = []string{"internal/runtime"} },
			`it has a test_imports entry ["internal/runtime"]`},
		{"an external entry", func(r *Rules) { r.External["conformance/scenario"] = []string{"go.uber.org/goleak"} },
			`it has an external entry ["go.uber.org/goleak"]`},
		{"a fences entry", func(r *Rules) { r.Fences["conformance/scenario"] = map[string][]string{"": {"Deploy"}} },
			`it has a fences entry map["":["Deploy"]]`},
		{"a test_fences entry", func(r *Rules) {
			r.TestFences["conformance/scenario"] = map[string][]string{"io": {"Sink"}}
		}, `it has a test_fences entry map["io":["Sink"]]`},
		{"no test_external entry", func(r *Rules) { delete(r.TestExternal, "conformance/scenario") },
			`tools/importcheck/rules.json has no test_external entry for it, want ["go.uber.org/goleak"]`},
		{"a test_external entry with more", func(r *Rules) {
			r.TestExternal["conformance/scenario"] = []string{"go.uber.org/goleak", "golang.org/x/text/"}
		}, `its test_external entry is ["go.uber.org/goleak" "golang.org/x/text/"], want ["go.uber.org/goleak"]`},
	}
	for _, w := range widenings {
		t.Run(w.name+" is named", func(t *testing.T) {
			t.Parallel()
			r := testRules(t)
			w.edit(r)
			want := []string{scenarioRule + w.fault}
			if got := scenarioRuleFaults(r); !slices.Equal(got, want) {
				t.Fatalf("faults %q, want %q", got, want)
			}
		})
	}
}

// scenarioFile runs every check, under the committed rules, over one file at path whose source is the package clause
// and a blank import of each path.
func scenarioFile(t *testing.T, path, pkg string, imports ...string) []string {
	t.Helper()
	var src strings.Builder
	src.WriteString("package " + pkg + "\n")
	for _, p := range imports {
		src.WriteString("import _ \"" + p + "\"\n")
	}
	return checkWithLists(t, testLists(t), path, map[string]string{path: src.String()})
}

// A scenario reaches the engine through the facade only: its tests may not import the runtime.
func TestScenarioTestImportingInternalRuntimeIsRed(t *testing.T) {
	t.Parallel()
	got := scenarioFile(t, "conformance/scenario/x_test.go", "scenario_test", modulePrefix+"internal/runtime")
	wantOne(t, got, "imports: conformance/scenario may not import internal/runtime")
}

// conformance keeps its own rule: its tests may not import playback either.
func TestConformanceTestImportingPlaybackIsRed(t *testing.T) {
	t.Parallel()
	got := scenarioFile(t, "conformance/x_test.go", "conformance_test", modulePrefix+"internal/playback")
	wantOne(t, got, "imports: conformance may not import internal/playback")
}

// A scenario test deploys through cep, drives through a connector and checks for leaked goroutines with goleak.
func TestScenarioTestImportingTheFacadeAndInmemoryIsGreen(t *testing.T) {
	t.Parallel()
	wantNone(t, scenarioFile(t, "conformance/scenario/x_test.go", "scenario_test", strings.TrimSuffix(modulePrefix, "/"),
		modulePrefix+"io/inmemory", "go.uber.org/goleak"))
}

// goleak is a test-only import: a production file of the package may not import it.
func TestScenarioProductionFileImportingGoleakIsRed(t *testing.T) {
	t.Parallel()
	got := scenarioFile(t, "conformance/scenario/x.go", "scenario", "go.uber.org/goleak")
	wantOne(t, got, "imports: conformance/scenario may not import the third-party package go.uber.org/goleak")
}
