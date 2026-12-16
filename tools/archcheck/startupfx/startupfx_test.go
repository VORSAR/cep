package startupfx

import (
	"bytes"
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

// fixtureRoot copies testdata/<name> into a new temporary directory and makes it a module of its own, whose go.mod
// is the repository's under another name, so a fixture may import the libraries the module builds with. The
// repository tracks no nested go.mod: the smells row lints one module.
func fixtureRoot(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", name))); err != nil {
		t.Fatal(err)
	}
	writeGoMod(t, root)
	return root
}

// writeGoMod writes the repository's go.mod, its module named example.com/m, and go.sum into root.
func writeGoMod(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"go.mod", "go.sum"} {
		text, err := os.ReadFile(filepath.Join("..", "..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		text = bytes.Replace(text, []byte("module github.com/vorsar/cep\n"), []byte("module example.com/m\n"), 1)
		if err := os.WriteFile(filepath.Join(root, name), text, 0o644); err != nil {
			t.Fatal(err)
		}
	}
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
		// A method with a pointer receiver takes the variable's address with no & in sight.
		{"viaMethod", "calls the function value example.com/m/p.method"},
		{"viaValued", "calls the function value example.com/m/p.valued"},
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
	checkFixture(t, "plantedcrosspkg",
		want{file: "p/p.go", line: 5,
			msg: "x has a start-up effect: calls example.com/m/q.Set: writes example.com/m/q.counter"},
		want{file: "p/p.go", line: 7, msg: "y has a start-up effect: writes example.com/m/q.Exported"},
		want{file: "p/p.go", line: 12, msg: "z has a start-up effect: writes through example.com/m/q.Table"})
}

func TestStartupEffectsPlantedLinkname(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedlinkname", want{file: "p/p.go", line: 5,
		msg: "//go:linkname directive; cep's Go code has no linkname"})
}

// A //go:debug line in a test file sets how the whole test binary runs, so a test that leaves its file runs another way.
func TestStartupEffectsPlantedGodebug(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedgodebug", want{file: "p/p_test.go", line: 1,
		msg: "//go:debug directive; cep's Go code has no go:debug"})
}

// A library's variable is read at start-up only when no library changes it after its own start-up: crypto's table of
// hashes fills as the packages that register one start, so what it holds depends on the binary and on the order.
func TestStartupEffectsPlantedLibraryVariable(t *testing.T) {
	t.Parallel()
	const changes = ", which a library may change after it is set"
	checkFixture(t, "plantedlibraryvar",
		want{file: "p/p.go", line: 14,
			msg: "registered has a start-up effect: calls (crypto.Hash).Available: reads crypto.hashes" + changes},
		want{file: "p/p.go", line: 16, msg: "client has a start-up effect: reads net/http.DefaultClient" + changes},
		want{file: "p/p.go", line: 18, msg: "encoding has a start-up effect: reads encoding/base64.StdEncoding" + changes})
}

// A write through a parameter is an effect even when the caller hands it fresh memory: stricter than needed, never
// a false pass.
func TestStartupEffectsPlantedFreshParam(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedfreshparam", want{file: "p/p.go", line: 7,
		msg: "data has a start-up effect: calls example.com/m/p.fill: writes through m"})
}

// participle's builders are allowed for a definition built from constants in place: a value read from a variable no
// builder declares, a variable some code rebinds, an option off the list and a definition whose own method has an
// effect are refused, and an effect in an argument is named.
func TestStartupEffectsPlantedParticiple(t *testing.T) {
	t.Parallel()
	const root = "github.com/alecthomas/participle/v2"
	notConstant := func(fn, arg string) string {
		return "calls " + root + fn + " with an argument that is not a constant definition (" + arg + ")"
	}
	var wants []want
	for _, c := range []struct{ name, msg string }{
		{"ruleVariable", notConstant("/lexer.MustSimple", "simple")},
		{"patternVariable", notConstant("/lexer.MustSimple", "pattern")},
		{"effectfulMethod", "calls " + root + ".Lexer with a definition whose method (example.com/m/p.counting)." +
			"Symbols has an effect: writes example.com/m/p.count"},
		{"effectfulPointerMethod", "calls " + root + ".Lexer with a definition whose method " +
			"(*example.com/m/p.pointerCounting).Symbols has an effect: writes example.com/m/p.count"},
		{"definitionVariable", notConstant(".Lexer", "definition")},
		{"reboundDefinition", notConstant(".Lexer", "rebound")},
		{"mapped", "calls " + root + ".MustBuild with an argument that is not a constant definition (participle.Map("},
		{"effectfulArgument", "calls example.com/m/p.bump: writes example.com/m/p.count"},
		{"lookaheadVariable", notConstant(".UseLookahead", "ahead")},
		{"optionVariables", notConstant(".MustBuild", "options")},
		{"constantMethod", "calls " + root + ".Lexer with a definition whose method (example.com/m/p.named)." +
			"Symbols has an effect: writes example.com/m/p.count"},
		{"testMethod", "calls " + root + ".Lexer with a definition whose method (example.com/m/p.late)." +
			"Symbols has an effect: writes example.com/m/p.count"},
	} {
		wants = append(wants, want{file: "p/p.go", line: lineOf(t, "plantedparticiple", "p/p.go", c.name),
			msg: c.name + " has a start-up effect: " + c.msg, prefix: c.name == "mapped"})
	}
	checkFixture(t, "plantedparticiple", wants...)
}

// A parser calls its definition's methods as it is built, and Go's initialisation order follows no method called through
// an interface: a variable such a method reads may start after the parser when both are in the package's test files,
// whose order is that of their names.
func TestStartupEffectsPlantedParserOrder(t *testing.T) {
	t.Parallel()
	reads := func(definition string) string {
		return " has a start-up effect: calls github.com/alecthomas/participle/v2.Lexer with a definition whose method " +
			"(example.com/m/p." + definition + ").Symbols reads example.com/m/p.extra, which a test file declares: it may " +
			"start after the parser"
	}
	var wants []want
	for name, definition := range map[string]string{"parser": "definition", "embedding": "direct"} {
		wants = append(wants, want{file: "p/c_test.go", line: lineOf(t, "plantedparserorder", "p/c_test.go", name),
			msg: name + reads(definition)})
	}
	sortWants(wants)
	checkFixture(t, "plantedparserorder", wants...)
}

// The go command hands a package's own files to the compiler before its test files, so a variable of one has started
// before any parser of a test file; and so has every variable of an imported package.
func TestStartupEffectsCleanParserOrder(t *testing.T) {
	t.Parallel()
	checkFixture(t, "cleanparserorder")
}

func TestStartupEffectsCleanParticiple(t *testing.T) {
	t.Parallel()
	checkFixture(t, "cleanparticiple")
}

// A package's test files may give its types methods, which then shadow the promoted ones its own files call: the same
// initialiser runs another method in the test binary, in this package and in one that imports it.
func TestStartupEffectsPlantedTestVariant(t *testing.T) {
	t.Parallel()
	const effect = " has a start-up effect: calls (example.com/m/p.T).M: writes example.com/m/p.count"
	checkFixture(t, "plantedvariant", want{file: "p/p.go", line: 12, msg: "v" + effect},
		want{file: "q/q.go", line: 5, msg: "w" + effect})
}

// Another build may compile another function, method or variable under a name this machine's build follows: one that a
// file left out here declares too is refused, whatever this build's does.
func TestStartupEffectsPlantedElsewhere(t *testing.T) {
	t.Parallel()
	const root = "github.com/alecthomas/participle/v2"
	wants := []want{{file: "p/def.go", line: lineOf(t, "plantedelsewhere", "p/def.go", "platformMethod"),
		msg: "platformMethod has a start-up effect: calls " + root + ".Lexer with a definition whose method (" + root +
			"/lexer.Definition).Lex another build declares"}}
	for _, c := range []struct{ name, msg string }{
		{"promoted", "calls (example.com/m/p.Base).M, which another build declares"},
		{"direct", "calls (example.com/m/p.Base).M, which another build declares"},
		{"helped", "calls example.com/m/p.helper, which another build declares"},
		{"hooked", "calls the function value example.com/m/p.hook"},
		{"wrapped", "calls fmt.Errorf with an argument whose methods fmt may call (errPlatform)"},
	} {
		wants = append(wants, want{file: "p/p.go", line: lineOf(t, "plantedelsewhere", "p/p.go", c.name),
			msg: c.name + " has a start-up effect: " + c.msg})
	}
	checkFixture(t, "plantedelsewhere", wants...)
}

// The go command's ./... leaves testdata and names starting with "_" out, but an import may still link them.
func TestStartupEffectsPlantedLinkedTestdata(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedlinkedtestdata",
		want{file: "p/_hidden/h.go", line: 5, msg: "m has a start-up effect: writes example.com/m/p/_hidden.n"},
		want{file: "p/testdata/setup/s.go", line: 3, msg: initMsg})
}

// reflect.TypeOf and the Elem of what it gives are allowed; an effect in an argument or beside the call, any other
// method of a reflect.Type, and an Elem that may be the module's own are not.
func TestStartupEffectsPlantedReflect(t *testing.T) {
	t.Parallel()
	const bump, elem = "calls example.com/m/p.bump: writes example.com/m/p.count", "calls the interface method (reflect.Type).Elem"
	const fake = "calls (example.com/m/p.fake).Elem: writes example.com/m/p.count"
	var wants []want
	for _, c := range []struct{ name, msg string }{
		{"argument", bump}, {"beside", bump},
		{"throughInterface", elem}, {"throughConversion", elem}, {"throughMethod", fake}, {"throughElem", elem},
		{"otherMethod", "calls the interface method (reflect.Type).Kind"}, {"expression", elem},
	} {
		wants = append(wants, want{file: "p/p.go", line: lineOf(t, "plantedreflect", "p/p.go", c.name),
			msg: c.name + " has a start-up effect: " + c.msg})
	}
	checkFixture(t, "plantedreflect", wants...)
	checkFixture(t, "cleanreflect")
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
