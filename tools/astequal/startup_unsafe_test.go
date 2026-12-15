package main

import "testing"

// Run with go test, the uintptr case passes before the move and, moved, TestA reads shared as [1 2 3] where the
// builder left behind had made it [99 2 3] through a pointer the judge cannot follow.
func TestMoveLeavingABuilderThatUsesUnsafeBehindIsRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	const unsafeImport = "import \"unsafe\"\n"
	for _, c := range []struct{ name, imports, body, effect string }{
		{"through uintptr", unsafeImport, "var builder = func() int {\n\ts := shared\n\tu := uintptr(unsafe.Pointer(&s[0]))\n" +
			"\tp := (*int)(unsafe.Pointer(u))\n\t*p = 99\n\treturn 0\n}()\n", "uses unsafe"},
		{"through a dot import", "import . \"unsafe\"\n", "var builder = func() int {\n\ts := shared\n" +
			"\tu := uintptr(Pointer(&s[0]))\n\tp := (*int)(Pointer(u))\n\t*p = 99\n\treturn 0\n}()\n", "uses unsafe"},
		{"through a type over unsafe.Pointer", unsafeImport, "type ptr unsafe.Pointer\n\nvar builder = func() int {\n" +
			"\ts := shared\n\tu := uintptr(ptr(&s[0]))\n\tp := (*int)(ptr(u))\n\t*p = 99\n\treturn 0\n}()\n", "uses unsafe"},
		{"in a helper", unsafeImport, "func poke() {\n\ts := shared\n\tp := (*int)(unsafe.Pointer(uintptr(unsafe.Pointer(&s[0]))))\n" +
			"\t*p = 99\n}\n\nvar builder = func() int { poke(); return 0 }()\n",
			"calls example.com/m/p_test.poke: uses unsafe"},
	} {
		cases = append(cases, builderCase(c.name, c.imports, sharedSlice+c.body, builderEffect(c.effect)))
	}
	wantStartupRefused(t, cases...)
}

// A conversion to uintptr is refused even of a number: it is how a pointer's sharing is lost.
func TestMoveLeavingABuilderThatConvertsToUintptrWithoutUnsafeBehindIsRefused(t *testing.T) {
	t.Parallel()
	wantStartupRefused(t, builderCase("a length", "", sharedSlice+"var builder = func() int {\n\tu := uintptr(len(shared))\n"+
		"\treturn int(u)\n}()\n", builderEffect("converts to uintptr")))
}
