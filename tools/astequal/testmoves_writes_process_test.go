package main

import (
	"slices"
	"strings"
	"testing"
)

// processCase is what TestA does beside TestB; how is the way the setting for the whole process is told, "" for none.
type processCase struct{ name, body, how string }

// wantProcessCases checks that each case is refused for the one setting, or not at all.
func wantProcessCases(t *testing.T, cases []processCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := sharedOutcome(t, sharedCase{decls: "const one = 1\n", body: tc.body, reader: "_ = one"})
			o.refused = slices.DeleteFunc(o.refused, func(r string) bool { return !strings.HasPrefix(r, "writes ") })
			if tc.how == "" {
				noOutcome(t, o)
				return
			}
			want := "writes p -> q: example.com/m/p.TestA " + tc.how + " for the tests that run after it in p's test binary; "
			if len(o.differ) > 0 || len(o.refused) != 1 || !strings.HasPrefix(o.refused[0], want) {
				t.Fatalf("differ %q, refused %q; want only %q", o.differ, o.refused, want)
			}
		})
	}
}

// A library's package keeps settings of its own, which a test changes by a function of the package or by its variables.
func TestMoveOfATestSettingALibraryForTheProcessIsRefused(t *testing.T) {
	t.Parallel()
	const keeps, shares = ", which changes what package ", ", which the whole process shares,"
	wantProcessCases(t, []processCase{
		{"the collector", "_ = debug.SetGCPercent(7)", "calls runtime/debug.SetGCPercent" + keeps + "runtime/debug keeps"},
		{"a memory limit", "_ = debug.SetMemoryLimit(1 << 30)", "calls runtime/debug.SetMemoryLimit" + keeps + "runtime/debug keeps"},
		{"the processors", "_ = runtime.GOMAXPROCS(1)",
			"calls runtime.GOMAXPROCS, which changes the number of processors that run Go code"},
		{"the processors, by a variable", "n := 0; _ = runtime.GOMAXPROCS(n)",
			"calls runtime.GOMAXPROCS, which changes the number of processors that run Go code"},
		{"as a value", "set := runtime.GOMAXPROCS; _ = set(1)",
			"calls runtime.GOMAXPROCS, which changes the number of processors that run Go code"},
		{"a flag", "_ = flag.Set(\"test.short\", \"true\")", "calls flag.Set" + keeps + "flag keeps"},
		{"a flag looked up", "_ = flag.Lookup(\"test.short\").Value.Set(\"true\")",
			"calls (flag.Value).Set, which changes the command line's flags"},
		{"the standard logger itself", "log.Default().SetFlags(0)", "calls (*log.Logger).SetFlags, which changes the standard logger"},
		{"the default mux", "http.DefaultServeMux.HandleFunc(\"/x\", http.NotFound)",
			"calls (*net/http.ServeMux).HandleFunc, which changes the default HTTP mux"},
		{"the standard output", "os.Stdout = nil", "writes os.Stdout" + shares},
		{"the standard output, put back", "old := os.Stdout; defer func() { os.Stdout = old }(); os.Stdout = nil",
			"writes os.Stdout" + shares},
		{"a variable's field", "http.DefaultClient.Timeout = 1", "writes net/http.DefaultClient" + shares},
		{"a variable's field, through a local", "c := http.DefaultClient; c.Timeout = 1", "writes through c" + shares},
		{"a variable's address", "p := &os.Stdin; *p = nil", "writes through p" + shares},
		{"the standard output, read", "o := os.Stdout; _, _ = o.WriteString(\"\"); _ = http.DefaultClient.Timeout", ""},
	})
}

// A staying test's setting reaches the moved one where it ran before it, in its source's binary alone.
func TestMoveOfATestBesideOneThatSetsAFlagOfTheCommandLineIsRefused(t *testing.T) {
	t.Parallel()
	o := sharedOutcome(t, sharedCase{decls: "const one = 1\n", body: "_ = one",
		reader: "_ = one; _ = flag.CommandLine.Set(\"test.short\", \"true\")"})
	refusedOnly(t, o, "writes p -> q: example.com/m/p.TestB calls (*flag.FlagSet).Set, which changes the command line's "+
		"flags for the tests that run after it in p's test binary; a moved test, and those beside it, may change it with "+
		"t.Setenv or t.Chdir, which set it back")
}

// A setting whose function gives the one before it is put back by a deferred call of that function, when the test ends
// and before any other test goes on: unless other tests run beside this one, or not all of it waits for the call.
func TestMoveOfATestPuttingASettingBack(t *testing.T) {
	t.Parallel()
	const how = "calls runtime.GOMAXPROCS, which changes the number of processors that run Go code"
	wantProcessCases(t, []processCase{
		{"put back", "defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)); _ = one", ""},
		{"the collector put back", "defer debug.SetGCPercent(debug.SetGCPercent(7)); _ = one", ""},
		{"only read", "_, _ = runtime.GOMAXPROCS(0), debug.SetMemoryLimit(-1)", ""},
		{"a logger of its own", "l := log.New(os.Stderr, \"\", 0); l.SetFlags(1)", ""},
		{"a flag set of its own", "f := flag.NewFlagSet(\"x\", flag.ContinueOnError); _ = f.Int(\"n\", 1, \"\"); _ = f.Set(\"n\", \"2\")", ""},
		{"a finalizer", "p := new(int); runtime.SetFinalizer(p, nil)", ""},
		{"beside parallel tests", "t.Parallel(); defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))", how},
		{"with parallel subtests", "defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)); t.Run(\"x\", func(t *testing.T) { t.Parallel() })", how},
		{"in a goroutine", "go func() { defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)) }()", how},
		{"only if it gets there", "if one == 2 { return }; n := runtime.GOMAXPROCS(1); if n == 2 { return }; defer runtime.GOMAXPROCS(n)", how},
		{"another value", "defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1) + 1)", how},
		{"another function", "defer runtime.GOMAXPROCS(debug.SetMaxThreads(7))", how},
		{"set again", "defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)); defer runtime.GOMAXPROCS(2)", how},
	})
}
