package main

import (
	"strings"
	"testing"
)

// testMainFile is a test file of package pkg whose TestMain runs body, decls beside it and imports above.
func testMainFile(pkg, imports, decls, body string) string {
	return "package " + pkg + "\n\nimport (\n\t\"os\"\n\t\"testing\"\n" + imports + ")\n\n" + decls +
		"\nfunc TestMain(m *testing.M) {\n\t" + body + "\n\tos.Exit(m.Run())\n}\n"
}

// mainCase is a move of an empty TestA from p to q, whose binaries run the TestMains pMain and qMain. differs is a part
// of the line that tells the two apart, "" for two that do the same.
type mainCase struct {
	name         string
	pMain, qMain string
	more         map[string]string // files both sides hold
	differs      string
}

func runMainCases(t *testing.T, cases []mainCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			both := map[string]string{"p/main_test.go": tc.pMain, "q/main_test.go": tc.qMain}
			for name, body := range tc.more {
				both[name] = body
			}
			before, after := fuzzSides(both, map[string]string{"p/a_test.go": emptyTest("p", "TestA")},
				map[string]string{"q/a_test.go": emptyTest("q", "TestA")})
			dir, from, to := kindRepo(t, before, after, strings.Replace(moveTestAMap, "p/p_test.TestA", "p/p.TestA", 1))
			code, stdout, stderr := renamesIn(dir, kindMapPath, from, to)
			want := 0
			if tc.differs != "" {
				want = 1
			}
			if code != want || stderr != "" || !strings.Contains(stdout, tc.differs) {
				t.Fatalf("exit %d, stdout %q, stderr %q; want exit %d and %q", code, stdout, stderr, want, tc.differs)
			}
		})
	}
}

// ownSetup are p's and q's production files, each with a function Setup, a type Env with a method Boot and a constant
// Mode, and r's, which both may import.
func ownSetup() map[string]string {
	files := map[string]string{"r/r.go": "package r\n\nvar Mode string\n\nvar Level int\n\ntype State struct{}\n\n" +
		"func Setup() { Mode = \"r\" }\n"}
	for _, pkg := range []string{"p", "q"} {
		files[pkg+"/"+pkg+".go"] = "package " + pkg + "\n\nimport \"example.com/m/r\"\n\nconst Mode = \"" + pkg +
			"\"\n\ntype Env struct{}\n\nfunc (Env) Boot() { Setup() }\n\nfunc Setup() { r.Mode = Mode }\n\n" +
			"func Ready() bool { Setup(); return true }\n"
	}
	return files
}

// Two TestMains that read alike, each calling a function of its own package, run the moved test differently.
func TestMoveBetweenTestMainsThatReachTheirOwnPackageDiffers(t *testing.T) {
	t.Parallel()
	own := func(name, imports, decls, body, differs string) mainCase {
		return mainCase{name, testMainFile("p", imports, decls, body), testMainFile("q", imports, decls, body), ownSetup(), differs}
	}
	const r, setLevel = "\t\"example.com/m/r\"\n", "r.Level = level"
	runMainCases(t, []mainCase{
		{"a constant its place gives the value", testMainFile("p", r, "const (\n\tzero = 0\n\tlevel = iota\n)\n", setLevel),
			testMainFile("q", r, "const level = iota\n", setLevel), ownSetup(),
			"harness p -> q: testmain uses the constants level = 1 before and level = 0 after"},
		{"a constant of the same value at another place", testMainFile("p", r, "const (\n\tzero = 0\n\tlevel = 2\n)\n", setLevel),
			testMainFile("q", r, "const level = 2\n", setLevel), ownSetup(), ""},
		own("a function", "", "", "Setup()", "harness p -> q: testmain: before Setup(); os.Exit(m.Run()); after "+
			"Setup(); os.Exit(m.Run()) (example.com/m/p.Setup is example.com/m/q.Setup)"),
		own("a function through a helper", "", "func boot() { Setup() }\n", "boot()", "harness p -> q: helper boot: "+
			"before func boot() { Setup() }; after func boot() { Setup() } (example.com/m/p.Setup is "+
			"example.com/m/q.Setup)"),
		own("a type's method", "", "", "Env{}.Boot()", "(example.com/m/p.Env is example.com/m/q.Env)"),
		own("a constant in a variable", r, "var mode = Mode\n", "r.Mode = mode",
			"helper mode: before mode = Mode; after mode = Mode (example.com/m/p.Mode is example.com/m/q.Mode)"),
		own("a blank variable of TestMain", "", "", "var _ = Ready()", "(example.com/m/p.Ready is example.com/m/q.Ready)"),
		own("a variable beside a blank one", r, "var _, mode = 1, Mode\n", "r.Mode = mode",
			"(example.com/m/p.Mode is example.com/m/q.Mode)"),
		own("an assertion no run reaches", "\t\"fmt\"\n", "var _ = fmt.Sprint\n\nvar _ = Env{}\n", "", ""),
		own("an embedded type", "", "type env struct{ Env }\n", "env{}.Boot()",
			"harness p -> q: helper env: before env struct{ Env }; after env struct{ Env } (example.com/m/p.Env is "+
				"example.com/m/q.Env)"),
		own("another package's embedded type", r, "type env struct{ r.State }\n", "_ = env{}", ""),
		own("another package's function", r, "func boot() { r.Setup() }\n", "boot()", ""),
		own("nothing", "", "", "", ""),
	})
}

// Two TestMains that read alike, each reading the directory its binary runs in, run the moved test differently.
func TestMoveBetweenTestMainsThatReadTheirDirectoryDiffers(t *testing.T) {
	t.Parallel()
	const r = "\t\"example.com/m/r\"\n"
	read := func(name, imports, decls, body, differs string) mainCase {
		more := ownSetup()
		more["p/mode.txt"], more["q/mode.txt"], more["shared/mode.txt"] = "p", "q", "s"
		return mainCase{name, testMainFile("p", imports, decls, body), testMainFile("q", imports, decls, body), more,
			differs}
	}
	const readsOwn = "harness p -> q: testmain reads p/mode.txt before and q/mode.txt after"
	runMainCases(t, []mainCase{
		read("a file", r, "", "b, _ := os.ReadFile(\"mode.txt\"); r.Mode = string(b)", readsOwn),
		read("a file through a helper", r, "func load(name string) string { b, _ := os.ReadFile(name); return string(b) }\n",
			"r.Mode = load(\"mode.txt\")", readsOwn),
		read("an embedded file", r+"\t_ \"embed\"\n", "//go:embed mode.txt\nvar mode string\n", "r.Mode = mode",
			readsOwn),
		read("the directory's name", r, "", "r.Mode, _ = os.Getwd()", "harness p -> q: testmain calls os.Getwd "+
			"(p/main_test.go:11), whose result depends on the package's directory"),
		read("one file of both", r, "", "b, _ := os.ReadFile(\"../shared/mode.txt\"); r.Mode = string(b)", ""),
	})
	tagged := "//go:build !race\n\n" + testMainFile("p", "", "", "")
	runMainCases(t, []mainCase{{"a build constraint", tagged, testMainFile("q", "", "", ""), ownSetup(),
		"harness p -> q: testmain is built under !race before and none after"}})
}
