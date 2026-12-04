package main

import (
	"regexp"
	"strconv"
	"strings"
)

// testObject is a parsed test object path, [<dir>/]<package>.<Name>[.<Member>] (design note §1.2): a top-level
// declaration of a test file, or a method of one of its types.
type testObject struct {
	dir    string // the module-relative directory; "." for the root
	pkg    string // the package clause: cep, cep_test, runtime_test
	name   string // the top-level declaration
	member string // the method of name; "" for the declaration itself
}

// parseTestObject parses s; ok is false unless s is a clean test object path (testObjectRefusal names why).
func parseTestObject(s string) (testObject, bool) {
	o, msg := splitTestObject(s)
	return o, msg == ""
}

// splitTestObject splits s at its last '/' (the dir; none is the root) and the rest at its first '.' (the package),
// then the name at its '.' (the member), refusing in rule 14's order: an unclean dir, a non-identifier, a member of a
// member. The message has no "<at>: " prefix.
func splitTestObject(s string) (testObject, string) {
	o := testObject{dir: "."}
	rest := s
	if dir, r, ok := strings.CutLast(s, "/"); ok {
		if strings.Contains(dir, ".") || !isCleanPath(dir) {
			return testObject{}, quotedRefusal(dir, "is not a clean repo-relative path")
		}
		o.dir, rest = dir, r
	}
	pkg, names, _ := strings.Cut(rest, ".")
	elems := strings.Split(names, ".")
	for _, e := range append([]string{pkg}, elems...) {
		if !isGoIdentifier(e) {
			return testObject{}, quotedRefusal(e, "is not an identifier")
		}
	}
	if len(elems) > 2 {
		return testObject{}, s + " names a member of a member; name the top-level declaration"
	}
	o.pkg, o.name = pkg, elems[0]
	if len(elems) == 2 {
		o.member = elems[1]
	}
	return o, ""
}

func quotedRefusal(s, what string) string { return strconv.Quote(s) + " " + what }

// place is the object's directory and package, the form "<p> is not in <place>" names: plan_test for the root,
// internal/plan/plan_test elsewhere.
func (o testObject) place() string {
	if o.dir == "." {
		return o.pkg
	}
	return o.dir + "/" + o.pkg
}

// typeKey is the object's declaration without its member: the key a method shares with its type.
func (o testObject) typeKey() testObject { return testObject{dir: o.dir, pkg: o.pkg, name: o.name} }

// testID is a parsed test id, testlist.py's form: go:<import path>.<Name> or py:<dotted TestCase id>.
type testID struct {
	lang string // "go" or "py"
	pkg  string // the Go import path, or the Python id without its last element
	name string // the test function, or the test method
}

// parseTestID splits id after its go: or py: prefix at its last '.'; ok is false for another prefix or an empty part.
func parseTestID(id string) (testID, bool) {
	lang, rest, ok := strings.Cut(id, ":")
	if !ok || (lang != "go" && lang != "py") {
		return testID{}, false
	}
	pkg, name, ok := strings.CutLast(rest, ".")
	if !ok || pkg == "" || name == "" {
		return testID{}, false
	}
	return testID{lang: lang, pkg: pkg, name: name}, true
}

// testIDRefusal is rule 17.1's check of one id; the message has no "<at>: " prefix.
func testIDRefusal(id string) string {
	t, ok := parseTestID(id)
	switch {
	case strings.HasPrefix(id, "go:"):
		return refusedUnless(ok && isTestFunctionName(t.name) && t.name != "TestMain", id+" names no test function")
	case strings.HasPrefix(id, "py:"):
		return refusedUnless(ok && strings.HasPrefix(t.name, "test") && isDottedPy(t.pkg+"."+t.name),
			id+" names no test method")
	}
	return "id must start go: or py:"
}

// isDottedPy reports whether s is one or more Python identifiers joined by '.'.
func isDottedPy(s string) bool {
	for e := range strings.SplitSeq(s, ".") {
		if !isPyIdentifier(e) {
			return false
		}
	}
	return true
}

// pyModulePattern is a dotted Python module of two or more identifiers; neither "." nor a Go directory matches it.
var pyModulePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+$`)

// isPyModule reports whether a moves side names a Python module (design note settlement 2).
func isPyModule(s string) bool { return pyModulePattern.MatchString(s) }
