package main

import (
	"fmt"
	"slices"
)

// processSetters are the functions outside the module that change what every test of the process sees, each with what
// it changes. A test that calls one leaves it changed: t.Setenv and t.Chdir set it back when their test ends.
var processSetters = map[string]string{
	"log.SetFlags": "the standard logger", "log.SetOutput": "the standard logger", "log.SetPrefix": "the standard logger",
	"log/slog.SetDefault": "the default logger", "log/slog.SetLogLoggerLevel": "the standard logger",
	"net/http.Handle": "the default HTTP mux", "net/http.HandleFunc": "the default HTTP mux",
	"os.Chdir": "the working directory", "(*os.File).Chdir": "the working directory",
	"os.Clearenv": "the environment", "os.Setenv": "the environment", "os.Unsetenv": "the environment",
	"syscall.Chdir": "the working directory", "syscall.Fchdir": "the working directory",
	"syscall.Clearenv": "the environment", "syscall.Setenv": "the environment", "syscall.Unsetenv": "the environment",
	"syscall.Umask": "the file mode mask",
}

// processRefusals refuse each test that sets something for the whole process (processSetters) and shares dir's test
// binary with a moved one: the moved test itself, when the binary holds others, and each that is not moved, which may
// run before it.
func (w *runWrites) processRefusals(at, dir string, moved []string) []string {
	if len(moved) == 0 || len(w.r.tests[dir]) < 2 {
		return nil
	}
	var refused []string
	for _, test := range w.r.tests[dir] {
		if how := w.r.setsProcess(test); how != "" {
			refused = append(refused, fmt.Sprintf("%s%s %s for the tests that run after it in %s's test binary; a moved "+
				"test, and those beside it, may change it with t.Setenv or t.Chdir, which set it back", at, test, how, dir))
		}
	}
	return refused
}

// setsProcess is the first way in order the test's code sets something for the whole process; "" for none.
func (r *runReader) setsProcess(test string) string {
	var hows []string
	for _, rc := range r.reached(test) {
		for _, name := range rc.setters {
			how := "calls " + name + ", which changes " + processSetters[name]
			if !rc.isTest {
				how = "runs " + codeName(rc.obj) + ", which " + how
			}
			hows = append(hows, how)
		}
	}
	if len(hows) == 0 {
		return ""
	}
	return slices.Min(hows)
}
