package main

import (
	"fmt"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"
)

// testFunctionRefusal refuses a target that is a package-level function of a _test.go file whose old or new name
// go test reads as a test function: S1.1c-12 renames no test (design note §2.9, rule N), and go test finds tests by
// name, so such a rename drops a test or adds one. A method or a function of a non-test file is never a test.
func (j *scopeJudgement) testFunctionRefusal() {
	fn, ok := j.target.obj.(*types.Func)
	if !ok || fn.Parent() != fn.Pkg().Scope() {
		return
	}
	if !strings.HasSuffix(j.side.fset.Position(fn.Pos()).Filename, "_test.go") {
		return
	}
	if isTestFunctionName(fn.Name()) || isTestFunctionName(j.rename.to) {
		j.lines = append(j.lines, fmt.Sprintf("%s: %s → %s renames a test function (go test finds tests by name)",
			j.key(), fn.Name(), j.rename.to))
	}
}

// isTestFunctionName reports whether go test reads name as a test, benchmark, fuzz target or example: the prefix
// Test, Benchmark, Fuzz or Example followed by the end of the name or a rune that is not a lower-case letter
// (TestMain included; Testify is not a test name).
func isTestFunctionName(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			r, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(r)
		}
	}
	return false
}
