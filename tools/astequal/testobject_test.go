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
