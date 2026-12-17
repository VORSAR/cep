package main

import (
	"bytes"
	"go/build"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
)

// unbuiltRefusals refuses each changed Go file of one side that the compare judges (changedFileGoCompare) and no unit
// of that side compiles: another platform's file, one under an unmet build constraint, one in a directory go list
// leaves out or in another module. A moved file is on both lists, by its path at each side. The Go files of the other
// rules (gate/proofs, testdata) are judged by those rules.
func unbuiltRefusals(before, after side, m *renameMap) []string {
	unbuilt := map[string]bool{}
	for _, s := range []side{before, after} {
		compiled := compiledFiles(s)
		for _, name := range s.changed {
			if changedFileRule(name, m, "") == changedFileGoCompare && s.tracked[name] && !compiled[name] {
				unbuilt[name] = true
			}
		}
	}
	// An unpaired added or deleted path is refused by unpairedPaths alone.
	maps.DeleteFunc(unbuilt, func(name string, _ bool) bool {
		return !(before.tracked[name] && after.tracked[name]) && !isPairedPath(name, m, pathMoveFrom) &&
			!isPairedPath(name, m, pathMoveTo)
	})
	var refused []string
	for _, name := range slices.Sorted(maps.Keys(unbuilt)) {
		refused = append(refused, name+": no package built on this platform holds it; the proof cannot compare it")
	}
	return refused
}

// compiledFiles are the Go files the units of a side compile.
func compiledFiles(s side) map[string]bool {
	compiled := map[string]bool{}
	for _, u := range s.units {
		for _, name := range u.files {
			compiled[name] = true
		}
	}
	return compiled
}

// unbuiltReason is what keeps go, run as the proof runs it, from building the Go file name, whose bytes are body: its
// name, its build constraint, or else its place.
func unbuiltReason(name string, body []byte) string {
	base := path.Base(name)
	switch {
	case strings.HasPrefix(base, "_") || strings.HasPrefix(base, "."):
		return "go ignores a name that starts with " + base[:1]
	case !builtHere(base, []byte("package p\n")):
		return "its name is for " + strings.Join(platformsOf(base), " ")
	case builtHere(base, body):
		return "go list names it in no package"
	}
	asks := ""
	if f, _, err := parse(name, body); err == nil {
		asks, _ = fileDirectives(f)
	}
	if asks == "" {
		return "its // +build line is not met"
	}
	return "its //go:build line asks for " + asks
}

// builtHere reports whether a Go file of the base name base that holds body is for this platform, without cgo.
func builtHere(base string, body []byte) bool {
	here := build.Default
	here.CgoEnabled = false
	here.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	built, err := here.MatchFile("", base)
	return built && err == nil
}
