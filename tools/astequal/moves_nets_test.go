package main

import (
	"go/token"
	"maps"
	"strings"
	"testing"
)

// movedNetsMap renames admStream to admitStream beside one move: kind, from, to.
func movedNetsMap(kind, from, to string) *renameMap {
	m := wiredAdmStreamMap(drainEdits()...)
	moves := mapOfMoves(kind, from, to)
	m.files, m.packages = moves.files, moves.packages
	return m
}

// netMoves are the moves a net follows: the map's move, the net's pkg and file after it, and the unit in a key.
var netMoves = []struct{ kind, from, to, pkg, file, unit string }{
	{"files", "p/a.go", "p/b.go", "p", "p/b.go", "p"},
	{"packages", "p", "r", "r", "r/a.go", "r [package p]"}, // package p in directory r
}

func TestRenamedNetMutantUnderAMoveEqual(t *testing.T) {
	t.Parallel()
	for _, move := range netMoves {
		t.Run(move.kind, func(t *testing.T) {
			t.Parallel()
			changes := drainReanchored("admStream 0 holds after a drain")
			maps.Copy(changes, map[string]string{"file": move.file, "pkg": move.pkg})
			before := []string{"p/a.go", wiredSourceBefore, netsFile, netsText(drainRetired, wiredNet(nil))}
			after := []string{move.file, wiredSourceAfter, netsFile, netsText(drainRetired, wiredNet(changes))}
			wantMapVerdict(t, movedNetsMap(move.kind, move.from, move.to), before, after, 0)
		})
	}
}

// TestRenamedNetMutantUnderAMoveNotRenamedUnequal is the same-spelled object shape of
// TestRenamedNetMutantOntoSameSpelledObjectUnequal under a move: the after mutant reads its own local total.
func TestRenamedNetMutantUnderAMoveNotRenamedUnequal(t *testing.T) {
	t.Parallel()
	source := "package p\n\nvar count = 1\n\ntype state struct {\n\tadmStream int\n}\n\n" +
		"func drain(s *state) {\n\ts.admStream = 0\n}\n"
	for _, move := range netMoves {
		t.Run(move.kind, func(t *testing.T) {
			t.Parallel()
			net := func(read string, place map[string]string) string {
				changes := map[string]string{"replace": "\ttotal := 1\n\ts.admStream = " + read + " + total\n"}
				maps.Copy(changes, place)
				return wiredNet(changes)
			}
			before := []string{"p/a.go", source, netsFile, netsText(drainRetired, net("count", nil))}
			after := []string{move.file, strings.Replace(source, "var count", "var total", 1), netsFile, netsText(drainRetired,
				net("total", map[string]string{"file": move.file, "pkg": move.pkg, "reanchored": "true"}))}
			m := goRenamesOfP("count", "total")
			m.edits = []lawEdit{netsEdit("replace", "count", "total")}
			moves := mapOfMoves(move.kind, move.from, move.to)
			m.files, m.packages = moves.files, moves.packages
			wantMapVerdict(t, m, before, after, 1, "net G5-58: the after mutant is not the before mutant renamed ("+
				move.unit+": func example.com/m/"+move.pkg+".drain)")
		})
	}
}

// TestRenamedFixedSetOfAMovedPackageHoldsItsNetsAndDrivers: Size of the moved package io is scoped (r declares another
// Size), so a driver naming a path in io, or its import path, is searched for it; one naming io/sub is not.
func TestRenamedFixedSetOfAMovedPackageHoldsItsNetsAndDrivers(t *testing.T) {
	t.Parallel()
	before, after := movedPackageSides("io", "box")
	for i := range after {
		after[i] = strings.NewReplacer("box.Size", "box.Width", "var Size", "var Width", "println(Size)", "println(Width)").Replace(after[i])
	}
	before = append(before, "s/s.go", "package s\n\nvar Size = 0\n")
	after = append(after, "s/s.go", "package s\n\nvar Size = 0\n")
	m := mapOfMoves("packages", "io", "box")
	m.goNames = goRenamesOfP("Size", "Width").goNames
	m.goNames[0].pkg = "example.com/m/io"
	for _, driver := range []struct {
		named string
		held  bool
	}{{"io/a.go", true}, {"example.com/m/io", true}, {"example.com/m/io/sub", false}, {"q/q.go", false}} {
		fixed := fixedSetUnder(t, m, append(before, "gate/proofs/drivers/d.py", "P = \""+driver.named+"\"\n", netsFile,
			netsText(drainRetired, wiredNet(map[string]string{"file": "io/a.go", "pkg": "io"}))), after)
		if fixed["gate/proofs/drivers/d.py"] != driver.held || !fixed[netsFile+"#G5-58"] {
			t.Errorf("driver naming %s: fixed set holds it %v (want %v), holds the net %v (want true)", driver.named,
				fixed["gate/proofs/drivers/d.py"], driver.held, fixed[netsFile+"#G5-58"])
		}
	}
}

// fixedSetUnder is the leftover scan's fixed set of a map whose compare refuses nothing.
func fixedSetUnder(t *testing.T, m *renameMap, before, after []string) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	_, compared, err := compareRenamedSides(module(t, fset, before...), module(t, fset, after...), m, fset)
	if err != nil || len(compared.targets) == 0 {
		t.Fatalf("compareRenamedSides: %v, %d targets", err, len(compared.targets))
	}
	return scanFixedSet(compared.before, compared.moved, compared.renames, compared.targets)
}

// TestRenamedNetMutantBesideAnExternalTestPackageEqual is G5-149's shape (D-MOVES-2-report.md, Wave E): a net planted
// in a file a files entry moves, its package holding an external test package that no net mutates.
func TestRenamedNetMutantBesideAnExternalTestPackageEqual(t *testing.T) {
	t.Parallel()
	const external = "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\n" +
		"func TestA(t *testing.T) { _ = p.Kept }\n"
	// kept's comment is longer than the standard library's files "testing" reads, so the after side's copy, checked
	// second on a new file set, spans every position the external importer gave them on the compare's own file set.
	kept := "package p\n\nvar Kept = 1\n\n/*" + strings.Repeat("x", 8<<20) + "*/\n"
	changes := drainReanchored("admStream 0 holds after a drain")
	changes["file"] = "p/z.go"
	before := []string{"p/a.go", wiredSourceBefore, "p/k.go", kept, "p/x_test.go", external, netsFile,
		netsText(drainRetired, wiredNet(nil))}
	after := []string{"p/z.go", wiredSourceAfter, "p/k.go", kept, "p/x_test.go", external, netsFile,
		netsText(drainRetired, wiredNet(changes))}
	wantMapVerdict(t, movedNetsMap("files", "p/a.go", "p/z.go"), before, after, 0)
}
