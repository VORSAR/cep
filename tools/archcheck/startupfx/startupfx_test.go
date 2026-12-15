package startupfx

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// want is one expected finding: its file and line exactly, and its message exactly or, where the message names a
// chain into the standard library's source (which the judge follows and a Go release may reshape), by its prefix.
type want struct {
	file   string
	line   int
	msg    string
	prefix bool
}

// fixtureGoMod makes a fixture a module of its own. The repository tracks no nested go.mod (the smells row lints one
// module), so each test copies its fixture into a temporary directory and writes this beside it.
const fixtureGoMod = "module example.com/m\n\ngo 1.27\n"

// fixtureRoot copies testdata/<name> into a new temporary directory holding fixtureGoMod and gives that directory.
func fixtureRoot(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", name))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(fixtureGoMod), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// findingLines are the findings as text, one each.
func findingLines(got []Finding) []string {
	lines := make([]string, len(got))
	for i, g := range got {
		lines[i] = g.String()
	}
	return lines
}

// unmatched are the wants no finding stands at.
func unmatched(got []Finding, wants []want) []want {
	return slices.DeleteFunc(slices.Clone(wants), func(w want) bool {
		return slices.ContainsFunc(got, func(g Finding) bool { return g.File == w.file && g.Line == w.line })
	})
}

// checkFixture runs Check over a module copied from testdata/<name> and compares its findings, in order, with wants.
func checkFixture(t *testing.T, name string, wants ...want) {
	t.Helper()
	got, err := Check(fixtureRoot(t, name))
	if err != nil {
		t.Fatalf("Check(%s): %v", name, err)
	}
	if len(got) != len(wants) {
		t.Fatalf("Check(%s): %d findings, want %d; it has\n%s\nnot found: %v", name, len(got), len(wants),
			strings.Join(findingLines(got), "\n"), unmatched(got, wants))
	}
	for i, w := range wants {
		g := got[i]
		ok := g.File == w.file && g.Line == w.line && g.Message == w.msg
		if w.prefix {
			ok = g.File == w.file && g.Line == w.line && strings.HasPrefix(g.Message, w.msg)
		}
		if !ok {
			t.Errorf("Check(%s) finding %d = %s, want %s:%d: %s (prefix %v)", name, i, g, w.file, w.line, w.msg,
				w.prefix)
		}
	}
}

// sortWants orders wants as Check orders its findings: by file, then line.
func sortWants(ws []want) {
	slices.SortFunc(ws, func(a, b want) int { return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line)) })
}

const initMsg = "init function; cep's Go code has no init functions"

func TestStartupEffectsPlantedInit(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedinit", want{file: "p/p.go", line: 3, msg: initMsg})
}

func TestStartupEffectsPlantedTestInit(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedtestinit", want{file: "p/p_test.go", line: 3, msg: initMsg})
}

// A file the build leaves out on this machine (a GOOS suffix, a build constraint) is still judged: the tree is
// walked, not the build's file list.
func TestStartupEffectsPlantedBuildTagInit(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedbuildtaginit",
		want{file: "p/x_windows.go", line: 3, msg: initMsg},
		want{file: "p/y.go", line: 5, msg: initMsg})
}

func TestStartupEffectsPlantedSetenv(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedsetenv", want{file: "p/p.go", line: 5, msg: "_ has a start-up effect: calls os.Setenv",
		prefix: true})
}

// A flag registration is allowed only with pure arguments: an effect inside its arguments is refused.
func TestStartupEffectsPlantedFlagArg(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedflagarg", want{file: "p/p_test.go", line: 8,
		msg: "n has a start-up effect: calls os.Setenv", prefix: true})
}

func TestStartupEffectsPlantedRangeChan(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedrangechan", want{file: "p/p.go", line: 5,
		msg: "first has a start-up effect: ranges over a channel"})
}

func TestStartupEffectsPlantedWritePkgVar(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedwritepkgvar", want{file: "p/p.go", line: 5,
		msg: "w has a start-up effect: calls example.com/m/p.setS: writes example.com/m/p.s"})
}

func TestStartupEffectsPlantedAliasWrite(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedaliaswrite", want{file: "p/p.go", line: 7,
		msg: "w has a start-up effect: writes through example.com/m/p.alias"})
}

func TestStartupEffectsPlantedUnsafe(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedunsafe", want{file: "p/p.go", line: 7, msg: "data has a start-up effect: uses unsafe"})
}

func TestStartupEffectsPlantedCgo(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedcgo", want{file: "p/c.go", line: 4, msg: `imports "C"; cep's Go code has no cgo`})
}

// A call through a package-level function variable is followed only when no code of any package, test files and files
// this machine's build leaves out included, rebinds the variable or takes its address: otherwise the call may run
// another function than the literal the variable starts with.
func TestStartupEffectsPlantedFuncVarCall(t *testing.T) {
	t.Parallel()
	var wants []want
	for _, c := range []struct{ name, msg string }{
		{"data", "calls the function value example.com/m/p.hook"},
		{"viaAddressed", "calls the function value example.com/m/p.addressed"},
		{"viaOther", "calls the function value example.com/m/p.Other"},
		{"viaRanged", "calls the function value example.com/m/p.ranged"},
		{"viaTested", "calls the function value example.com/m/p.tested"},
		{"viaExcluded", "calls the function value example.com/m/p.excluded"},
		{"viaUnset", "calls the function value example.com/m/p.unset"},
		{"viaMade", "calls the function value example.com/m/p.made"},
		{"viaEffect", "calls example.com/m/p.effect: writes example.com/m/p.state"},
	} {
		wants = append(wants, want{file: "p/p.go", line: lineOf(t, "plantedfuncvarcall", "p/p.go", c.name),
			msg: c.name + " has a start-up effect: " + c.msg})
	}
	checkFixture(t, "plantedfuncvarcall", wants...)
}

// time.Date outside UTC and Format on a time not known to be in UTC read the process time zone; the UTC forms do not.
func TestStartupEffectsPlantedTimeLocal(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedtimelocal",
		want{file: "p/p.go", line: 5,
			msg: "a has a start-up effect: calls time.Date with a location other than time.UTC (it loads the " +
				"process time zone)"},
		want{file: "p/p.go", line: 7,
			msg: "b has a start-up effect: calls (time.Time).Format on a time not known to be in UTC (it loads " +
				"the process time zone)"})
}

func TestStartupEffectsPlantedCrossPackage(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedcrosspkg", want{file: "p/p.go", line: 5,
		msg: "x has a start-up effect: calls example.com/m/q.Set: writes example.com/m/q.counter"})
}

func TestStartupEffectsPlantedLinkname(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedlinkname", want{file: "p/p.go", line: 5,
		msg: "//go:linkname directive; cep's Go code has no linkname"})
}

// A write through a parameter is an effect even when the caller hands it fresh memory: stricter than needed, never
// a false pass.
func TestStartupEffectsPlantedFreshParam(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedfreshparam", want{file: "p/p.go", line: 7,
		msg: "data has a start-up effect: calls example.com/m/p.fill: writes through m"})
}

func TestStartupEffectsCleanPure(t *testing.T) {
	t.Parallel()
	checkFixture(t, "cleanpure")
}

// testdata, vendor and the directories the go command ignores ("_", ".") are not judged.
func TestStartupEffectsSkipsTestdata(t *testing.T) {
	t.Parallel()
	checkFixture(t, "skipstestdata")
}
