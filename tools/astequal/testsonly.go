package main

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// A map that names test files alone proves a commit of tests. Nothing of such a map tells its reader that the code
// under test changed too, so every change of that code is refused, a comment's and a text's as well.

// isTestModuleFile reports whether the Python file holds tests or serves only them: a test_ module, and any module of
// a tests directory or of the gate's planted-failure drivers.
func isTestModuleFile(file string) bool {
	dirs := strings.Split(file, "/")
	return strings.HasPrefix(dirs[len(dirs)-1], "test_") || slices.Contains(dirs[:len(dirs)-1], "tests") ||
		strings.HasPrefix(file, "gate/proofs/drivers/")
}

// isProductionSource reports whether file is Go or Python source, or names the modules a build takes source from, and
// is neither a test's nor a test's data.
func isProductionSource(file string) bool {
	switch base := path.Base(file); {
	case isGoldenOrTestdata(file):
		return false
	case base == "go.mod" || base == "go.sum":
		return true
	case strings.HasSuffix(file, ".go"):
		return !strings.HasSuffix(file, "_test.go")
	}
	return strings.HasSuffix(file, ".py") && !isTestModuleFile(file)
}

// changedProduction are the files of production code that differ between the two sides, sorted: source, and the files
// either side's code embeds.
func changedProduction(before, after side) []string {
	var changed []string
	for _, p := range slices.Concat(before.changed, after.changed) {
		if (isProductionSource(p) || before.embedded[p] || after.embedded[p]) &&
			(before.tracked[p] != after.tracked[p] || !bytes.Equal(before.files[p], after.files[p])) {
			changed = append(changed, p)
		}
	}
	return sortedUnique(changed)
}

// embeddedFiles are the files of tree, by repo-relative path, that the code of the module's packages embeds. What a
// package's test variant embeds is its tests' too.
func embeddedFiles(tree string, entries []goListPackage, module string) map[string]bool {
	embedded := map[string]bool{}
	for _, e := range entries {
		if strings.Contains(e.ImportPath, " ") || !isInModule(e.ImportPath, module) {
			continue
		}
		for _, file := range inDir(e.Dir, e.EmbedFiles) {
			if rel, err := filepath.Rel(tree, file); err == nil {
				embedded[filepath.ToSlash(rel)] = true
			}
		}
	}
	return embedded
}

// namesProduction reports whether an entry of the rename map m names production code: a Go object, targets being the
// map's, declared outside a test file, a Python module that holds no tests, a moved source file or a moved package. A
// literal names nothing: its text is what changes.
func namesProduction(bc *typeCheckedSide, m *renameMap, targets []target) bool {
	return len(m.packages) > 0 ||
		slices.ContainsFunc(targets, func(t target) bool {
			return isProductionSource(bc.fset.Position(t.obj.Pos()).Filename)
		}) ||
		slices.ContainsFunc(m.pyNames, func(e pyRename) bool {
			return isProductionSource(strings.ReplaceAll(e.module, ".", "/") + ".py")
		}) ||
		slices.ContainsFunc(m.files, func(f pathMove) bool {
			return isProductionSource(f.from) || isProductionSource(f.to)
		})
}

// testsOnlyRefusals refuse each changed file of production code when the rename map m, whose Go objects all resolved to
// targets, names test files only. A map of no entry at all, which the loader refuses, names none.
func testsOnlyRefusals(bc *typeCheckedSide, before, after side, m *renameMap, targets []target) []string {
	hasEntry := m.hasGroupKey() || len(m.literals) > 0
	if !hasEntry || len(targets) < len(m.goNames) || namesProduction(bc, m, targets) {
		return nil
	}
	var refused []string
	for _, p := range changedProduction(before, after) {
		refused = append(refused, fmt.Sprintf(
			"%s: %s is not a test file; a map that names test files only changes no other code", kindRename, p))
	}
	return refused
}
