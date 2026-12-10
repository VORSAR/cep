package main

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"testing"
)

// The start-up cases move TestA from p to q (harnessMoveSides) beside a package-level variable of p or q that TestA
// never reaches. Check 1 leaves such a variable out when its start-up is effect-free (startup.go's pureFuncs), and
// compares it, naming the first effect, when not.

// stayingVar is a test file of package pkg holding body after its imports.
func stayingVar(pkg, imports, body string) string {
	return "package " + pkg + "\n\n" + imports + "\n" + body
}

func TestMoveLeavingAnEffectFreeBuilderBehindIsEqual(t *testing.T) {
	t.Parallel()
	const builder = "func mk(n int) string { return fmt.Sprintf(\"%d\", n) }\n\nvar data = mk(1)\n"
	for _, file := range []string{"p/data_test.go", "q/data_test.go"} {
		pkg := file[:1] + "_test"
		bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"),
			stayBehindFile, file, stayingVar(pkg, "import \"fmt\"\n", builder))
		if _, differ, refused := harnessLinesOf(t, bc, ac, b, a, helperCopy); len(differ)+len(refused) > 0 {
			t.Errorf("%s: differ %q, refused %q; want neither", file, differ, refused)
		}
	}
}

func TestMoveLeavingAnEffectBehindDiffers(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ imports, body, want string }{
		{"", "var skip bool\n\nfunc configure() bool { skip = true; return true }\n\nvar configured = configure()\n",
			"harness p -> q: helper configured: before configured = configure(); after absent; its start-up writes " +
				"example.com/m/p_test.skip"},
		{"import \"os\"\n", "var setErr = os.Setenv(\"X\", \"1\")\n",
			"harness p -> q: helper setErr: before setErr = os.Setenv(\"X\", \"1\"); after absent; its start-up calls " +
				"os.Setenv"},
		{"import \"os\"\n", "func setenv() error { return os.Setenv(\"X\", \"1\") }\n\nvar setErr = setenv()\n",
			"harness p -> q: helper setErr: before setErr = setenv(); after absent; its start-up calls os.Setenv"},
	} {
		bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"),
			stayBehindFile, "p/data_test.go", stayingVar("p_test", c.imports, c.body))
		if _, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy); !slices.Contains(differ, c.want) {
			t.Errorf("differ %q, want it to hold %q", differ, c.want)
		}
	}
}

func TestMoveLeavingACallOffThePureListBehindNamesTheCall(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ imports, body, want string }{
		{"import \"strings\"\n", "var data = strings.ToUpper(\"x\")\n",
			"harness p -> q: helper data: before data = strings.ToUpper(\"x\"); after absent; its start-up calls " +
				"strings.ToUpper"},
		{"import \"example.com/m/p\"\n", "var data = p.Exported()\n",
			"harness p -> q: helper data: before data = p.Exported(); after absent; its start-up calls " +
				"example.com/m/p.Exported"},
	} {
		bc, ac, b, a := harnessMoveSides(t, moveTestFile("p_test", "1"), moveTestFile("q_test", "1"),
			stayBehindFile, "p/data_test.go", stayingVar("p_test", c.imports, c.body))
		if _, differ, _ := harnessLinesOf(t, bc, ac, b, a, helperCopy); !slices.Equal(differ, []string{c.want}) {
			t.Errorf("differ %q, want %q", differ, c.want)
		}
	}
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
