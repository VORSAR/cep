package main

import "testing"

// The order-free cases split package p's a_test.go into a_test.go and z_test.go, moving one variable into z_test.go
// so it initialises after the variables a_test.go keeps. A variable whose start-up has no effect and reads no
// package-level variable (initialiserReads.orderFree) gives the same value at any place in the order; any other keeps its
// place.

// orderSplitCase is the split with vars before in a_test.go (imports beside testing), kept left in a_test.go and moved
// placed in z_test.go after (movedImport its import).
func orderSplitCase(imports, movedImport, vars, kept, moved string) reshapeCase {
	header := func(extra string) string {
		if extra == "" {
			return reshapeHeader
		}
		return "package p\n\nimport (\n\t\"" + extra + "\"\n\t\"testing\"\n)\n"
	}
	zHeader := "package p\n"
	if movedImport != "" {
		zHeader += "\nimport \"" + movedImport + "\"\n"
	}
	return reshapeCase{
		entry:  testReshape{dir: "p", from: []string{"a_test.go"}, to: []string{"a_test.go", "z_test.go"}},
		before: []string{"p/p.go", reshapeProduction, "p/a_test.go", header(imports) + reshapeHelperAndA + vars},
		after: []string{"p/p.go", reshapeProduction, "p/a_test.go", header(imports) + reshapeHelperAndA + kept,
			"p/z_test.go", zHeader + moved},
	}
}

func TestReshapeReorderingOrderFreeVariablesIsEqual(t *testing.T) {
	t.Parallel()
	first, second := "\nvar first = strings.Repeat(\"a\", 2)\n", "\nvar second = strings.Repeat(\"b\", 2)\n"
	wantReshapeExit(t, orderSplitCase("strings", "strings", first+second, second, first).run(t), 0)
}

// An imported package has set its variables before any of this package's initialises, and no start-up writes another
// package's: a read of one gives the same value at any place.
func TestReshapeReorderingVariablesThatReadAnImportedVariableIsEqual(t *testing.T) {
	t.Parallel()
	first := "\nvar first = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)\n"
	second := "\nvar second = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)\n"
	wantReshapeExit(t, orderSplitCase("time", "time", first+second, second, first).run(t), 0)
}

func TestReshapeReorderingVariablesThatReadAVariableIsRefused(t *testing.T) {
	t.Parallel()
	const base = "\nvar base = strings.Repeat(\"y\", 2)\n"
	left, right := "\nvar left = base + \"l\"\n", "\nvar right = base + \"r\"\n"
	wantReshapeExit(t, orderSplitCase("strings", "", base+left+right, base+right, left).run(t), 2, initOrderRefusalP)
}

// wantSplitRefused fails t unless the start-up precondition refuses first and second, which the split reorders, for
// effect at both sides.
func wantSplitRefused(t *testing.T, r reshapeCase, effect string) {
	t.Helper()
	wantStartupRefused(t, startupCase{"the split", src(r.before...), src(r.after...), []string{
		effectOf("before", "p/a_test.go", "first", effect), effectOf("before", "p/a_test.go", "second", effect),
		effectOf("after", "p/a_test.go", "second", effect), effectOf("after", "p/z_test.go", "first", effect)}})
}

func TestReshapeReorderingAVariableWithAnEffectIsRefused(t *testing.T) {
	t.Parallel()
	const note = "\nfunc note(s string) string { println(s); return s }\n"
	first, second := "\nvar first = note(\"a\")\n", "\nvar second = note(\"b\")\n"
	wantSplitRefused(t, orderSplitCase("", "", note+first+second, note+second, first),
		"calls example.com/m/p.note: calls println")
}

func TestReshapeReorderingVariablesThatFormatATimeIsRefused(t *testing.T) {
	t.Parallel()
	first := "\nvar first = time.UnixMilli(0).Format(\"2006\")\n"
	second := "\nvar second = time.UnixMilli(1).Format(\"2006\")\n"
	wantSplitRefused(t, orderSplitCase("time", "time", first+second, second, first),
		"calls (time.Time).Format on a time not known to be in UTC (it loads the process time zone)")
}
