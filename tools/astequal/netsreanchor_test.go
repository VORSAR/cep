package main

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// reanchorMaps is the directory of the schema-2 maps a re-anchor composes.
const reanchorMaps = "docs/sprints/s1-1c-13-renames/"

// reanchorNet is a Go net of directory p's package on p/p.go, naming the test fields given as name, value pairs (an
// empty value leaves its key out).
func reanchorNet(id string, fields ...string) string {
	net := `{"id": ` + strconv.Quote(id) + `, "file": "p/p.go", "find": "1", "replace": "2"`
	for i := 0; i < len(fields); i += 2 {
		if fields[i+1] != "" {
			net += ", " + strconv.Quote(fields[i]) + ": " + strconv.Quote(fields[i+1])
		}
	}
	return net + `, "guards": "g"}`
}

// reanchorRun commits the module github.com/vorsar/cep (the module the maps' test ids name) with p's package and test files and gate/nets.json holding nets, then each of
// commits in order, then the re-anchor: gate/nets.json holding renets and X-9.json listing edits; it runs the
// re-anchor's proof over its commit and returns the exit and the output.
func reanchorRun(t *testing.T, tests string, nets string, commits []map[string][]byte, renets, edits string) (int,
	string) {
	t.Helper()
	dir := gitRepo(t, src("go.mod", "module github.com/vorsar/cep\n\ngo 1.27\n", "p/p.go", "package p\n\nconst one = 1\n", "p/p_test.go", tests,
		netsFile, nets))
	for _, c := range commits {
		commitFiles(t, dir, c)
	}
	before := gitIn(t, dir, "rev-parse", "HEAD")
	mapPath := reanchorMaps + "X-9.json"
	after := commitFiles(t, dir, src(netsFile, renets, mapPath,
		`{"schema": 2, "commit": "chore(nets): re-anchor", "edits": [`+edits+"]}\n"))
	code, stdout, stderr := renamesIn(dir, mapPath, before, after)
	return code, stdout + stderr
}

// netsEditJSON is a gate/nets.json edits entry of net id.
func netsEditJSON(id, field, from, to string) string {
	return `{"file": "gate/nets.json", "net": ` + strconv.Quote(id) + `, "field": ` + strconv.Quote(field) +
		`, "from": ` + strconv.Quote(from) + `, "to": ` + strconv.Quote(to) + "}"
}

// renameCommit is a commit of p's tests renaming TestOld to TestNew, with its map at reanchorMaps+name.
func renameCommit(name string, tests string) map[string][]byte {
	return src("p/p_test.go", tests, reanchorMaps+name, `{"schema": 2, "commit": "test(p): TestOld -> TestNew", `+
		`"go": [{"pkg": "github.com/vorsar/cep/p", "object": "TestOld", "to": "TestNew"}]}`+"\n")
}

// changedCommit is a commit of p's tests whose map's changed entry gives TestOld the successors into, each successor a
// changed entry of its own.
func changedCommit(tests string, into ...string) map[string][]byte {
	entry := func(name, into string) string {
		return `{"id": "go:github.com/vorsar/cep/p.` + name + `", "finding": "G8-1"` + into +
			`, "proof": {"plants": ["docs/sprints/s1-1c-13-plants/G3-2.json"]}}`
	}
	ids := make([]string, len(into))
	entries := make([]string, len(into))
	for i, name := range into {
		ids[i] = strconv.Quote("go:github.com/vorsar/cep/p." + name)
		entries[i] = entry(name, "")
	}
	all := append([]string{entry("TestOld", `, "into": [`+strings.Join(ids, ", ")+"]")}, entries...)
	return src("p/p_test.go", tests, reanchorMaps+"G3-2.json", `{"schema": 2, "commit": "test(p): TestOld changes", `+
		`"changed": [`+strings.Join(all, ", ")+"]}\n")
}

// wantReanchor checks a re-anchor's exit and that its output holds each wanted line.
func wantReanchor(t *testing.T, code int, out string, wantCode int, lines ...string) {
	t.Helper()
	missing := slices.ContainsFunc(lines, func(line string) bool { return !strings.Contains(out, line+"\n") })
	if code != wantCode || missing {
		t.Fatalf("exit %d, output %q; want %d with %q", code, out, wantCode, lines)
	}
}

func TestReanchorOfARenamedTestsNetIsEqual(t *testing.T) {
	t.Parallel()
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{renameCommit("G3-1.json", kindTestFile("p", "", "TestNew"))},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestNew")),
		netsEditJSON("G2-1", "test", "TestOld", "TestNew"))
	wantReanchor(t, code, out, 0)
}

func TestReanchorOfAMovedTestsNetIsEqual(t *testing.T) {
	t.Parallel()
	move := src("p/p_test.go", kindTestFile("p", "", "TestB"), "q/q.go", "package q\n", "q/q_test.go",
		kindTestFile("q", "", "TestOld"), reanchorMaps+"G3-1.json", `{"schema": 2, "commit": "test(q): TestOld moves", `+
			`"moves": [{"from": "p", "to": "q", "decls": ["p/p.TestOld"], "qualifiers": {}, "copies": []}]}`+"\n")
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld", "TestB"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")), []map[string][]byte{move},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "q", "test", "TestOld")), netsEditJSON("G2-1", "pkg", "p", "q"))
	wantReanchor(t, code, out, 0)
}

func TestReanchorNotARenameOfACommittedMapIsRefused(t *testing.T) {
	t.Parallel()
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{renameCommit("G3-1.json", kindTestFile("p", "", "TestNew", "TestOther"))},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOther")),
		netsEditJSON("G2-1", "test", "TestOld", "TestOther"))
	wantReanchor(t, code, out, 2, "astequal: edits[0]: net G2-1: go:p.TestOld -> go:p.TestOther is not a rename, "+
		"move or split of a committed map")
}

func TestNetNamingNoTestAfterDiffers(t *testing.T) {
	t.Parallel()
	stale := reanchorNet("G2-2", "pkg", "p", "test", "TestGone")
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld"), stale),
		[]map[string][]byte{renameCommit("G3-1.json", kindTestFile("p", "", "TestNew"))},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestNew"), stale),
		netsEditJSON("G2-1", "test", "TestOld", "TestNew"))
	wantReanchor(t, code, out, 1, "astequal: net G2-2: go:p.TestGone names no test at the after side")
}

func TestV1MapStillRefusesANetTestEdit(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/renamemap/invalid/v1-nets-test-field.json")
	if err != nil {
		t.Fatal(err)
	}
	_, err = loadMap("v1-nets-test-field.json", data)
	want := "map v1-nets-test-field.json: edits[0]: field test is not editable in a rename"
	if err == nil || err.Error() != want {
		t.Fatalf("loadMap: %v; want %q", err, want)
	}
}

func TestReanchorOntoASplitSuccessorIsEqual(t *testing.T) {
	t.Parallel()
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{changedCommit(kindTestFile("p", "", "TestNew", "TestNew2"), "TestNew", "TestNew2")},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestNew2")),
		netsEditJSON("G2-1", "test", "TestOld", "TestNew2"))
	wantReanchor(t, code, out, 0)
}

func TestReanchorOntoATestOutsideTheSplitIsRefused(t *testing.T) {
	t.Parallel()
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld", "TestB"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{changedCommit(kindTestFile("p", "", "TestNew", "TestNew2", "TestB"), "TestNew",
			"TestNew2")},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestB")),
		netsEditJSON("G2-1", "test", "TestOld", "TestB"))
	wantReanchor(t, code, out, 2, "astequal: edits[0]: net G2-1: go:p.TestOld -> go:p.TestB is not a rename, move "+
		"or split of a committed map")
}

func TestReanchorFollowsAPairFromBeforeAnEarlierReanchor(t *testing.T) {
	t.Parallel()
	other := func(name, test string) map[string][]byte {
		return src(reanchorMaps+name, `{"schema": 2, "commit": "chore(nets): re-anchor G2-7", "edits": [`+
			netsEditJSON("G2-7", "test", "TestA", test)+"]}\n")
	}
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{renameCommit("G3-1.json", kindTestFile("p", "", "TestNew")), other("X-1.json", "TestA1"),
			other("X-2.json", "TestA2")},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestNew")),
		netsEditJSON("G2-1", "test", "TestOld", "TestNew"))
	wantReanchor(t, code, out, 0)
}

func TestReanchorOntoACaseOfAMergedTestSetsItsSubtest(t *testing.T) {
	t.Parallel()
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld", "TestUpserts"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{changedCommit(kindTestFile("p", "", "TestUpserts"), "TestUpserts")},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestUpserts", "subtest", "race")),
		netsEditJSON("G2-1", "test", "TestOld", "TestUpserts")+", "+netsEditJSON("G2-1", "subtest", "", "race"))
	wantReanchor(t, code, out, 0)
}

func TestReanchorSettingASubtestOnAPlainRenameIsRefused(t *testing.T) {
	t.Parallel()
	code, out := reanchorRun(t, kindTestFile("p", "", "TestOld"),
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestOld")),
		[]map[string][]byte{renameCommit("G3-1.json", kindTestFile("p", "", "TestNew"))},
		netsText(`[]`, reanchorNet("G2-1", "pkg", "p", "test", "TestNew", "subtest", "race")),
		netsEditJSON("G2-1", "test", "TestOld", "TestNew")+", "+netsEditJSON("G2-1", "subtest", "", "race"))
	wantReanchor(t, code, out, 2, "astequal: edits[0]: net G2-1: go:p.TestOld -> go:p.TestNew/race is not a "+
		"rename, move or split of a committed map")
}
