package main

import (
	"slices"
	"testing"
)

// leakMain is a TestMain file of package pkg that fails the binary when leaks, whose body is leaks, reports true.
func leakMain(pkg, leaks string) string {
	return "package " + pkg + "\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nvar leaked int\n\nfunc leaks() bool { " + leaks +
		" }\n\nfunc TestMain(m *testing.M) {\n\tcode := m.Run()\n\tif code == 0 && leaks() {\n\t\tcode = 1\n\t}\n" +
		"\tos.Exit(code)\n}\n"
}

func TestMoveBetweenTestMainsWhoseHelpersDifferDiffers(t *testing.T) {
	t.Parallel()
	bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"p/main_test.go", leakMain("p_test", "return leaked != 0"), "q/main_test.go", leakMain("q_test", "return false"))
	_, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy)
	want := "harness p -> q: helper leaks: before func leaks() bool { return leaked != 0 }; after func leaks() bool " +
		"{ return false }"
	if !slices.Contains(differ, want) {
		t.Fatalf("differ %q, want it to hold %q", differ, want)
	}
	bc, ac, b, a = harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"), stayBehindFile,
		"p/main_test.go", leakMain("p_test", "return leaked != 0"), "q/main_test.go",
		leakMain("q_test", "return leaked != 0"))
	if _, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy); len(differ) > 0 {
		t.Fatalf("equal helpers: differ %q, want none", differ)
	}
}
