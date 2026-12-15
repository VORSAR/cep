package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The start-up precondition (startupRefusals) is what refuses a move whose source, destination or any other package
// has a start-up effect. Its tests build two sides as path, source pairs, as the move's own checks' tests do.

// startupRule ends every refusal of the precondition.
const startupRule = "; the proof assumes a start-up with no effects (archcheck's startup-effects check)"

// refusalPlace is a refusal's side, file and line.
var refusalPlace = regexp.MustCompile(`^(before|after): ([^:]+):[0-9]+: `)

// startupLines are the precondition's refusals of a move between the two sides, each written as a module of its own,
// as "<side> <file>: <what it does>".
func startupLines(t *testing.T, before, after map[string][]byte) []string {
	t.Helper()
	dirs := [2]string{t.TempDir(), t.TempDir()}
	for i, files := range []map[string][]byte{before, after} {
		writeFiles(t, dirs[i], files)
		writeFiles(t, dirs[i], src("go.mod", tinyModule))
	}
	m := &renameMap{schema: 2, moves: []testMove{{from: "p", to: "q"}}}
	refused, err := m.startupRefusals(&side{}, &side{}, dirs[0], dirs[1])
	if err != nil {
		t.Fatalf("startupRefusals: %v", err)
	}
	for i, r := range refused {
		line, isWhole := strings.CutSuffix(r, startupRule)
		if !isWhole || !refusalPlace.MatchString(line) {
			t.Fatalf("refusal %q, want <side>: <file>:<line>: <what>%s", r, startupRule)
		}
		refused[i] = refusalPlace.ReplaceAllString(line, "$1 $2: ")
	}
	return refused
}

// wantStartupRefused fails t unless the precondition refuses exactly want, in order; a want ending in "…" is the start
// of a line whose end is a chain of calls into the standard library.
func wantStartupRefused(t *testing.T, before, after map[string][]byte, want ...string) {
	t.Helper()
	got := startupLines(t, before, after)
	matches := func(line, want string) bool {
		start, isStart := strings.CutSuffix(want, "…")
		return line == want || isStart && strings.HasPrefix(line, start)
	}
	if !slices.EqualFunc(got, want, matches) {
		t.Errorf("the start-up precondition refused\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// effectOf is the precondition's line for the variable name of a side's file.
func effectOf(sideName, file, name, effect string) string {
	return sideName + " " + file + ": " + name + " has a start-up effect: " + effect
}

// initOf is the precondition's line for an init function of a side's file.
func initOf(sideName, file string) string {
	return sideName + " " + file + ": init function; cep's Go code has no init functions"
}

// Each case is a start-up step that writes what another variable or a test reads, whichever package, function or alias
// it writes through; with go test, a move beside it passes before and fails after. The step stays at both sides.
func TestAStartupWriterInAnyPackageIsRefusedAtBothSides(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, file, body, message string }{
		{"a local alias", "p/s_test.go", "package p\n\nvar s = 1\n\nvar w = setS()\n\nfunc setS() int {\n\tp := &s\n\t*p = 2\n" +
			"\treturn 0\n}\n", "w has a start-up effect: calls example.com/m/p.setS: writes through p"},
		{"a package-level alias", "p/s_test.go", "package p\n\nvar s = 1\n\nvar alias = &s\n\nvar w = func() int {\n" +
			"\t*alias = 2\n\treturn 0\n}()\n", "w has a start-up effect: writes through example.com/m/p.alias"},
		{"a copied pointer", "p/s_test.go", "package p\n\ntype cell struct{ v int }\n\nvar s = &cell{1}\n\nvar t = s\n\n" +
			"var w = func() int {\n\tt.v = 2\n\treturn 0\n}()\n",
			"w has a start-up effect: writes through example.com/m/p.t"},
		{"a production init function", "q/q.go", "package q\n\nimport \"example.com/m/r\"\n\nfunc init() { r.X = 2 }\n",
			"init function; cep's Go code has no init functions"},
		{"a production variable", "q/q.go", "package q\n\nimport \"example.com/m/r\"\n\n// Done is set with r.X.\n" +
			"var Done = set()\n\nfunc set() int {\n\tr.X = 2\n\treturn 0\n}\n",
			"Done has a start-up effect: calls example.com/m/q.set: writes example.com/m/r.X"},
		{"another package's init function", "s/s.go", "package s\n\nimport \"example.com/m/r\"\n\nfunc init() { r.X = 2 }\n",
			"init function; cep's Go code has no init functions"},
		{"an in-package test file's init function", "p/export_test.go", "package p\n\nvar S = 1\n\nfunc init() { S = 2 }\n",
			"init function; cep's Go code has no init functions"},
		{"an init function that observes", "p/init_test.go", "package p\n\nimport \"os\"\n\nvar mode string\n\n" +
			"func init() { mode = os.Getenv(\"CEP_Y\") }\n", "init function; cep's Go code has no init functions"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := src("p/p.go", "package p\n", "q/q.go", "package q\n", "r/r.go", "package r\n\n// X is read by tests.\nvar X = 1\n",
				c.file, c.body)
			wantStartupRefused(t, files, files, "before "+c.file+": "+c.message, "after "+c.file+": "+c.message)
		})
	}
}
