package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"slices"
	"strings"
)

// processSetters are functions outside the module that change what every test of the process sees, each with what it
// changes; so is each whose name says that it sets something for its package (setsPackage). A test that calls one
// leaves it changed: t.Setenv and t.Chdir set it back when their test ends.
var processSetters = map[string]string{
	"log.SetFlags": "the standard logger", "log.SetOutput": "the standard logger", "log.SetPrefix": "the standard logger",
	"log/slog.SetDefault": "the default logger", "log/slog.SetLogLoggerLevel": "the standard logger",
	"net/http.Handle": "the default HTTP mux", "net/http.HandleFunc": "the default HTTP mux",
	"os.Chdir": "the working directory", "(*os.File).Chdir": "the working directory",
	"os.Clearenv": "the environment", "os.Setenv": "the environment", "os.Unsetenv": "the environment",
	"os/signal.Ignore": "the signals", "os/signal.Notify": "the signals", "os/signal.Reset": "the signals",
	"runtime.GOMAXPROCS": "the number of processors that run Go code",
	"syscall.Chdir":      "the working directory", "syscall.Fchdir": "the working directory",
	"syscall.Clearenv": "the environment", "syscall.Setenv": "the environment", "syscall.Unsetenv": "the environment",
	"syscall.Umask": "the file mode mask",
}

// setterPrefixes start the names of functions that set something for their package, as they have no receiver to set it
// for.
var setterPrefixes = []string{"Register", "Seed", "Set", "Unset"}

// sharedSetters are methods that change what the process shares when the named function or variable, which gives that,
// gave their receiver: on a value of the test's own they do not.
var sharedSetters = map[string][2]string{
	"(*flag.FlagSet).Set":             {"flag.CommandLine", "the command line's flags"},
	"(*log.Logger).SetFlags":          {"log.Default", "the standard logger"},
	"(*log.Logger).SetOutput":         {"log.Default", "the standard logger"},
	"(*log.Logger).SetPrefix":         {"log.Default", "the standard logger"},
	"(*net/http.ServeMux).Handle":     {"net/http.DefaultServeMux", "the default HTTP mux"},
	"(*net/http.ServeMux).HandleFunc": {"net/http.DefaultServeMux", "the default HTTP mux"},
	"(flag.Value).Set":                {"flag.Lookup", "the command line's flags"},
}

// backSetters are the setters that give the setting before the one they are given, each with the least value they set:
// a smaller one only asks.
var backSetters = map[string]int64{
	"runtime.GOMAXPROCS": 1, "runtime.SetMutexProfileFraction": 0, "runtime/debug.SetGCPercent": -1 << 63,
	"runtime/debug.SetMaxStack": -1 << 63, "runtime/debug.SetMaxThreads": -1 << 63, "runtime/debug.SetMemoryLimit": 0,
}

// setting is a use of a function that sets something for the whole process.
type setting struct {
	how    string
	isBack bool   // a deferred call at the end of the test puts back what it sets, when no other test runs beside it
	by     string // the function or variable that gives what the process shares, which the code must name too
}

// setsPackage is what the function fn, declared outside the module, sets for the whole process; "" for nothing.
func setsPackage(fn *types.Func) string {
	if what := processSetters[fn.FullName()]; what != "" {
		return what
	}
	isSetter := slices.ContainsFunc(setterPrefixes, func(p string) bool { return strings.HasPrefix(fn.Name(), p) })
	if fn.Signature().Recv() != nil || !isSetter || fn.FullName() == "runtime.SetFinalizer" {
		return ""
	}
	return "what package " + fn.Pkg().Path() + " keeps"
}

// sets records what rc's use x of the function fn, declared outside the module, sets for the whole process.
func (r *runReader) sets(rc *runCode, x *ast.Ident, fn *types.Func) {
	name := fn.FullName()
	calls := "calls " + name + ", which changes "
	if shared, isShared := sharedSetters[name]; isShared {
		rc.settings = append(rc.settings, setting{how: calls + shared[1], by: shared[0]})
	} else if what := setsPackage(fn); what != "" && !rc.onlyAsks(x, name) {
		rc.settings = append(rc.settings, setting{how: calls + what, isBack: rc.isBack(x, name)})
	}
}

// callNaming is the call of the function that x names, as fn or as pkg.fn; nil for another use of it.
func (rc *runCode) callNaming(x *ast.Ident) *ast.CallExpr {
	var fun ast.Expr = x
	if sel, isSel := rc.parents[x].(*ast.SelectorExpr); isSel {
		fun = sel
	}
	call, isCall := rc.parents[fun].(*ast.CallExpr)
	if !isCall || call.Fun != fun {
		return nil
	}
	return call
}

// onlyAsks reports that rc's use x of the function name gives it a constant that sets nothing (backSetters).
func (rc *runCode) onlyAsks(x *ast.Ident, name string) bool {
	least, gives := backSetters[name]
	call := rc.callNaming(x)
	if !gives || call == nil {
		return false
	}
	value := rc.info.Types[call.Args[0]].Value
	if value == nil {
		return false
	}
	n, exact := constant.Int64Val(constant.ToInt(value))
	return exact && n < least
}

// isBack reports that rc's use x of the function name is one of the two of defer fn(fn(v)), a statement of the test's
// own body: the outer call gets what the inner one found set, and runs when the test ends, however it does.
func (rc *runCode) isBack(x *ast.Ident, name string) bool {
	if _, gives := backSetters[name]; !gives || !rc.isTest || !isRunTestName(rc.obj.Name()) {
		return false
	}
	call := rc.callNaming(x)
	if outer, isInner := rc.parents[call].(*ast.CallExpr); isInner {
		call = outer
	}
	deferred, isDeferred := rc.parents[call].(*ast.DeferStmt)
	if !isDeferred || rc.parents[deferred] != rc.body {
		return false
	}
	inner, isCall := ast.Unparen(call.Args[0]).(*ast.CallExpr)
	return isCall && callee(rc.info, inner) == callee(rc.info, call)
}

// processRefusals refuse each test that sets something for the whole process (setting) and shares dir's test binary
// with a moved one: the moved test itself, when the binary holds others, and each that is not moved, which may run
// before it.
func (w *runWrites) processRefusals(at, dir string, moved []string) []string {
	if len(moved) == 0 || len(w.r.tests[dir]) < 2 {
		return nil
	}
	var refused []string
	for _, test := range w.r.tests[dir] {
		if how := w.setsProcess(test); how != "" {
			refused = append(refused, fmt.Sprintf("%s%s %s for the tests that run after it in %s's test binary; a moved "+
				"test, and those beside it, may change it with t.Setenv or t.Chdir, which set it back", at, test, how, dir))
		}
	}
	return refused
}

// setsProcess is the first way in order the test's code sets something for the whole process: by a function, or by an
// assignment of a variable outside the module or of memory that one refers to; "" for none.
func (w *runWrites) setsProcess(test string) string {
	code := w.codeOf(test)
	how := ""
	for _, rc := range code.code {
		for _, s := range rc.settings {
			if s.isBack && !code.usesOutside("(*testing.T).Parallel") || s.by != "" && !code.usesOutside(s.by) {
				continue
			}
			how = first(how, told(rc, s.how))
		}
	}
	for v := range code.behind {
		if w.r.varTypes[v] != nil {
			continue
		}
		if set := code.follow(v).writing(v); set != "" {
			how = first(how, set+", which the whole process shares,")
		}
	}
	return how
}

// told is how a refusal tells what rc's code does: by its name when it is no test's.
func told(rc *runCode, how string) string {
	if rc.isTest {
		return how
	}
	return "runs " + codeName(rc.obj) + ", which " + how
}

// usesOutside reports that the code names the function or the variable outside the module.
func (tc *testCode) usesOutside(name string) bool {
	return slices.ContainsFunc(tc.code, func(rc *runCode) bool { return rc.outside[name] })
}
