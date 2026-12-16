package main

import "testing"

// A start-up that calls a method through an interface is refused whatever it reads: Go's initialisation order follows
// no such call, so the variables the method reads may not be set yet. Run with go test, each reshape passes before and,
// after it, y is "" where it was "abab".
func TestReshapeMovingAVariableAnInterfaceCallReadsIsRefused(t *testing.T) {
	t.Parallel()
	const x = "\nvar x = strings.Repeat(\"ab\", 2)\n"
	const getter = "\ntype getter interface{ get() string }\n\ntype impl struct{}\n\nvar g getter = impl{}\n\nvar y = g.get()\n"
	effect := func(sideName string) string {
		return effectOf(sideName, "p/a_test.go", "y", "calls the interface method (example.com/m/p.getter).get")
	}
	var cases []startupCase
	for name, method := range map[string]string{
		"itself":             "\nfunc (impl) get() string { return strings.ToLower(x) }\n",
		"through a function": "\nfunc readX() string { return x }\n\nfunc (impl) get() string { return strings.ToLower(readX()) }\n",
	} {
		r := orderSplitCase("strings", "strings", x+method+getter, method+getter, x)
		cases = append(cases, startupCase{name, src(r.before...), src(r.after...), []string{effect("before"), effect("after")}})
	}
	wantStartupRefused(t, cases...)
}
