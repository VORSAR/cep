package main

import "testing"

// Each reads p's directory before the move and q's after it, or the name of the test binary.
func TestMoveReadingItsPlaceByAnotherFunctionIsRefused(t *testing.T) {
	t.Parallel()
	const at = " (p/a_test.go:"
	wantOwnPlaces(t, []ownPlace{
		{"syscall.Getwd", "\t\"syscall\"\n", testBody("_, _ = syscall.Getwd()"), "TestP calls syscall.Getwd" + at, nil},
		{"syscall.Open", "\t\"syscall\"\n", testBody("_, _ = syscall.Open(\"sub\", 0, 0)"), "TestP calls syscall.Open" + at, nil},
		{"os.Environ", "\t\"os\"\n", testBody("_ = os.Environ()"), "TestP calls os.Environ" + at, nil},
		{"os.LookupEnv", "\t\"os\"\n\t\"strings\"\n", testBody("_, _ = os.LookupEnv(strings.ToUpper(\"pwd\"))"),
			"TestP calls os.LookupEnv with a name that is no constant" + at, nil},
		{"os.Getenv in a loop", "\t\"os\"\n", testBody("for _, b := range []string{\"P\"} {\n\t\t_ = os.Getenv(b + \"WD\")\n\t}"),
			"TestP calls os.Getenv with a name that is no constant" + at, nil},
		{"os.Getenv's value", "\t\"os\"\n", testBody("_ = os.Expand(\"$P\"+\"W\", os.Getenv)"), "TestP uses os.Getenv" + at, nil},
		{"os.ExpandEnv", "\t\"os\"\n", testBody("_ = os.ExpandEnv(\"$P\" + t.Name())"),
			"TestP calls os.ExpandEnv with a name that is no constant" + at, nil},
		{"a process's own files", "\t\"os\"\n", testBody("_, _ = os.Readlink(\"/proc/self/cwd\")"),
			"TestP reads a process's own files" + at, nil},
		{"a listing of a cleaned parameter", "\t\"os\"\n\t\"path/filepath\"\n", "func ls(dir string) { _, _ = os.ReadDir(filepath.Clean(dir)) }\n\n" +
			testBody("ls(\"\")"), "ls calls os.ReadDir on a path that may be its own directory" + at, []string{"ls"}},
		{"a pattern beside a field's file", "\t\"path/filepath\"\n", testBody("var c struct{ file string }\n\troot := filepath.Dir(c.file)\n\t" +
			"_, _ = filepath.Glob(root + \"/x\")"), "TestP calls path/filepath.Glob on a path that may be its own directory" + at, nil},
		{"pprof.Profiles", "\t\"runtime/pprof\"\n", testBody("_ = pprof.Profiles()"), "TestP reads pprof.Profiles" + at, nil},
		{"a trace", "\t\"io\"\n\t\"runtime/trace\"\n", testBody("_ = trace.Start(io.Discard)"), "TestP reads trace.Start" + at, nil},
		{"a profile's text", "\t\"io\"\n\t\"runtime/pprof\"\n", testBody("_ = pprof.NewProfile(\"x\").WriteTo(io.Discard, 1)"),
			"TestP reads pprof.WriteTo" + at, nil},
	})
}

func TestMoveOpeningAPathByAnotherFunctionDiffers(t *testing.T) {
	t.Parallel()
	const differs = "q/q_test.TestP differs from p/p_test.TestP moved"
	walk := func(root string) string {
		return testBody("_ = filepath.WalkDir(" + root + ", func(string, fs.DirEntry, error) error { return nil })")
	}
	const files = "\t\"io/fs\"\n\t\"path/filepath\"\n"
	wantOwnPlaces(t, []ownPlace{
		{"os.OpenRoot", "\t\"os\"\n", testBody("_, _ = os.OpenRoot(\"sub\")"), differs, nil},
		{"os.Create", "\t\"os\"\n", testBody("_, _ = os.Create(\"out.txt\")"), differs, nil},
		{"os.WriteFile", "\t\"os\"\n", testBody("_ = os.WriteFile(\"out.txt\", nil, 0)"), differs, nil},
		{"os.Readlink", "\t\"os\"\n", testBody("_, _ = os.Readlink(\"link\")"), differs, nil},
		{"os.Rename's target", "\t\"os\"\n", testBody("_ = os.Rename(\"/none\", \"out.txt\")"), differs, nil},
		{"template.ParseFiles", "\t\"text/template\"\n", testBody("_, _ = template.ParseFiles(\"/none\", \"x.tmpl\")"), differs, nil},
		{"a template's ParseGlob", "\t\"text/template\"\n", testBody("_, _ = template.New(\"x\").ParseGlob(\"*.tmpl\")"), differs, nil},
		{"a walk of nothing cleaned", files, walk("filepath.Clean(\"\")"), differs, nil},
		{"a walk of a file's directory", files, walk("filepath.Dir(\"p.go\")"), differs, nil},
		{"a walk of an unset root cleaned", files, testBody("var root string\n\t_ = filepath.WalkDir(filepath.Clean(root), " +
			"func(string, fs.DirEntry, error) error { return nil })"), differs, nil},
		{"a joined name", "\t\"os\"\n\t\"path/filepath\"\n", testBody("name := filepath.Join(\"\", \"bad.txt\")\n\t_, _ = os.Open(name)"),
			differs, nil},
	})
}

func TestMoveUsingFilesOfItsOwnIsEqual(t *testing.T) {
	t.Parallel()
	wantOwnPlaces(t, []ownPlace{
		{"a new root", "\t\"os\"\n", testBody("root, _ := os.OpenRoot(t.TempDir())\n\t_ = root.WriteFile(\"x.txt\", nil, 0o600)\n\t" +
			"_, _ = root.Open(\"x.txt\")"), "", nil},
		{"a new file", "\t\"os\"\n\t\"path/filepath\"\n", testBody("name := filepath.Join(t.TempDir(), \"x.txt\")\n\t" +
			"_ = os.MkdirAll(filepath.Dir(name), 0o750)\n\t_ = os.WriteFile(name, nil, 0o600)\n\t_ = os.Rename(name, name+\".bak\")"), "", nil},
		{"a listing beside a new file", "\t\"os\"\n\t\"path/filepath\"\n", testBody("name := filepath.Join(t.TempDir(), \"x.txt\")\n\t" +
			"_, _ = os.ReadDir(filepath.Dir(name))"), "", nil},
		{"a temporary directory", "\t\"os\"\n", testBody("dir, _ := os.MkdirTemp(\"\", \"x\")\n\t_ = os.RemoveAll(dir)"), "", nil},
		{"a named variable", "\t\"os\"\n\t\"syscall\"\n", testBody("_, _ = os.LookupEnv(\"HOME\")\n\t_, _ = syscall.Getenv(\"HOME\")"), "", nil},
		{"a template's text", "\t\"text/template\"\n", testBody("_, _ = template.New(\"x\").Parse(\"{{.}}\")"), "", nil},
	})
}
