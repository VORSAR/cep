package main

import (
	"slices"
	"strings"
	"testing"
)

// ownPlace is one move of a test that reads, or does not read, its own directory or name; want is the start of the one
// line that says so, "" when the move is equal.
type ownPlace struct {
	name, imports, body, want string
	decls                     []string
}

// wantOwnPlaces moves each case's declarations as they are and checks its lines: every one starts with want, after the
// place of the declaration for a refusal.
func wantOwnPlaces(t *testing.T, cases []ownPlace) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines := namesMove(t, c.imports, c.body, append([]string{"TestP"}, c.decls...)...)
			found := slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, c.want) })
			if c.want == "" && len(lines) > 0 || c.want != "" && !found {
				t.Errorf("lines %q, want one holding %q, or none for none", lines, c.want)
			}
		})
	}
}

// Moved as it is, the code opens another directory's file: p.go is p's, and q has none.
func TestMoveReadingAFileOfItsDirectoryDiffers(t *testing.T) {
	t.Parallel()
	const differs = "q/q_test.TestP differs from p/p_test.TestP moved"
	wantOwnPlaces(t, []ownPlace{
		{"go/parser's file", "\t\"go/parser\"\n\t\"go/token\"\n", testBody(
			"_, _ = parser.ParseFile(token.NewFileSet(), \"p.go\", nil, 0)"), differs, nil},
		{"go/parser's directory", "\t\"go/parser\"\n\t\"go/token\"\n", testBody(
			"_, _ = parser.ParseDir(token.NewFileSet(), \"sub\", nil, 0)"), differs, nil},
		{"a pattern", "\t\"path/filepath\"\n", testBody("_, _ = filepath.Glob(\"*.go\")"), differs, nil},
		{"os.OpenFile", "\t\"os\"\n", testBody("_, _ = os.OpenFile(\"p.go\", os.O_RDONLY, 0)"), differs, nil},
		{"a constant", "\t\"os\"\n", "const name = \"p.go\"\n\n" + testBody("_, _ = os.ReadFile(name)"), differs,
			[]string{"name"}},
		{"a package variable", "\t\"os\"\n", "var name = \"p.go\"\n\n" + testBody("_, _ = os.ReadFile(name)"),
			"q/q_test.name differs from p/p_test.name moved", []string{"name"}},
		{"a local", "\t\"os\"\n", testBody("name := \"p.go\"\n\t_, _ = os.ReadFile(name)"), differs, nil},
		{"a table", "\t\"os\"\n", testBody("for _, name := range []string{\"p.go\"} {\n\t\t_, _ = os.ReadFile(name)\n\t}"),
			differs, nil},
		{"a pattern in a local", "\t\"path/filepath\"\n", testBody("every := \"*.go\"\n\t_, _ = filepath.Glob(every)"),
			differs, nil},
		{"a reader's value", "\t\"os\"\n", testBody("read := os.ReadFile\n\t_, _ = read(\"p.go\")"), differs, nil},
	})
}

// A command runs in the directory of the code that starts it, unless it is given another.
func TestMoveReadingItsDirectoryAnotherWayIsRefused(t *testing.T) {
	t.Parallel()
	const at = " (p/a_test.go:"
	wantOwnPlaces(t, []ownPlace{
		{"a command", "\t\"os/exec\"\n", testBody("_, _ = exec.Command(\"go\", \"list\").Output()"),
			"TestP calls exec.Command" + at, nil},
		{"a command in a local", "\t\"os/exec\"\n", testBody("cmd := exec.CommandContext(t.Context(), \"go\", \"list\")\n\t" +
			"_ = cmd.Run()"), "TestP calls exec.CommandContext" + at, nil},
		{"a command's value", "\t\"os/exec\"\n", testBody("run := exec.Command\n\t_ = run(\"go\").Run()"),
			"TestP uses exec.Command" + at, nil},
		{"a Cmd with no Dir", "\t\"os/exec\"\n", testBody("_ = (&exec.Cmd{Path: \"/bin/ls\"}).Run()"),
			"TestP makes an exec.Cmd with no Dir" + at, nil},
		{"a Caller's value", "\t\"runtime\"\n", testBody("f := runtime.Caller\n\t_, _, _, _ = f(0)"),
			"TestP uses runtime.Caller" + at, nil},
		{"PWD", "\t\"os\"\n", testBody("_ = os.Getenv(\"PWD\")"), "TestP reads the variable PWD" + at, nil},
		{"PWD through a constant", "\t\"os\"\n", "const key = \"PW\" + \"D\"\n\n" + testBody("_, _ = os.LookupEnv(key)"),
			"TestP reads the variable PWD" + at, []string{"key"}},
		{"PWD expanded", "\t\"os\"\n", testBody("_ = os.ExpandEnv(\"${PWD}/x\")"), "TestP reads the variable PWD" + at, nil},
	})
}

// The same readers of what no move changes.
func TestMoveReadingNothingOfItsDirectoryIsEqual(t *testing.T) {
	t.Parallel()
	wantOwnPlaces(t, []ownPlace{
		{"parsed text", "\t\"go/parser\"\n\t\"go/token\"\n", testBody(
			"_, _ = parser.ParseFile(token.NewFileSet(), \"p.go\", \"package p\", 0)"), "", nil},
		{"an absolute path", "\t\"os\"\n", testBody("_, _ = os.ReadFile(\"/etc/hosts\")"), "", nil},
		{"a file of its own", "\t\"os\"\n\t\"path/filepath\"\n", testBody("name := filepath.Join(t.TempDir(), \"x.txt\")\n\t" +
			"_, _ = os.ReadFile(name)"), "", nil},
		{"a command given its directory", "\t\"os/exec\"\n", testBody("cmd := exec.Command(\"go\", \"list\")\n\t" +
			"cmd.Dir = t.TempDir()\n\t_ = cmd.Run()"), "", nil},
		{"a Cmd given its directory", "\t\"os/exec\"\n", testBody("_ = (&exec.Cmd{Path: \"/bin/ls\", Dir: t.TempDir()}).Run()"),
			"", nil},
		{"another variable", "\t\"os\"\n", testBody("_ = os.Getenv(\"HOME\")"), "", nil},
		{"a name no code opens", "\t\"strings\"\n", testBody("_ = strings.ToUpper(\"p.go\")"), "", nil},
	})
}

// A template's printf and a spelled name both hold the package's name for a type that moves.
func TestMoveHoldingItsTypesNameIsRefused(t *testing.T) {
	t.Parallel()
	const fake = "type fake struct{ n int }\n\n"
	wantOwnPlaces(t, []ownPlace{
		{"a template's %T", "\t\"text/template\"\n", fake + testBody("_ = template.Must(template.New(\"x\").Parse("+
			"`{{printf \"%T\" .}}`)).Execute(nil, fake{})"), "TestP reads a template's printf of a type (p/a_test.go:",
			[]string{"fake"}},
		{"its qualified name", "\t\"encoding/json\"\n\t\"strings\"\n", fake + testBody("err := json.Unmarshal(nil, &fake{})\n\t"+
			"_ = strings.Contains(err.Error(), \"value of type p_test.fake\")"), "TestP reads the name p_test.fake (p/a_test.go:",
			[]string{"fake"}},
		{"a template with no type", "\t\"text/template\"\n", fake + testBody("_ = template.Must(template.New(\"x\").Parse("+
			"`{{printf \"%d\" .}}`)).Execute(nil, fake{}.n)"), "", []string{"fake"}},
		{"a longer name", "", fake + testBody("_, _ = fake{}, \"p_test.faked\""), "", []string{"fake"}},
	})
}
