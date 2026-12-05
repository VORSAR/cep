package main

import "testing"

func TestTestObjectPathParses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want testObject
		ok   bool
	}{
		{"cep_test.fcNew", testObject{dir: ".", pkg: "cep_test", name: "fcNew"}, true},
		{"conformance/scenario/scenario_test.fcFuncSink.Write",
			testObject{dir: "conformance/scenario", pkg: "scenario_test", name: "fcFuncSink", member: "Write"}, true},
		{"internal/plan/plan_test.strV", testObject{dir: "internal/plan", pkg: "plan_test", name: "strV"}, true},
		{"x", testObject{}, false},
		{"a/b/", testObject{}, false},
		{"cep_test.T.M.x", testObject{}, false},
		{"cep_test.9x", testObject{}, false},
		{"internal//plan/plan_test.TestX", testObject{}, false},
		{"./cep_test.TestX", testObject{}, false},
	}
	for _, c := range cases {
		got, ok := parseTestObject(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseTestObject(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestTestIDParses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want testID
		ok   bool
	}{
		{"go:github.com/vorsar/cep/internal/plan.TestX",
			testID{lang: "go", pkg: "github.com/vorsar/cep/internal/plan", name: "TestX"}, true},
		{"go:github.com/vorsar/cep.TestRoot", testID{lang: "go", pkg: "github.com/vorsar/cep", name: "TestRoot"}, true},
		{"py:a.B.test_c", testID{lang: "py", pkg: "a.B", name: "test_c"}, true},
		{"TestX", testID{}, false},
		{"go:TestX", testID{}, false},
		{"py:", testID{}, false},
		{"go:github.com/vorsar/cep/internal/plan.", testID{}, false},
	}
	for _, c := range cases {
		got, ok := parseTestID(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseTestID(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

// TestTestIDRefusalHoldsTheCanonicalForm feeds rule 17.1's check every form of a test id: go:<import path>.<Name>
// with the import path the module's or a package's under it, each element a Go import path element, and Name a test
// function; py:<dotted module>.<Class>.<method>, identifiers only. Anything else is refused, naming the id.
func TestTestIDRefusalHoldsTheCanonicalForm(t *testing.T) {
	t.Parallel()
	const cep = "github.com/vorsar/cep"
	noTest := " names no test function"
	noPackage := " names no package of github.com/vorsar/cep"
	noMethod := " names no test method"
	for id, want := range map[string]string{
		"go:" + cep + ".TestRoot":                     "",
		"go:" + cep + "/internal/plan.TestX":          "",
		"go:" + cep + "/gate/proofs/drivers.TestX":    "",
		"go:" + cep + "/a-b/c_d/e.f/g~h/i+j/.k.TestX": "",
		"go:" + cep + "/internal/plan.TestX y":        noTest,
		"go:" + cep + "/internal/plan.TestX(y)":       noTest,
		"go:" + cep + "/internal/plan.TestX/y":        noTest,
		"go:" + cep + "/internal/plan.TestX-y":        noTest,
		"go:" + cep + "/internal/plan.TestX ":         noTest,
		"go:internal/plan.TestX":                      noPackage,
		"go:example.com/x.TestX":                      noPackage,
		"go:" + cep + "x/plan.TestX":                  noPackage,
		"go:" + cep + "/.TestX":                       noPackage,
		"go:" + cep + "//plan.TestX":                  noPackage,
		"go:" + cep + "/./plan.TestX":                 noPackage,
		"go:" + cep + "/../plan.TestX":                noPackage,
		"go:" + cep + "/plan./x.TestX":                noPackage,
		"go:" + cep + "/my plan.TestX":                noPackage,
		"go:" + cep + "/internal/plan(x).TestX":       noPackage,
		"go: " + cep + "/internal/plan.TestX":         noPackage,
		"py:a.B.test_c":                               "",
		"py:gate.bench.tests.test_x.T.test_y":         "",
		"py:a.test_c":                                 noMethod,
		"py:test_c":                                   noMethod,
		"py:a.B.test c":                               noMethod,
		"py:a.B.test_c()":                             noMethod,
		"py:a .B.test_c":                              noMethod,
		"py:a.B.test_c ":                              noMethod,
		"py:a..B.test_c":                              noMethod,
	} {
		if want != "" {
			want = id + want
		}
		if got := testIDRefusal(id); got != want {
			t.Errorf("testIDRefusal(%q) = %q; want %q", id, got, want)
		}
	}
}

func TestPyModuleFormIsTellable(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{
		"gate.runner.tests.test_x": true,
		"a.b":                      true,
		".":                        false,
		"conformance":              false,
		"conformance/scenario":     false,
		"gate/proofs":              false,
		"a.":                       false,
		".a":                       false,
		"a..b":                     false,
		"9a.b":                     false,
	} {
		if got := isPyModule(in); got != want {
			t.Errorf("isPyModule(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestPyTestModuleIsTellable(t *testing.T) {
	t.Parallel()
	// Rule 16.7: a test module's last element starts test_; a planted driver's support module is not one.
	for in, want := range map[string]bool{
		"gate.runner.tests.test_deps":          true,
		"test_x.test_y":                        true,
		"gate.proofs.drivers.test_api_planted": true,
		"gate.proofs.drivers.helpers":          false,
		"gate.proofs.drivers.support":          false,
		"gate.runner.tests.support_rows":       false,
		"gate.runner.tests.tests_x":            false,
		"gate.runner.tests.test":               false,
		"gate.proofs.drivers":                  false,
		"gate.proofs.driversx.y":               false,
		"test_x.support":                       false,
	} {
		if got := isPyTestModule(in); got != want {
			t.Errorf("isPyTestModule(%q) = %v, want %v", in, got, want)
		}
	}
}
