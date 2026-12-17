package main

import "testing"

// With an empty Dir each command lists the directory of the test's own package: q's after the move, p's before it.
func TestMoveGivingACommandNoSureDirectoryIsRefused(t *testing.T) {
	t.Parallel()
	const (
		at     = " (p/a_test.go:"
		cmd    = "\t\"os/exec\"\n"
		unsure = "TestP gives an exec.Cmd a Dir that may be empty or relative" + at
		none   = "TestP makes an exec.Cmd with no Dir" + at
		run    = "\n\t_ = cmd.Run()"
		made   = "cmd := exec.Command(\"ls\")\n\t"
		called = "TestP calls exec.Command" + at
	)
	wantOwnPlaces(t, []ownPlace{
		{"a helper's parameter", cmd, "func run(dir string) {\n\t" + made + "cmd.Dir = dir" + run + "\n}\n\n" + testBody("run(\"\")"),
			"run gives an exec.Cmd a Dir that may be empty or relative" + at, []string{"run"}},
		{"a parameter with a default", cmd, "func run(dir string) {\n\tif dir == \"x\" {\n\t\tdir = \"/\"\n\t}\n\t" + made + "cmd.Dir = dir" +
			run + "\n}\n\n" + testBody("run(\"\")"), "run gives an exec.Cmd a Dir that may be empty or relative" + at, []string{"run"}},
		{"a row's field", cmd, testBody("for _, tc := range []struct{ dir string }{{dir: \"/\"}, {}} {\n\t\t" + made + "cmd.Dir = tc.dir" +
			run + "\n\t}"), unsure, nil},
		{"a list's element", cmd, testBody("for _, dir := range []string{\"/\", \"\"} {\n\t\t" + made + "cmd.Dir = dir" + run + "\n\t}"),
			unsure, nil},
		{"an empty constant", cmd, testBody(made + "cmd.Dir = \"\"" + run), unsure, nil},
		{"a relative constant", cmd, testBody(made + "cmd.Dir = \"sub\"" + run), unsure, nil},
		{"a local that starts empty", cmd, testBody("var dir string\n\tif t.Name() == \"\" {\n\t\tdir = t.TempDir()\n\t}\n\t" + made +
			"cmd.Dir = dir" + run), unsure, nil},
		{"one of several results", cmd + "\t\"os\"\n", testBody("dir, _ := os.MkdirTemp(\"/none\", \"\")\n\t" + made + "cmd.Dir = dir" + run),
			unsure, nil},
		{"a local changed later", cmd, testBody("dir := t.TempDir()\n\tfor range 2 {\n\t\t" + made + "cmd.Dir = dir" + run +
			"\n\t\tdir = \"\"\n\t}"), unsure, nil},
		{"an address", cmd, testBody(made + "cmd.Dir = \"/\"\n\tp := &cmd.Dir\n\t*p = \"\"" + run), unsure, nil},
		{"emptied again", cmd, testBody(made + "cmd.Dir = \"/\"\n\tcmd.Dir = \"\"" + run), unsure, nil},
		{"a literal's empty Dir", cmd, testBody("_ = (&exec.Cmd{Path: \"/bin/ls\", Dir: \"\"}).Run()"), unsure, nil},
		{"a list of literals", cmd, testBody("for _, cmd := range []*exec.Cmd{{Path: \"/bin/ls\"}} {\n\t\t_ = cmd.Run()\n\t}"), none, nil},
		{"new", cmd, testBody("cmd := new(exec.Cmd)\n\tcmd.Path = \"/bin/ls\"" + run), none, nil},
		{"a variable", cmd, testBody("var cmd exec.Cmd\n\tcmd.Path = \"/bin/ls\"" + run), none, nil},
		{"a field", cmd, testBody("var r struct{ exec.Cmd }\n\tr.Path = \"/bin/ls\"\n\t_ = r.Run()"), none, nil},
		{"on one path only", cmd, testBody(made + "if t.Name() == \"\" {\n\t\tcmd.Dir = \"/\"\n\t}" + run), called, nil},
		{"after it ran", cmd, testBody(made + "_ = cmd.Run()\n\tcmd.Dir = \"/\""), called, nil},
		{"a second command", cmd, testBody(made + "cmd.Dir = \"/\"\n\tcmd = exec.Command(\"ls\")" + run), called, nil},
		{"a process", "\t\"os\"\n", testBody("_, _ = os.StartProcess(\"/bin/ls\", nil, &os.ProcAttr{})"), "TestP calls os.StartProcess" + at,
			nil},
	})
}

func TestMoveGivingACommandARealDirectoryIsEqual(t *testing.T) {
	t.Parallel()
	const cmd, run = "\t\"os/exec\"\n", "\n\t_ = cmd.Run()"
	wantOwnPlaces(t, []ownPlace{
		{"a constant", cmd, testBody("cmd := exec.Command(\"ls\")\n\tcmd.Dir = \"/\"" + run), "", nil},
		{"a local", cmd, testBody("dir := t.TempDir()\n\tcmd := exec.CommandContext(t.Context(), \"ls\")\n\tcmd.Env = []string{\"A=b\"}\n\t" +
			"cmd.Dir = dir" + run), "", nil},
		{"a joined path", cmd + "\t\"path/filepath\"\n", testBody("var cmd = exec.Command(\"ls\")\n\t" +
			"cmd.Dir = filepath.Join(t.TempDir(), \"sub\")" + run), "", nil},
		{"a pointer handed on", cmd, "func run(cmd *exec.Cmd) { _ = cmd.Run() }\n\n" + testBody("cmd := exec.Command(\"ls\")\n\t"+
			"cmd.Dir = t.TempDir()\n\trun(cmd)"), "", []string{"run"}},
	})
}
