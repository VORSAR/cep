package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// gate/law.json names the Go test that proves an instrument by its file and its name, and the test an instrument runs
// by its package. A test that moves, or leaves, takes neither along by itself, and a proof that names no test proves
// nothing.

// lawProof is one proof of an instrument by a Go test: the instrument's id, the test's file and its name.
type lawProof struct{ instrument, file, test string }

// staleProofs are the proofs of the side's gate/law.json by a Go test that its file does not declare, in file order;
// none for a side whose law file is absent or does not decode.
func staleProofs(s side) []lawProof {
	law, msg := decodeMap(s.files[lawFilePath])
	if msg != "" {
		return nil
	}
	var stale []lawProof
	for _, instrument := range objects(law.listAt("instruments")) {
		for _, proof := range objects(instrument.listAt("proofs")) {
			p := lawProof{instrument.stringAt("id"), proof.stringAt("path"), proof.stringAt("test")}
			if p.test != "" && strings.HasSuffix(p.file, "_test.go") && !declaresTest(s.files[p.file], p) {
				stale = append(stale, p)
			}
		}
	}
	return stale
}

// declaresTest reports whether source, the bytes of p's file, declares p's test.
func declaresTest(source []byte, p lawProof) bool {
	f, fset, err := parse(p.file, source)
	return err == nil && declares(f, fset, testObject{name: p.test})
}

// staleProofRefusals refuse each proof that is stale after the change and was not before it: the change took its test
// away.
func staleProofRefusals(before, after side) []string {
	was := staleProofs(before)
	var refused []string
	for _, p := range staleProofs(after) {
		if !slices.Contains(was, p) {
			refused = append(refused, fmt.Sprintf("%s: instrument %s is proven by %s of %s, which does not declare it "+
				"after the change; edit the proof in this commit", lawFilePath, p.instrument, p.test, p.file))
		}
	}
	return refused
}

// followsItsTest reports whether the map's edit of the decoded gate/law.json law takes the file of an instrument's
// proof, or the package of the test it runs, to where the map takes that test. What the edit says of the file is then
// judged by staleProofRefusals.
func followsItsTest(m *renameMap, law any, edit lawEdit) bool {
	steps, found := resolveLawPointer(law, edit.pointer)
	if edit.file != lawFilePath || !found || len(steps) == 0 {
		return false
	}
	owner, _ := lawValueAt(law, steps[:len(steps)-1]).(*jsonObject)
	value, _ := lawValueAt(law, steps).(string)
	start, count := locateInLawValue(value, edit.from, edit.line)
	if owner == nil || count != 1 {
		return false
	}
	edited := replaceAt(value, start, edit.from, edit.to)
	switch owner.keys[steps[len(steps)-1]] {
	case "path":
		return m.takesProof(owner.stringAt("test"), value, edited)
	case "go_test":
		from, test, _ := strings.CutLast(value, ".")
		to, same, _ := strings.CutLast(edited, ".")
		return test == same && m.takesTest(test, from, to)
	}
	return false
}

// takesProof reports whether the map takes the test from a file of one name to a test file of the other, by a move of
// the test or by a reshapes entry of the files.
func (m *renameMap) takesProof(test, from, to string) bool {
	moved := strings.HasSuffix(to, "_test.go") && m.takesTest(test, path.Dir(from), path.Dir(to))
	return moved || m.reshapesFile(from, to)
}

// takesTest reports whether a move of the map takes the test from one directory to the other.
func (m *renameMap) takesTest(test, from, to string) bool {
	return slices.ContainsFunc(m.moves, func(mv testMove) bool {
		return mv.from == from && mv.to == to && slices.ContainsFunc(mv.decls, func(d string) bool {
			o, ok := parseTestObject(d)
			return ok && o.member == "" && o.name == test
		})
	})
}

// reshapesFile reports whether a reshapes entry of the map deals the declarations of the file from out to the file to.
func (m *renameMap) reshapesFile(from, to string) bool {
	return slices.ContainsFunc(m.reshapes, func(r testReshape) bool {
		return path.Dir(from) == r.dir && path.Dir(to) == r.dir && slices.Contains(r.from, path.Base(from)) &&
			slices.Contains(r.to, path.Base(to))
	})
}
