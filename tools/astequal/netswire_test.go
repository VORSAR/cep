package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The wired rule-N tests' world: p/a.go declares state.admStream, renamed to admitStream; G5-58 plants into drain's
// assignment on line 8, its pkg the bare p.
const (
	wiredSourceBefore = "package p\n\ntype state struct {\n\tadmStream int\n}\n\nfunc drain(s *state) {\n" +
		"\ts.admStream = 0\n}\n"
	wiredSourceAfter = "package p\n\ntype state struct {\n\tadmitStream int\n}\n\nfunc drain(s *state) {\n" +
		"\ts.admitStream = 0\n}\n"
)

// wiredNet is G5-58 planted into p/a.go, each value overridden by changes (drainNet's rules).
func wiredNet(changes map[string]string) string {
	values := map[string]string{"file": "p/a.go", "pkg": "p"}
	maps.Copy(values, changes)
	return drainNet(values)
}

// wiredAdmStreamMap renames p's state.admStream to admitStream with the given edits.
func wiredAdmStreamMap(edits ...lawEdit) *renameMap {
	m := goRenamesOfP("state.admStream", "admitStream")
	m.edits = edits
	return m
}

func TestRenamedNetMutantRenamedEqual(t *testing.T) {
	t.Parallel()
	before := []string{"p/a.go", wiredSourceBefore, netsFile, netsText(drainRetired, wiredNet(nil))}
	after := []string{"p/a.go", wiredSourceAfter, netsFile,
		netsText(drainRetired, wiredNet(drainReanchored("admStream 0 holds after a drain")))}
	wantMapVerdict(t, wiredAdmStreamMap(drainEdits()...), before, after, 0)
}

// TestRenamedNetMutantOntoSameSpelledObjectUnequal is G5-1's what shape: the package variable count is renamed to
// total, and the after replace renames count to total by spelling inside a replace that declares its own total, so
// the after mutant reads the local where the before mutant read the package variable.
func TestRenamedNetMutantOntoSameSpelledObjectUnequal(t *testing.T) {
	t.Parallel()
	source := "package p\n\nvar count = 1\n\ntype state struct {\n\tadmStream int\n}\n\n" +
		"func drain(s *state) {\n\ts.admStream = 0\n}\n"
	net := func(replace, reanchored string) string {
		return wiredNet(map[string]string{"replace": "\ttotal := 1\n\ts.admStream = " + replace + " + total\n",
			"reanchored": reanchored})
	}
	before := []string{"p/a.go", source, netsFile, netsText(drainRetired, net("count", ""))}
	after := []string{"p/a.go", strings.Replace(source, "var count", "var total", 1), netsFile,
		netsText(drainRetired, net("total", "true"))}
	m := goRenamesOfP("count", "total")
	m.edits = []lawEdit{netsEdit("replace", "count", "total")}
	wantMapVerdict(t, m, before, after, 1,
		"net G5-58: the after mutant is not the before mutant renamed (p: func example.com/m/p.drain)")
}

func TestRenamedNetMutantNotTypeCheckingRefused(t *testing.T) {
	t.Parallel()
	changes := drainReanchored("admStream 0 holds after a drain")
	changes["replace"] = "\ts.admitStream = \"x\"\n"
	before := []string{"p/a.go", wiredSourceBefore, netsFile,
		netsText(drainRetired, wiredNet(map[string]string{"replace": "\ts.admStream = \"x\"\n"}))}
	after := []string{"p/a.go", wiredSourceAfter, netsFile, netsText(drainRetired, wiredNet(changes))}
	wantMapVerdict(t, wiredAdmStreamMap(drainEdits()...), before, after, 2,
		"net G5-58: the mutant does not type-check at before; prove it by nets-anchors and list it for the reviewers")
}

// TestRenamedNetEditListedThroughCompareEqual: a guards edit listed, the mutation unchanged, judged through
// compareRenamed; unlisted, the same commit differs.
func TestRenamedNetEditListedThroughCompareEqual(t *testing.T) {
	t.Parallel()
	before := []string{"p/a.go", wiredSourceBefore, netsFile, netsText(drainRetired, wiredNet(nil))}
	changes := drainReanchored("admitStream 0 holds after a drain")
	after := []string{"p/a.go", wiredSourceAfter, netsFile, netsText(drainRetired, wiredNet(changes))}
	m := wiredAdmStreamMap(append(drainEdits(), netsEdit("guards", "admStream", "admitStream"))...)
	wantMapVerdict(t, m, before, after, 0)
	wantMapVerdict(t, wiredAdmStreamMap(drainEdits()...), before, after, 1,
		"net G5-58: guards changed and no edits entry lists it")
}

func TestRenamedNetPythonMutantRefused(t *testing.T) {
	t.Parallel()
	py := "x = admStream\n"
	net := func(find string) string {
		return wiredNet(map[string]string{"file": "gate/x.py", "pkg": "", "find": find, "replace": "x = 1\n",
			"reanchored": "true"})
	}
	before := []string{"p/a.go", wiredSourceBefore, "gate/x.py", py, netsFile, netsText(drainRetired, net(py))}
	after := []string{"p/a.go", wiredSourceAfter, "gate/x.py", "x = admitStream\n", netsFile,
		netsText(drainRetired, net("x = admitStream\n"))}
	m := wiredAdmStreamMap(netsEdit("find", "admStream", "admitStream"))
	m.literals = []literalEdit{{file: "gate/x.py", line: 1, from: "admStream", to: "admitStream"}}
	wantMapVerdict(t, m, before, after, 2,
		"net G5-58: a Python net under a Go map; the Python proof judges it")
}

func TestRenamedNetSourceNotLoadedRefused(t *testing.T) {
	t.Parallel()
	before := []string{"p/a.go", wiredSourceBefore, netsFile,
		netsText(drainRetired, wiredNet(map[string]string{"file": "q/gone.go"}))}
	after := []string{"p/a.go", wiredSourceAfter, netsFile,
		netsText(drainRetired, wiredNet(map[string]string{"file": "q/gone.go", "find": "\ts.admitStream = 0\n",
			"reanchored": "true"}))}
	wantMapVerdict(t, wiredAdmStreamMap(netsEdit("find", "admStream", "admitStream")), before, after, 2,
		"q/gone.go changed but its bytes were not loaded at the before side",
		"q/gone.go changed but its bytes were not loaded at the after side")
}

// TestSourceLineMapFollowsTheDiff: kept lines map to their after lines, a block replaced by one of the same length
// maps line by line, a rewrapped block maps only its first line, and an inserted line shifts what follows.
func TestSourceLineMapFollowsTheDiff(t *testing.T) {
	t.Parallel()
	before := "a\nb\nc\nd\ne\nf\n"
	after := "a\nB\nc\nnew\nd\nE1\nE2\nf\n"
	want := map[int]int{1: 1, 2: 2, 3: 3, 4: 5, 5: 6, 6: 8, 7: 9}
	if got := sourceLineMap([]byte(before), []byte(after)); !maps.Equal(got, want) {
		t.Errorf("sourceLineMap = %v, want %v", got, want)
	}
}

// TestRuleNAcceptsTheCommittedNetsFile is the §10 rule for a committed data file the code parses: the real
// gate/nets.json against itself under an empty map passes rule N, and no net's mutant is compared.
func TestRuleNAcceptsTheCommittedNetsFile(t *testing.T) {
	t.Parallel()
	nets, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(netsFile)))
	if err != nil {
		t.Fatalf("read the committed %s: %v", netsFile, err)
	}
	neverCompared := func(netID string, _, _ map[string][]byte) (difference, refusal string) {
		t.Errorf("net %s: the mutant comparer was called for an unchanged file", netID)
		return "", ""
	}
	sources := netsSources{anchor: pathFormsAnchor{module: "github.com/vorsar/cep"}}
	differ, refused := compareRuleN(nets, nets, &renameMap{}, sources, neverCompared)
	if len(differ) > 0 || len(refused) > 0 {
		t.Errorf("compareRuleN(%s, itself) = differ %q, refused %q; want neither", netsFile, differ, refused)
	}
}
