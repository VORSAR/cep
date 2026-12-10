package main

import (
	"fmt"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"
)

// testFunctionRefusal refuses a target that is a package-level function of a _test.go file whose old or new name go
// test reads as a test function. A schema-1 map may not rename a test, because go test finds tests by name, so such a
// rename drops a test or adds one; a schema-2 map may rename a test onto a name of the same kind (testKindRefusal). A
// method or a function of a non-test file is never a test.
func (j *scopeJudgement) testFunctionRefusal() {
	fn, ok := j.target.obj.(*types.Func)
	if !ok || fn.Parent() != fn.Pkg().Scope() {
		return
	}
	if !strings.HasSuffix(j.side.fset.Position(fn.Pos()).Filename, "_test.go") {
		return
	}
	if !isTestFunctionName(fn.Name()) && !isTestFunctionName(j.rename.to) {
		return
	}
	if j.schema == 2 {
		if why := testKindRefusal(fn.Name(), j.rename.to); why != "" {
			j.lines = append(j.lines, j.key()+": "+why)
		}
		return
	}
	j.lines = append(j.lines, fmt.Sprintf("%s: %s → %s renames a test function (go test finds tests by name)",
		j.key(), fn.Name(), j.rename.to))
}

// testKindRefusal is a schema-2 map's rule for a test function's rename, old → to, one of which go test reads as a
// test function: TestMain and an example keep their names, and a name keeps its kind (test, benchmark, fuzz target)
// and stays a test; "" when the rename is an ordinary one.
func testKindRefusal(old, to string) string {
	switch {
	case old == "TestMain" || testNamePrefix(old) == "Example":
		return old + " is not renamed (TestMain and examples keep their names)"
	case isTestFunctionName(old) != isTestFunctionName(to):
		return fmt.Sprintf("%s → %s makes a test out of a helper or a helper out of a test (go test finds tests by "+
			"name)", old, to)
	case to == "TestMain" || testNamePrefix(old) != testNamePrefix(to):
		return fmt.Sprintf("%s → %s changes what kind of test it is", old, to)
	}
	return ""
}

// testNamePrefix is the prefix (Test, Benchmark, Fuzz or Example) by which go test reads name as a test function; ""
// for a name it does not read so.
func testNamePrefix(name string) string {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, prefix) && isTestFunctionName(name) {
			return prefix
		}
	}
	return ""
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
