package main

import (
	"go/token"
	"slices"
	"strings"
	"testing"
)

// harnessSides rewrites one side of files and returns H of each of dirs.
func harnessSides(t *testing.T, dirs []string, files ...string) []harness {
	t.Helper()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, files...), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	compared := map[string]bool{}
	for _, d := range dirs {
		compared[d] = true
	}
	r := rewriteToSymbolicKeys(c, newSymbolicKeyer(c, map[string]string{}), compared)
	var hs []harness
	for _, d := range dirs {
		hs = append(hs, harnessOf(r, d))
	}
	return hs
}

func TestHarnessOfTwoPackagesPrintsOneTestMainText(t *testing.T) {
	t.Parallel()
	const testMain = "\nimport \"testing\"\n\n// TestMain runs the tests.\nfunc TestMain(m *testing.M) { m.Run() }\n"
	hs := harnessSides(t, []string{"a", "b"}, "a/a.go", "package a\n", "a/main_test.go", "package a_test\n"+testMain,
		"b/main_test.go", "package b\n"+strings.Replace(testMain, "runs", "starts", 1), "c/c_test.go",
		"package c\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {}\n")
	if hs[0].testmain == "absent" || hs[0].testmain != hs[1].testmain {
		t.Fatalf("testmain a %q, b %q; want one text", hs[0].testmain, hs[1].testmain)
	}
	if !strings.Contains(hs[0].testmain, "§.TestMain#m@1") || strings.Contains(hs[0].testmain, "example.com/m/a") {
		t.Fatalf("testmain %q: want the parameter's key package-relative, §.TestMain#m@1", hs[0].testmain)
	}
	if c := harnessSides(t, []string{"c"}, "c/c_test.go",
		"package c\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {}\n"); c[0].testmain != "absent" {
		t.Fatalf("testmain of a package without one: %q, want absent", c[0].testmain)
	}
}

func TestHarnessHoldsInitsBlankVarsAndFlags(t *testing.T) {
	t.Parallel()
	hs := harnessSides(t, []string{"p"}, "p/p_test.go", `package p

import (
	"flag"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the goldens")

var _ = fmt()

var name string

func fmt() int { return 1 }

func init() { flag.StringVar(&name, "name", "x", "the name") }

func TestP(t *testing.T) {}
`)
	h := hs[0]
	if h.testmain != "absent" || len(h.inits) != 1 || len(h.blanks) != 1 {
		t.Fatalf("harness %+v: want no TestMain, one init, one blank var", h)
	}
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range h.flags {
			if !yield(k) {
				return
			}
		}
	})
	if !slices.Equal(keys, []string{"§.name", "§.update"}) {
		t.Fatalf("flags %q, want §.name and §.update", keys)
	}
	if !strings.Contains(h.flags["§.update"], `"\"update\""`) {
		t.Fatalf("flag update's text %q: want its flag name", h.flags["§.update"])
	}
}

func TestPackageRelativeReplacesOnlyTheKeysOfThePackage(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ text, want string }{
		{"example.com/m/p.TestA#t@1", "§.TestA#t@1"},
		{"(example.com/m/p_test.fcNew x)", "(§.fcNew x)"},
		{"example.com/m/p2.X example.com/m/q/example.com/m/p.Y", "example.com/m/p2.X example.com/m/q/example.com/m/p.Y"},
		{"example.com/m/p", "example.com/m/p"},
	} {
		if got := packageRelative(c.text, "example.com/m/p"); got != c.want {
			t.Errorf("packageRelative(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}
