package main

import (
	"fmt"
	"slices"
	"testing"
)

// rowIn is gate/timing.json holding one row for package pkg, as form writes it, between two rows that name no test.
func rowIn(form, pkg string) string {
	return "{\"schema\": 1, \"rows\": [\n{\"note\": \"first\"},\n" + fmt.Sprintf(form, pkg) + ",\n{\"note\": \"last\"}]}\n"
}

// rowMove is TestMoved's move from internal/a to internal/b beside an edit of the package on line 3 of
// gate/timing.json, whose row has form; TestKept stays in internal/a.
func rowMove(t *testing.T, form string) renameOutcome {
	t.Helper()
	const program = "WALLS = {}\n"
	return timedMove(t, "internal/b", [2]string{rowIn(form, "internal/a"), program},
		[2]string{rowIn(form, "internal/b"), program},
		literalEdit{file: "gate/timing.json", line: 3, from: "internal/a", to: "internal/b"})
}

// A row that names a test the move leaves where it is says of that test what it says of the moved one, so its package
// cannot follow the moved test alone.
func TestMoveDoesNotEditARowThatAlsoNamesAStayingTest(t *testing.T) {
	t.Parallel()
	want := []string{`literals[0]: "internal/a" → "internal/b": the row also names TestKept, which does not go to ` +
		`internal/b; give that test a row of its own`}
	for name, form := range map[string]string{
		"a list":                  `{"pkg": "%s", "tests": ["TestMoved", "TestKept"]}`,
		"a list over two lines":   "{\"pkg\": \"%s\", \"tests\": [\"TestMoved\",\n\"TestKept\"]}",
		"a nested list":           "{\"pkg\": \"%s\", \"why\": \"TestMoved\", \"cases\": [\n{\"test\": \"TestKept\"}]}",
		"a package in a list":     "{\"pkgs\": [\"%s\"], \"first\": \"TestMoved\",\n\"second\": \"TestKept\"}",
		"a key":                   "{\"%s\": [\"TestMoved\",\n\"TestKept\"], \"internal/x\": []}",
		"a run pattern":           `{"pkg": "%s", "test": "TestMoved", "run": "^(TestMoved|TestKept)$"}`,
		"a subtest of the second": `{"pkg": "%s", "test": "TestMoved", "beside": "TestKept/case"}`,
	} {
		if o := rowMove(t, form); exitOf(o) != 2 || !slices.Equal(o.refused, want) {
			t.Errorf("%s: exit %d, differ %q, refused %q; want 2 with %q", name, exitOf(o), o.differ, o.refused, want)
		}
	}
}

func TestMoveEditsTheRowOfItsTestAlone(t *testing.T) {
	t.Parallel()
	for name, form := range map[string]string{
		"a list of one":                  `{"pkg": "%s", "tests": ["TestMoved"]}`,
		"a key, another key's test":      "{\"%s\": [\"TestMoved\"],\n\"internal/x\": [\"TestKept\"]}",
		"a reason that mentions another": `{"pkg": "%s", "test": "TestMoved", "why": "longer than TestKept takes"}`,
		"a subtest":                      `{"pkg": "%s", "test": "TestMoved", "only": "TestMoved/case"}`,
	} {
		if o := rowMove(t, form); exitOf(o) != 0 {
			t.Errorf("%s: exit %d, differ %q, refused %q; want 0", name, exitOf(o), o.differ, o.refused)
		}
	}
}

// Outside JSON a row is its line.
func TestMoveDoesNotEditALineThatAlsoNamesAStayingTest(t *testing.T) {
	t.Parallel()
	const timing = "{\"schema\": 1, \"rows\": []}\n"
	walls := func(pkg string) [2]string {
		return [2]string{timing, "WALLS = {\n    (\"" + pkg + "\", \"TestMoved\", 'TestKept'): 0.8,\n}\n"}
	}
	o := timedMove(t, "internal/b", walls("internal/a"), walls("internal/b"), packageLiterals("internal/b", 2)[1])
	want := []string{`literals[0]: "internal/a" → "internal/b": the row also names TestKept, which does not go to ` +
		`internal/b; give that test a row of its own`}
	if exitOf(o) != 2 || !slices.Equal(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}
