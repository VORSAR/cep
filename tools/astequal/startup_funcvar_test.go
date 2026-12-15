package main

import "testing"

// hookVar is a package-level function variable of p's test files initialised with a literal that has no effect.
const hookVar = "var hook = func() int { return 0 }\n\n"

// Run with go test, the reassigned case passes before the move and, moved, TestA misses the environment variable
// the builder left behind sets through the closure installed stores in hook.
func TestMoveLeavingABuilderThatCallsAChangedFunctionVariableBehindIsRefused(t *testing.T) {
	t.Parallel()
	called := builderEffect("calls the function value example.com/m/p_test.hook")
	var cases []startupCase
	for _, c := range []struct {
		name, imports, body string
		effects             [][2]string
	}{
		{"reassigned by another initialiser", "import \"os\"\n", "var installed = setHook()\n\nfunc setHook() int {\n" +
			"\thook = func() int { _ = os.Setenv(\"CEP_X\", \"1\"); return 1 }\n\treturn 0\n}\n\n",
			[][2]string{{"installed", "calls example.com/m/p_test.setHook: writes example.com/m/p_test.hook"}, called}},
		{"its address taken", "", "var hookAt = &hook\n\n", [][2]string{called}},
	} {
		cases = append(cases, builderCase(c.name, c.imports, hookVar+c.body+"var builder = hook()\n", c.effects...))
	}
	wantStartupRefused(t, cases...)
}

func TestMoveLeavingABuilderThatCallsAnUnchangedFunctionVariableBehindIsEqual(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, body string }{
		{"never used else", ""},
		{"copied", "var alias = hook\n\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantNoHarnessLine(t, "", hookVar+c.body+"var builder = hook()\n")
		})
	}
}
