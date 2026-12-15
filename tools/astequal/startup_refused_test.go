package main

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/vorsar/cep/tools/archcheck/startupfx"
)

// The start-up precondition (startupRefusals) is what refuses a move whose source, destination or any other package
// has a start-up effect. Its tests build two sides as path, source pairs, as the move's own checks' tests do.

// startupRule ends every refusal of the precondition.
const startupRule = "; the proof assumes a start-up with no effects (archcheck's startup-effects check)"

// refusalPlace is a refusal's side, file and line.
var refusalPlace = regexp.MustCompile(`^(before|after): ([^:]+):[0-9]+: `)

// startupCase is one pair of sides the precondition judges and the refusals it must give there, in order, each
// "<side> <file>: <what it does>"; a want ending in "…" is the start of a line whose end is a chain of calls into the
// standard library.
type startupCase struct {
	name          string
	before, after map[string][]byte
	want          []string
}

// wantStartupRefused fails t unless the precondition refuses exactly what each case wants. All the cases share one pair
// of modules, each in a directory of its own.
func wantStartupRefused(t *testing.T, cases ...startupCase) {
	t.Helper()
	before, after := src("go.mod", tinyModule), src("go.mod", tinyModule)
	for i, c := range cases {
		nest(before, i, c.before)
		nest(after, i, c.after)
	}
	got := make([][]string, len(cases))
	for _, line := range startupLines(t, before, after) {
		i, unnested := unnest(t, line)
		got[i] = append(got[i], unnested)
	}
	matches := func(line, want string) bool {
		start, isStart := strings.CutSuffix(want, "…")
		return line == want || isStart && strings.HasPrefix(line, start)
	}
	for i, c := range cases {
		if !slices.EqualFunc(got[i], c.want, matches) {
			t.Errorf("%s: the start-up precondition refused\n%s\nwant\n%s", c.name, strings.Join(got[i], "\n"),
				strings.Join(c.want, "\n"))
		}
	}
}

// nest adds case i's files to a module under the directory c<i>, its packages' import paths with them.
func nest(module map[string][]byte, i int, files map[string][]byte) {
	for name, source := range files {
		module[fmt.Sprintf("c%d/%s", i, name)] = bytes.ReplaceAll(source, []byte(modulePath+"/"),
			fmt.Appendf(nil, "%s/c%d/", modulePath, i))
	}
}

// nestedPlace is the side and the case's directory of a precondition's line.
var nestedPlace = regexp.MustCompile(`^(before|after) c([0-9]+)/`)

// unnest is the index of the case a line is about, and the line as the case's files alone would give it.
func unnest(t *testing.T, line string) (int, string) {
	t.Helper()
	m := nestedPlace.FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("refusal %q names no case's file", line)
	}
	i, err := strconv.Atoi(m[2])
	if err != nil {
		t.Fatal(err)
	}
	line = nestedPlace.ReplaceAllString(line, "$1 ")
	return i, strings.ReplaceAll(line, fmt.Sprintf("%s/c%d/", modulePath, i), modulePath+"/")
}

// judgedLibraries is a Loader the tests that judge a start-up take in turn: the library packages every module of
// theirs links are type-checked once for all of them, and each test's own module is loaded alone.
type judgedLibraries struct {
	mu     sync.Mutex
	loader *startupfx.Loader
}

var sharedLibraries = sync.OnceValue(func() *judgedLibraries { return &judgedLibraries{loader: startupfx.NewLoader()} })

// startupLines are the precondition's refusals of two modules, as "<side> <file>: <what it does>".
func startupLines(t *testing.T, before, after map[string][]byte) []string {
	t.Helper()
	var refused []string
	for _, s := range []struct {
		name  string
		files map[string][]byte
	}{{"before", before}, {"after", after}} {
		dir := t.TempDir()
		writeFiles(t, dir, s.files)
		lines, err := judgeShared(s.name, dir)
		if err != nil {
			t.Fatalf("the %s side: %v", s.name, err)
		}
		refused = append(refused, lines...)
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

// judgeShared judges the module at dir as the side name with the shared libraries.
func judgeShared(name, dir string) ([]string, error) {
	l := sharedLibraries()
	l.mu.Lock()
	defer l.mu.Unlock()
	return sideStartupRefusals(l.loader, name, &side{}, dir)
}

// builderCase is a test file p/data_test.go of package p_test, holding body after imports at both sides, and the
// effect, name and reason, of each of its variables that has one, in source order.
func builderCase(name, imports, body string, effects ...[2]string) startupCase {
	c := startupCase{name: name, before: src("p/p.go", moveProd, "p/data_test.go", stayingVar("p_test", imports, body))}
	c.after = c.before
	for _, sideName := range []string{"before", "after"} {
		for _, e := range effects {
			c.want = append(c.want, effectOf(sideName, "p/data_test.go", e[0], e[1]))
		}
	}
	return c
}

// builderEffect is the effect of a builderCase's one variable builder.
func builderEffect(effect string) [2]string { return [2]string{"builder", effect} }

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
	var cases []startupCase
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
		files := src("p/p.go", "package p\n", "q/q.go", "package q\n",
			"r/r.go", "package r\n\n// X is read by tests.\nvar X = 1\n", c.file, c.body)
		cases = append(cases, startupCase{c.name, files, files,
			[]string{"before " + c.file + ": " + c.message, "after " + c.file + ": " + c.message}})
	}
	wantStartupRefused(t, cases...)
}
