package main

import (
	"strings"
	"testing"
)

// harnessUserFile is package p's test file: setup, which returns first, reached from root (one line, line 14), then
// TestA failing with message and TestB.
func harnessUserFile(first, root, message string) string {
	return "package p\n\nimport \"testing\"\n\nvar leaked int\n\nfunc setup() int {\n\tif leaked != 0 {\n\t\treturn " +
		first + "\n\t}\n\treturn 0\n}\n\n" + root + "\n\nfunc TestA(t *testing.T) {\n\tt.Fatal(\"" + message +
		"\")\n}\n\nfunc TestB(t *testing.T) {}\n"
}

func TestHelperTheHarnessReachesDiffersInABodyChange(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ root, at string }{
		{"func TestMain(m *testing.M) { _ = m.Run() + setup() }", "TestMain (p/a_test.go:14)"},
		{"func init() { _ = setup() }", "init (p/a_test.go:14)"},
		{"var _ = setup()", "a package-level var's initialiser (p/a_test.go:14)"},
		{"var configured = setup()", "a package-level var's initialiser (p/a_test.go:14)"},
	} {
		o := bodyChange(t, changedMap(changedEntry(testAID)), harnessUserFile("1", c.root, "a"),
			harnessUserFile("0", c.root, "a2"))
		want := "p [test]: func example.com/m/p.setup differs and is used by " + c.at +
			"; a body change keeps the harness"
		if exitOf(o) != 1 || !strings.Contains(strings.Join(o.differ, "\n"), want) {
			t.Errorf("%s: exit %d, refused %q, differ %q; want 1 with %q", c.root, exitOf(o), o.refused, o.differ, want)
		}
		if o := bodyChange(t, changedMap(changedEntry(testAID)), harnessUserFile("1", c.root, "a"),
			harnessUserFile("1", c.root, "a2")); exitOf(o) != 0 {
			t.Errorf("%s with setup unchanged: exit %d, refused %q, differ %q; want 0", c.root, exitOf(o), o.refused,
				o.differ)
		}
	}
}

func TestListedTestAnUnlistedTestCallsDiffers(t *testing.T) {
	t.Parallel()
	file := func(second string) string {
		return testFile("\nfunc TestA(t *testing.T) {\n\tif 1+1 != 2 {\n\t\tt.Fatal(\"a\")\n\t}\n" + second +
			"}\n\nfunc TestB(t *testing.T) { TestA(t) }\n")
	}
	o := bodyChange(t, changedMap(changedEntry(testAID)), file("\tif 2+2 != 4 {\n\t\tt.Fatal(\"b\")\n\t}\n"), file(""))
	want := "go:example.com/m/p.TestB (p/a_test.go:"
	if exitOf(o) != 1 || !strings.Contains(strings.Join(o.differ, "\n"), want) {
		t.Fatalf("exit %d, refused %q, differ %q; want 1 naming %s…", exitOf(o), o.refused, o.differ, want)
	}
}
