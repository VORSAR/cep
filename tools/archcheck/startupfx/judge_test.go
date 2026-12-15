package startupfx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lineOf is the line of `var <name>` in a fixture file.
func lineOf(t *testing.T, fixture, file, name string) int {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", fixture, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(src), "\n") {
		if strings.HasPrefix(l, "var "+name+" ") || strings.HasPrefix(l, "var "+name+",") {
			return i + 1
		}
	}
	t.Fatalf("%s/%s has no var %s", fixture, file, name)
	return 0
}

// One planted variable per effect shape the judge names; each finding's text is written by hand from the rule.
func TestStartupEffectsJudgeCases(t *testing.T) {
	t.Parallel()
	const pp, u, w = "p/p.go", "p/u.go", "p/w_windows.go"
	cases := []struct{ file, name, msg string }{
		{pp, "e1", "starts a goroutine"},
		{pp, "e2", "defers a call"},
		{pp, "e3", "selects on channels"},
		{pp, "e4", "sends on a channel"},
		{pp, "e5", "receives from a channel"},
		{pp, "e6", "calls close"},
		{pp, "e7", "calls println"},
		{pp, "e8", "calls append on shared"},
		{pp, "e9", "calls copy into shared"},
		{pp, "e10", "calls clear on table"},
		{pp, "e11", "calls delete on table"},
		{pp, "e12", "ranges over a function"},
		{pp, "e13", "converts to uintptr"},
		{pp, "e14", "writes through example.com/m/p.ptr"},
		{pp, "e15", "writes example.com/m/p.arr"},
		{pp, "e16", "writes through bp"},
		{pp, "e17", "writes example.com/m/p.counter"},
		{pp, "e18", "calls the interface method (fmt.Stringer).String"},
		{pp, "e19", `calls fmt.Sprintf with an argument whose methods fmt may call (name("x"))`},
		{pp, "e20", "calls regexp.MustCompile with an argument that is not a constant (pattern)"},
		{pp, "e21", "calls flag.Int other than as a package-level variable's whole initialiser"},
		{pp, "e22, e23", "calls example.com/m/p.two: writes example.com/m/p.counter"},
		{pp, "e24", "calls (*flag.FlagSet).Bool other than as a package-level variable's whole initialiser"},
		{pp, "e25", "calls example.com/m/p.nobody: it has no Go body"},
		{pp, "e26", "calls example.com/m/p.even: calls example.com/m/p.odd: writes example.com/m/p.counter"},
		// ff and gg call each other: gg's verdict, first reached while ff is still being judged, is not kept, so
		// gg judged later still finds ff's write.
		{pp, "e28", "calls example.com/m/p.ff: writes example.com/m/p.counter"},
		{pp, "e29", "calls example.com/m/p.gg: calls example.com/m/p.ff: writes example.com/m/p.counter"},
		{pp, "e30", "calls example.com/m/p.callM: calls the interface method "},
		{pp, "e32", "calls the function value holder.f"},
		{pp, "e33", "calls the function value maker()"},
		{pp, "e34", "writes example.com/m/p.counter"},
		{pp, "e35", "writes example.com/m/p.counter"},
		{pp, "e40", "calls example.com/m/p.drain: ranges over a type parameter that may be a channel or a function"},
		// A literal called in place knows only its own assignments of a variable it captures.
		{pp, "e41", "calls example.com/m/p.captured: writes through m"},
		{pp, "e42", "writes through o.box"},
		{pp, "e43", "writes through o.box"},
		{pp, "e44", "calls example.com/m/p.bump: writes example.com/m/p.counter"},
		{pp, "e45", "calls example.com/m/p.made: writes example.com/m/p.counter"},
		// A registration is the one effect a start-up may have, so no start-up reads what is registered.
		{pp, "e46", "calls flag.Lookup: only a flag's registration and flag.NewFlagSet are allowed from package flag"},
		{pp, "e47", "calls example.com/m/p.lookup: reads flag.CommandLine"},
		{pp, "e48", "reads flag.CommandLine"},
		{pp, "e49", "calls (*flag.FlagSet).Lookup: only a flag's registration and flag.NewFlagSet are allowed from " +
			"package flag"},
		{pp, "e50", "calls example.com/m/p.parenthesised: writes through m"},
		{pp, "e51", "writes through m"},
		{pp, "e52", "calls (example.com/m/p.impl).counted: writes example.com/m/p.counter"},
		{u, "e31", "uses unsafe"},
		{w, "e36", "calls os.Getpid, in a file this machine's build leaves out"},
		{w, "e37", "receives from a channel"},
	}
	var wants []want
	for _, c := range cases {
		first, _, _ := strings.Cut(c.name, ",")
		wants = append(wants, want{file: c.file, line: lineOf(t, "judgecases", c.file, first),
			msg: c.name + " has a start-up effect: " + c.msg, prefix: c.name == "e30"})
	}
	sortWants(wants)
	checkFixture(t, "judgecases", wants...)
}

// A line directive does not move a finding: it names the line of the file itself. The gate allows no such directive
// in a tracked file, fixtures included, so the test writes this one.
func TestStartupEffectsLineDirectiveMovesNoFinding(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoMod(t, root)
	const directive = "//" + "line elsewhere.go:1\n"
	body := "package p\n\nvar state int\n\n" + directive + "var e = bump()\n\n" +
		"func bump() int {\n\tstate++\n\treturn state\n}\n"
	if err := os.Mkdir(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "p", "p.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	const wantLine = "p/p.go:6: e has a start-up effect: calls example.com/m/p.bump: writes example.com/m/p.state"
	if lines := findingLines(got); len(lines) != 1 || lines[0] != wantLine {
		t.Errorf("findings %q; want %q alone", lines, wantLine)
	}
}

// The pure forms of judgeclean (statements, fresh memory, builtins, generics, a pure recursion) give no finding.
func TestStartupEffectsJudgeClean(t *testing.T) {
	t.Parallel()
	checkFixture(t, "judgeclean")
}

func TestFindingString(t *testing.T) {
	t.Parallel()
	if got := (Finding{File: "p/a.go", Line: 3, Message: "m"}).String(); got != "p/a.go:3: m" {
		t.Fatalf("String() = %q, want p/a.go:3: m", got)
	}
}

// A package that does not type-check, or imports one, is judged by its syntax alone, so any call in an initialiser is
// refused; the module's other packages are judged as ever.
func TestStartupEffectsBrokenPackage(t *testing.T) {
	t.Parallel()
	checkFixture(t, "plantedbroken",
		want{file: "p/p.go", line: 5, msg: initMsg},
		want{file: "p/p.go", line: 7, prefix: true,
			msg: "x has a start-up effect: calls missing.F, in a package that does not type-check (could not import " +
				"example.com/m/missing ("},
		want{file: "q/q.go", line: 5, prefix: true,
			msg: "y has a start-up effect: calls p.G, in a package that does not type-check (could not import " +
				"example.com/m/p ("},
		want{file: "r/r.go", line: 5, msg: "z has a start-up effect: writes example.com/m/r.counter"})
}

// A module go list cannot load, and a file outside any module that does not parse, are errors, never a pass.
func TestStartupEffectsUnreadableIsAnError(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"go list fails":         {"go.mod": "modul example.com/m\n", "p/p.go": "package p\n"},
		"a file does not parse": {"p/p.go": "package p\n\nvar (\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			for rel, src := range files {
				full := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := Check(root); err == nil {
				t.Fatalf("Check = %q, nil; want an error", got)
			}
		})
	}
}
