package main

import (
	"fmt"
	"go/token"
	"slices"
	"testing"
)

// lawNaming is gate/law.json with one instrument, its go_test goTest, proven by test in file.
func lawNaming(goTest, file, test string) []string {
	return []string{lawFilePath, fmt.Sprintf(`{"schema": 1, "instruments": [{"id": "drift", "row": "unit", "go_test": %q, `+
		`"proofs": [{"path": "gate/proofs/drivers/test_x.py", "cases": 2}, {"path": %q, "cases": 1, "test": %q}]}]}`,
		goTest, file, test) + "\n"}
}

// staleProof is the refusal of lawNaming's proof by test in file, which does not declare it.
func staleProof(file, test string) string {
	return "gate/law.json: instrument drift is proven by " + test + " of " + file + ", which does not declare it after " +
		"the change; edit the proof in this commit"
}

// lawEditAt is an edits entry of gate/law.json.
func lawEditAt(pointer, from, to string) lawEdit {
	return lawEdit{file: lawFilePath, pointer: pointer, hasPointer: true, from: from, to: to}
}

// provenMove is TestA's move from p to q beside gate/law.json, which names it as lawBefore and then as lawAfter says.
func provenMove(t *testing.T, lawBefore, lawAfter []string, edits ...lawEdit) renameOutcome {
	t.Helper()
	both := []string{"p/b_test.go", emptyTest("p_test", "TestB"), "q/q_test.go", emptyTest("q_test", "TestQ")}
	m := testAMove(nil)
	m.edits = edits
	return kindOutcome(t, m, slices.Concat(both, []string{"p/a_test.go", emptyTest("p_test", "TestA")}, lawBefore),
		slices.Concat(both, []string{"q/a_test.go", emptyTest("q_test", "TestA")}, lawAfter))
}

func TestMoveLeavingALawProofAtTheOldFileIsRefused(t *testing.T) {
	t.Parallel()
	law := lawNaming("p.TestB", "p/a_test.go", "TestA")
	o := provenMove(t, law, law)
	if want := []string{staleProof("p/a_test.go", "TestA")}; exitOf(o) != 2 || !slices.Equal(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}

// A proof that named no test of its file before the change is not the change's to mend.
func TestMoveBesideALawProofThatWasStaleBeforeIsEqual(t *testing.T) {
	t.Parallel()
	law := lawNaming("p.TestB", "p/b_test.go", "TestGone")
	if o := provenMove(t, law, law); exitOf(o) != 0 {
		t.Fatalf("exit %d, differ %q, refused %q; want 0", exitOf(o), o.differ, o.refused)
	}
}

func TestMoveTakesTheLawNamesOfItsTestAlong(t *testing.T) {
	t.Parallel()
	o := provenMove(t, lawNaming("p.TestA", "p/a_test.go", "TestA"), lawNaming("q.TestA", "q/a_test.go", "TestA"),
		lawEditAt("/instruments/0/go_test", "p.", "q."), lawEditAt("/instruments/0/proofs/1/path", "p/", "q/"))
	if exitOf(o) != 0 {
		t.Fatalf("exit %d, differ %q, refused %q; want 0", exitOf(o), o.differ, o.refused)
	}
}

func TestMoveDoesNotEditTheLawNamesOfAStayingTest(t *testing.T) {
	t.Parallel()
	o := provenMove(t, lawNaming("p.TestB", "p/b_test.go", "TestB"), lawNaming("q.TestB", "q/b_test.go", "TestB"),
		lawEditAt("/instruments/0/go_test", "p.", "q."), lawEditAt("/instruments/0/proofs/1/path", "p/", "q/"))
	want := []string{`edits[0]: "p." → "q." is not a rename under this map (p → q is not a pair of the map)`,
		`edits[1]: "p/" → "q/" is not a rename under this map (p → q is not a pair of the map)`,
		staleProof("q/b_test.go", "TestB")}
	if exitOf(o) != 2 || !slices.Equal(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}

// The file a proof goes to is judged by what it declares, so it has to be a test file.
func TestMoveTakingALawProofToAFileWithNoTestsIsRefused(t *testing.T) {
	t.Parallel()
	o := provenMove(t, lawNaming("p.TestB", "p/a_test.go", "TestA"), lawNaming("p.TestB", "q/a_test.txt", "TestA"),
		lawEditAt("/instruments/0/proofs/1/path", "p/a_test.go", "q/a_test.txt"))
	want := []string{`edits[0]: "p/a_test.go" → "q/a_test.txt" is not a rename under this map (p → q is not a pair of the map)`}
	if exitOf(o) != 2 || !slices.Equal(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}

func TestReshapeTakesTheLawProofOfItsTestAlong(t *testing.T) {
	t.Parallel()
	both := []string{"p/p.go", "package p\n"}
	before := slices.Concat(both, []string{"p/a_test.go", kindTestFile("p", "", "TestA", "TestB")})
	after := slices.Concat(both, []string{"p/a_test.go", kindTestFile("p", "", "TestB"), "p/c_test.go",
		kindTestFile("p", "", "TestA")})
	left := lawNaming("p.TestA", "p/a_test.go", "TestA")
	for _, c := range []struct {
		name  string
		law   []string
		edits []lawEdit
		want  []string
	}{
		{"left at the old file", left, nil, []string{staleProof("p/a_test.go", "TestA")}},
		{"taken along", lawNaming("p.TestA", "p/c_test.go", "TestA"),
			[]lawEdit{lawEditAt("/instruments/0/proofs/1/path", "a_test", "c_test")}, nil},
	} {
		m := &renameMap{schema: 2, edits: c.edits, reshapes: []testReshape{{dir: "p", from: []string{"a_test.go"},
			to: []string{"a_test.go", "c_test.go"}}}}
		fset := token.NewFileSet()
		b, a := module(t, fset, slices.Concat(before, left)...), module(t, fset, slices.Concat(after, c.law)...)
		v, sides, err := compareRenamedSides(b, a, m, fset)
		if err != nil || len(v.differ) > 0 || !slices.Equal(v.refused, c.want) {
			t.Errorf("%s: differ %q, refused %q, err %v; want refused %q", c.name, v.differ, v.refused, err, c.want)
			continue
		}
		if len(c.want) > 0 {
			continue
		}
		if scan := scanAfterSide(sides.before, sides.moved, a, sides.renames, sides.targets); len(scan.refused) > 0 {
			t.Errorf("%s: the scan refused %q; want nothing", c.name, scan.refused)
		}
	}
}

func TestRemovalOfATestThatProvesAnInstrumentIsRefused(t *testing.T) {
	t.Parallel()
	law := lawNaming("p.TestKeep", "p/dup_test.go", "TestDup")
	o := kindOutcome(t, removalMap(dupID), slices.Concat(removalBefore(), law), slices.Concat(removalAfter(), law))
	if want := staleProof("p/dup_test.go", "TestDup"); exitOf(o) != 2 || !slices.Contains(o.refused, want) {
		t.Fatalf("exit %d, differ %q, refused %q; want 2 with %q", exitOf(o), o.differ, o.refused, want)
	}
}
