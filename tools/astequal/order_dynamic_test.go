package main

import "testing"

// interfaceReader is a variable y whose initialiser reads x through an interface method, which gives y no
// initialisation dependency on x.
const interfaceReader = "\ntype getter interface{ get() string }\n\ntype impl struct{}\n\n" +
	"func (impl) get() string { return strings.ToLower(x) }\n\nvar g getter = impl{}\n\nvar y = g.get()\n"

// Run with go test, the reshape passes before and, after it, y is "" where it was "abab".
func TestReshapeMovingAnOrderFreeVariableAfterAnInterfaceCallIsRefused(t *testing.T) {
	t.Parallel()
	const x = "\nvar x = strings.Repeat(\"ab\", 2)\n"
	wantReshapeExit(t, orderSplitCase("strings", "strings", x+interfaceReader, interfaceReader, x).run(t), 2,
		initOrderRefusalP)
}

func TestReshapeReorderingOrderFreeVariablesAfterAnInterfaceCallIsEqual(t *testing.T) {
	t.Parallel()
	const x = "\nvar x = strings.Repeat(\"ab\", 2)\n"
	first, second := "\nvar first = strings.Repeat(\"a\", 2)\n", "\nvar second = strings.Repeat(\"b\", 2)\n"
	wantReshapeExit(t, orderSplitCase("strings", "strings", x+interfaceReader+first+second,
		x+interfaceReader+second, first).run(t), 0)
}
