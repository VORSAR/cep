package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// namesMove moves every declaration of p/a_test.go (package p_test: the imports, then body) that decls names to q, as it
// is, and returns the move's lines that differ or are refused.
func namesMove(t *testing.T, imports, body string, decls ...string) []string {
	t.Helper()
	file := func(pkg string) string {
		return "package " + pkg + "\n\nimport (\n\t\"testing\"\n" + imports + ")\n\n" + body
	}
	fset := token.NewFileSet()
	b := module(t, fset, "p/p.go", moveProd, "p/a_test.go", file("p_test"))
	a := module(t, fset, "p/p.go", moveProd, "q/a_test.go", file("q_test"))
	b.changed = []string{"p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	bc, err := checkSide(b, fset)
	if err != nil {
		t.Fatalf("checkSide before: %v", err)
	}
	ac, err := checkSide(a, fset)
	if err != nil {
		t.Fatalf("checkSide after: %v", err)
	}
	mv := testMove{from: "p", to: "q"}
	for _, d := range decls {
		mv.decls = append(mv.decls, "p/p_test."+d)
	}
	_, _, differ, refused := proveTestMoves(bc, ac, b, a, &renameMap{schema: 2, moves: []testMove{mv}})
	return slices.Concat(differ, refused)
}

// testBody is TestP holding stmts.
func testBody(stmts string) string { return "func TestP(t *testing.T) {\n\t" + stmts + "\n}\n" }

// wantNameRefused fails t unless the move is refused for what alone, read by the declaration decl, the first of decls
// being index 0.
func wantNameRefused(t *testing.T, lines []string, what string) {
	t.Helper()
	const rule = ", which names the test binary or the package it runs in"
	if len(lines) == 0 || slices.ContainsFunc(lines, func(l string) bool {
		return !strings.Contains(l, " reads "+what+" (p/a_test.go:") || !strings.HasSuffix(l, rule)
	}) {
		t.Errorf("lines %q, want only refusals of %s", lines, what)
	}
}

// Run with go test, a test that wants os.Args[0] to end in p.test passes before the move and fails in q.
func TestMoveReadingTheBinarysOwnNameIsRefused(t *testing.T) {
	t.Parallel()
	const helper = "func self() string { return os.Args[0] }\n\n"
	for _, c := range []struct {
		name, imports, body, what string
		decls                     []string
	}{
		{"the test", "\t\"os\"\n", testBody("_ = os.Args[0]"), "os.Args", []string{"TestP"}},
		{"a moved helper", "\t\"os\"\n", helper + testBody("_ = self()"), "os.Args", []string{"TestP", "self"}},
		{"a moved variable", "\t\"os\"\n", "var name = os.Args[0]\n\n" + testBody("_ = name"), "os.Args",
			[]string{"TestP", "name"}},
		{"every argument", "\t\"os\"\n", testBody("for _, a := range os.Args {\n\t\tt.Log(a)\n\t}"), "os.Args",
			[]string{"TestP"}},
		{"a saved copy that is read", "\t\"os\"\n", testBody("old := os.Args\n\tdefer func() { os.Args = old }()\n\t" +
			"os.Args = []string{old[0]}"), "os.Args", []string{"TestP"}},
		{"an element set", "\t\"os\"\n", testBody("os.Args[0] = \"cmd\""), "os.Args", []string{"TestP"}},
		{"arguments made from its own", "\t\"os\"\n", testBody("os.Args = append(os.Args[:1], \"-x\")"), "os.Args",
			[]string{"TestP"}},
		{"its address", "\t\"os\"\n", testBody("_ = &os.Args"), "os.Args", []string{"TestP"}},
		{"a dot import", "\t. \"os\"\n", testBody("_ = Args[0]"), "os.Args", []string{"TestP"}},
		{"os.Executable", "\t\"os\"\n", testBody("_, _ = os.Executable()"), "os.Executable", []string{"TestP"}},
		{"a function value", "\t\"os\"\n", testBody("self := os.Executable\n\t_, _ = self()"), "os.Executable",
			[]string{"TestP"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantNameRefused(t, namesMove(t, c.imports, c.body, c.decls...), c.what)
		})
	}
}

// The rest of the family: a function's name by its address, a stack's text, the binary's build information and flag
// set, a log line's file, and what the testing package keeps per package.
func TestMoveReadingAnotherNameOfItsBinaryOrPackageIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ imports, stmts, what string }{
		{"\t\"reflect\"\n\t\"runtime\"\n", "_ = runtime.FuncForPC(reflect.ValueOf(TestP).Pointer()).Name()", "runtime.FuncForPC"},
		{"\t\"runtime\"\n", "_ = runtime.CallersFrames(nil)", "runtime.CallersFrames"},
		{"\t\"runtime\"\n", "_ = runtime.Stack(make([]byte, 64), false)", "runtime.Stack"},
		{"\t\"runtime/debug\"\n", "_ = debug.Stack()", "debug.Stack"},
		{"\t\"runtime/debug\"\n", "debug.PrintStack()", "debug.PrintStack"},
		{"\t\"runtime/debug\"\n", "_, _ = debug.ReadBuildInfo()", "debug.ReadBuildInfo"},
		{"\t\"runtime/pprof\"\n", "_ = pprof.Lookup(\"goroutine\")", "pprof.Lookup"},
		{"\t\"flag\"\n", "_ = flag.CommandLine.Name()", "flag.CommandLine"},
		{"\t\"flag\"\n", "fs := flag.CommandLine\n\t_ = fs.Name()", "flag.CommandLine"},
		{"\t\"flag\"\n", "flag.Usage()", "flag.Usage"},
		{"\t\"io\"\n\t\"log\"\n", "_ = log.New(io.Discard, \"\", log.Lshortfile)", "log.Lshortfile"},
		{"\t\"log/slog\"\n", "_ = slog.HandlerOptions{AddSource: true}", "slog.AddSource"},
		{"", "_ = testing.Coverage()", "testing.Coverage"},
		{"", "_ = t.ArtifactDir()", "testing.ArtifactDir"},
	} {
		t.Run(c.stmts, func(t *testing.T) {
			t.Parallel()
			wantNameRefused(t, namesMove(t, c.imports, testBody(c.stmts), "TestP"), c.what)
		})
	}
}

// A type a test file declares takes another package's name with the move, so text that spells it changes. The check of
// names fmt and reflect read is the rename proof's; a move has its own.
func TestMoveSpellingATypeItTakesWithItIsRefused(t *testing.T) {
	t.Parallel()
	const fake = "type fake struct{ n int }\n\n"
	for _, c := range []struct {
		name, imports, body, what string
		decls                     []string
	}{
		{"%T", "\t\"fmt\"\n", fake + testBody("_ = fmt.Sprintf(\"%T\", fake{})"), "fmt.Sprintf", []string{"TestP", "fake"}},
		{"%#v of a slice", "\t\"fmt\"\n", fake + testBody("_ = fmt.Sprintf(\"%#v\", []fake{{1}})"), "fmt.Sprintf",
			[]string{"TestP", "fake"}},
		{"%T of a struct literal's field", "\t\"fmt\"\n", fake + testBody("_ = fmt.Sprintf(\"%T\", struct{ f *fake }{})"),
			"fmt.Sprintf", []string{"TestP", "fake"}},
		{"%T of a library type's argument", "\t\"fmt\"\n\t\"iter\"\n", fake +
			testBody("_ = fmt.Sprintf(\"%T\", iter.Seq[fake](nil))"), "fmt.Sprintf", []string{"TestP", "fake"}},
		{"%T of an interface", "\t\"fmt\"\n", fake + testBody("var v any = fake{}\n\t_ = fmt.Sprintf(\"%T\", v)"),
			"fmt.Sprintf", []string{"TestP", "fake"}},
		{"a local type", "\t\"fmt\"\n", testBody("type local struct{}\n\t_ = fmt.Sprintf(\"%T\", local{})"), "fmt.Sprintf",
			[]string{"TestP"}},
		{"a format that is no constant", "\t\"fmt\"\n", fake + testBody("verb := \"%T\"\n\t_ = fmt.Sprintf(verb, fake{})"),
			"fmt.Sprintf", []string{"TestP", "fake"}},
		{"a printed reflect.Type", "\t\"fmt\"\n\t\"reflect\"\n", fake + testBody("_ = fmt.Sprint(reflect.TypeOf(fake{}))"),
			"fmt.Sprint", []string{"TestP", "fake"}},
		{"Type.String", "\t\"reflect\"\n", fake + testBody("_ = reflect.TypeOf(fake{}).String()"), "reflect.String",
			[]string{"TestP", "fake"}},
		{"Type.PkgPath", "\t\"reflect\"\n", fake + testBody("_ = reflect.TypeOf(fake{}).PkgPath()"), "reflect.PkgPath",
			[]string{"TestP", "fake"}},
		{"an instantiated type's Name", "\t\"reflect\"\n", "type box[T any] struct{ v T }\n\n" + fake +
			testBody("_ = reflect.TypeOf(box[fake]{}).Name()"), "reflect.Name", []string{"TestP", "fake", "box"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			wantNameRefused(t, namesMove(t, c.imports, c.body, c.decls...), c.what)
		})
	}
}

// What a move may take along: os.Args replaced for the code under test and put back, or discarded; a flag registered on
// flag.CommandLine; a private flag set's usage; a failure's text, which no passing test reads; a type's name with no
// package in it, or one that stays in its package; and what is the same in every test binary.
func TestMoveReadingNothingOfItsBinarysNameIsEqual(t *testing.T) {
	t.Parallel()
	const fake = "type fake struct{ n int }\n\n"
	for _, c := range []struct {
		name, imports, body string
		decls               []string
	}{
		{"os.Args set", "\t\"os\"\n", testBody("os.Args = []string{\"cmd\", \"-x\"}"), []string{"TestP"}},
		{"os.Args put back", "\t\"os\"\n", testBody("old := os.Args\n\tdefer func() { os.Args = old }()\n\t" +
			"os.Args = []string{\"cmd\"}"), []string{"TestP"}},
		{"os.Args discarded", "\t\"os\"\n", testBody("_, _ = os.Args, t"), []string{"TestP"}},
		{"a registered flag", "\t\"flag\"\n", "var n = flag.CommandLine.Bool(\"n\", false, \"usage\")\n\n" + testBody("_ = *n"),
			[]string{"TestP", "n"}},
		{"a private flag set", "\t\"flag\"\n", testBody("fs := flag.NewFlagSet(\"x\", flag.ContinueOnError)\n\t" +
			"fs.Usage = func() {}\n\t_ = fs.Name()"), []string{"TestP"}},
		{"a failure's text", "", fake + testBody("if f := (fake{}); f.n != 0 {\n\t\tt.Errorf(\"%T %#v\", f, f)\n\t}"),
			[]string{"TestP", "fake"}},
		{"%v and %+v", "\t\"fmt\"\n", fake + testBody("_ = fmt.Sprintf(\"%v %+v\", fake{}, fake{})"), []string{"TestP", "fake"}},
		{"%T of a library type", "\t\"fmt\"\n\t\"time\"\n", fake + testBody("_, _ = fake{}, fmt.Sprintf(\"%T\", time.Second)"),
			[]string{"TestP", "fake"}},
		{"a reflect.Type with no test type about", "\t\"reflect\"\n", testBody("_ = reflect.TypeOf(0).String()"), []string{"TestP"}},
		{"the test's own name", "", testBody("_, _, _ = t.Name(), testing.Testing(), testing.CoverMode()"), []string{"TestP"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if lines := namesMove(t, c.imports, c.body, c.decls...); len(lines) > 0 {
				t.Errorf("lines %q, want none", lines)
			}
		})
	}
}

// A test that stays may read os.Args: its binary does not change.
func TestMoveBesideAStayingTestThatReadsOsArgsIsEqual(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"p/args_test.go", "package p_test\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestArgs(t *testing.T) { _ = os.Args[0] }\n")
	if _, _, differ, refused := proveTestMoves(bc, ac, b, a, testAMove(nil, helperCopy)); len(differ)+len(refused) > 0 {
		t.Errorf("differ %q, refused %q; want neither", differ, refused)
	}
}
