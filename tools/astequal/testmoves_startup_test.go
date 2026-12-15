package main

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"testing"
)

// The start-up cases move TestA from p to q (harnessMoveSides) beside a package-level variable of p or q that TestA
// never reaches. Check 1 leaves such a variable out, since the start-up precondition refuses it when its start-up has an
// effect.

// stayingVar is a test file of package pkg holding body after its imports.
func stayingVar(pkg, imports, body string) string {
	return "package " + pkg + "\n\n" + imports + "\n" + body
}

func TestMoveLeavingAnEffectFreeBuilderBehindIsEqual(t *testing.T) {
	t.Parallel()
	const builder = "func mk(n int) string { return fmt.Sprintf(\"%d\", n) }\n\nvar data = mk(1)\n"
	var cases []startupCase
	for _, file := range []string{"p/data_test.go", "q/data_test.go"} {
		pkg := file[:1] + "_test"
		bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"),
			stayBehindFile, file, stayingVar(pkg, "import \"fmt\"\n", builder))
		if _, differ, refused := harnessLinesOf(t, bc, ac, b, a, helperCopy); len(differ)+len(refused) > 0 {
			t.Errorf("%s: differ %q, refused %q; want neither", file, differ, refused)
		}
		cases = append(cases, startupCase{name: file, before: b.files, after: a.files})
	}
	wantStartupRefused(t, cases...)
}

func TestMoveLeavingAnEffectBehindIsRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	for _, c := range []struct{ imports, body, name, effect string }{
		{"", "var skip bool\n\nfunc configure() bool { skip = true; return true }\n\nvar configured = configure()\n",
			"configured", "calls example.com/m/p_test.configure: writes example.com/m/p_test.skip"},
		{"import \"os\"\n", "var setErr = os.Setenv(\"X\", \"1\")\n", "setErr", "calls os.Setenv: …"},
		{"import \"os\"\n", "func setenv() error { return os.Setenv(\"X\", \"1\") }\n\nvar setErr = setenv()\n",
			"setErr", "calls example.com/m/p_test.setenv: calls os.Setenv: …"},
	} {
		cases = append(cases, builderCase(c.body, c.imports, c.body, [2]string{c.name, c.effect}))
	}
	wantStartupRefused(t, cases...)
}

// A library function that fills memory through a method of its own local has an effect by the rule, which counts every
// write through a receiver: stricter than needed, and the refusal names the chain of calls.
func TestMoveLeavingALibraryCallThatWritesThroughAReceiverBehindIsRefused(t *testing.T) {
	t.Parallel()
	wantStartupRefused(t, builderCase("strings.ToUpper", "import \"strings\"\n", "var data = strings.ToUpper(\"x\")\n",
		[2]string{"data", "calls strings.ToUpper: …"}))
}

// A call of a production function or of a library function is followed from its source, so a variable only its value
// depends on stays behind.
func TestMoveLeavingACallWithNoEffectBehindIsNotRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	for _, c := range []struct{ imports, body string }{
		{"import \"strings\"\n", "var data = strings.TrimPrefix(\"xy\", \"x\")\n"},
		{"import \"example.com/m/p\"\n", "var data = p.Exported()\n"},
	} {
		cases = append(cases, builderCase(c.body, c.imports, c.body))
	}
	wantStartupRefused(t, cases...)
}

func TestMoveKeepsComparingABuilderTheMovedCodeReaches(t *testing.T) {
	t.Parallel()
	const file = "package p_test\n\nimport \"testing\"\n\nfunc mk() int { return 1 }\n\nvar data = mk()\n\n" +
		"func TestA(t *testing.T) {\n\tif data != 1 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, "p/p.go", moveProd, "p/a_test.go", file), fset)
	if err != nil {
		t.Fatalf("checkSide: %v", err)
	}
	k := newSymbolicKeyer(c, map[string]string{})
	var testA string
	for _, decl := range c.files["p/a_test.go"].Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "TestA" {
			testA = k.key(c.typeInfoOfFile("p/a_test.go").Defs[fn.Name])
		}
	}
	r := rewriteToSymbolicKeys(c, newSymbolicKeyer(c, map[string]string{}), map[string]bool{"p": true})
	defer restoreSpellings(r)
	reached := entryHelpers(r, "p", []string{testA})
	if got := slices.Sorted(maps.Keys(reached.texts)); !slices.Equal(got, []string{"§.data", "§.mk"}) {
		t.Errorf("reached by TestA: helpers %q, want §.data and §.mk", got)
	}
	if unreached := entryHelpers(r, "p", nil); len(unreached.texts) > 0 {
		t.Errorf("reached by nothing: helpers %q, want none", slices.Sorted(maps.Keys(unreached.texts)))
	}
}
