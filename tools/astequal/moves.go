package main

import (
	"fmt"
	"go/ast"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// heldBeforeRefusal ends the refusal of a move whose target exists at the before side (design note §2.12 item 8).
const heldBeforeRefusal = " already exists at the before side"

// movedPath is a before-side repo path or directory at the after side: the to of a files entry whose from it is, or
// its place under the to of the packages entry holding it (a directory and everything below it); any other unchanged.
func movedPath(name string, m *renameMap) string {
	for _, move := range m.files {
		if name == move.from {
			return move.to
		}
	}
	for _, move := range m.packages {
		if rest, ok := strings.CutPrefix(name, move.from); ok && (rest == "" || rest[0] == '/') {
			return move.to + rest
		}
	}
	return name
}

// movedImport is a before-side import path at the after side: movedPath of a path below the module, so a standard
// library package of a moved directory's name never moves.
func movedImport(importPath, module string, m *renameMap) string {
	if dir, ok := strings.CutPrefix(importPath, module+"/"); ok {
		return module + "/" + movedPath(dir, m)
	}
	return importPath
}

// movedVariant is a go list import path at the after side: the path, a "[<tested>.test]" suffix's tested path, and the
// tested path an external test package's "_test" follows.
func movedVariant(variant, module string, m *renameMap) string {
	importPath, suffix, isVariant := strings.Cut(variant, " [")
	if !isVariant {
		return movedImport(importPath, module, m)
	}
	tested := strings.TrimSuffix(suffix, ".test]")
	moved := movedImport(importPath, module, m)
	if importPath == tested+"_test" {
		moved = movedImport(tested, module, m) + "_test"
	}
	return moved + " [" + movedImport(tested, module, m) + ".test]"
}

// movedSide is the before side under the map's files and packages entries: every path, unit, variant and module
// import as the after side names it, the bytes and each unit's file order the before side's, so every later step
// compares the two sides by one name. A map without moves returns the side itself.
func movedSide(s side, m *renameMap) side {
	if len(m.files)+len(m.packages) == 0 {
		return s
	}
	moved := s
	moved.files, moved.tracked, moved.movedFiles = map[string][]byte{}, map[string]bool{}, map[string]string{}
	for name, body := range s.files {
		to := movedPath(name, m)
		moved.files[to] = body
		if to != name {
			moved.movedFiles[to] = name
		}
	}
	for name := range s.tracked {
		moved.tracked[movedPath(name, m)] = true
	}
	moved.changed = nil
	for _, name := range s.changed {
		moved.changed = append(moved.changed, movedPath(name, m))
	}
	moved.units = nil
	for _, u := range s.units {
		moved.units = append(moved.units, movedUnit(u, s.module, m))
	}
	moved.movedImport = func(importPath string) string { return movedImport(importPath, s.module, m) }
	return moved
}

// movedUnit is one unit of movedSide.
func movedUnit(u unit, module string, m *renameMap) unit {
	variant := movedVariant(u.variant, module, m)
	importPath, _, _ := strings.Cut(variant, " ")
	moved := unit{path: importPath, variant: variant, importMap: map[string]string{}}
	for _, name := range u.files {
		moved.files = append(moved.files, movedPath(name, m))
	}
	for from, to := range u.importMap {
		moved.importMap[movedImport(from, module, m)] = movedVariant(to, module, m)
	}
	return moved
}

// movedMap is the map with each go entry's package as movedSide names it; an entry naming no before-side package is
// left as it is (moveRefusals refuses one naming a moved package's after-side path).
func movedMap(s side, m *renameMap) *renameMap {
	if len(m.packages) == 0 {
		return m
	}
	held := map[string]string{} // a unit's path → its path in movedSide
	for _, u := range s.units {
		held[u.path] = movedUnit(u, s.module, m).path
	}
	moved := *m
	moved.goNames = slices.Clone(m.goNames)
	for i, g := range moved.goNames {
		if to, ok := held[g.pkg]; ok {
			moved.goNames[i].pkg = to
		}
	}
	return &moved
}

// moveMovedImports sets each import of a parsed file to the path movedSide gives it.
func moveMovedImports(f *ast.File, movedImport func(string) string) {
	if movedImport == nil {
		return
	}
	for _, spec := range f.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err == nil && movedImport(p) != p {
			spec.Path.Value = strconv.Quote(movedImport(p))
		}
	}
}

// moveRefusals refuses the files and packages moves the compare cannot judge (design note §2.12 items 7 and 8): a
// target that exists before, a source absent before or left after, a Go file moved in a directory with init functions
// or named by a directive, a moved Go file no unit compiles, a go entry naming a moved package's new path.
func moveRefusals(before, after side, m *renameMap) []string {
	var refused []string
	for i, move := range m.files {
		if strings.HasSuffix(move.from, ".go") {
			refused = append(refused, movedFileRefusals(i, move, before, after)...)
		}
	}
	for i, move := range m.packages {
		label := fmt.Sprintf("packages[%d]: ", i)
		if len(pathsBelow(before.tracked, move.from)) == 0 {
			refused = append(refused, label+move.from+" is not at the before side")
		}
		if len(pathsBelow(before.tracked, move.to)) > 0 {
			refused = append(refused, label+move.to+heldBeforeRefusal)
		}
		for _, name := range pathsBelow(after.tracked, move.from) {
			refused = append(refused, label+name+" is still at the after side")
		}
	}
	refused = append(refused, afterPathRefusals(before.module, m)...)
	return append(refused, uncompiledMoveRefusals(before, m)...)
}

// afterPathRefusals refuses each go entry naming a package by a moved directory's after-side path: no before-side
// package has it.
func afterPathRefusals(module string, m *renameMap) []string {
	var refused []string
	for i, g := range m.goNames {
		dir := strings.TrimPrefix(strings.TrimSuffix(g.pkg, "_test"), module+"/")
		if slices.ContainsFunc(m.packages, func(move pathMove) bool {
			return dir == move.to || strings.HasPrefix(dir, move.to+"/")
		}) {
			refused = append(refused, fmt.Sprintf("go[%d]: %s has no object %s", i, g.pkg, g.object))
		}
	}
	return refused
}

// movedFileRefusals is moveRefusals for one files entry of a Go file.
func movedFileRefusals(i int, move pathMove, before, after side) []string {
	label := fmt.Sprintf("files[%d]: ", i)
	var refused []string
	switch {
	case !before.tracked[move.from]:
		return []string{label + move.from + " is not at the before side"}
	case before.tracked[move.to]:
		refused = append(refused, label+move.to+heldBeforeRefusal)
	case after.tracked[move.from]:
		refused = append(refused, label+move.from+" is still at the after side")
	}
	dir, base := path.Dir(move.from), path.Base(move.from)
	if declaresInit(before, dir) || declaresInit(after, dir) {
		refused = append(refused, label+dir+" has init functions")
	}
	if directiveNames(before, dir, base) {
		refused = append(refused, label+"a //go:embed or //go:generate line names "+base)
	}
	return refused
}

// declaresInit reports whether a Go file of the directory declares an init function, whoever compiles it.
func declaresInit(s side, dir string) bool {
	return slices.ContainsFunc(goFilesOf(s, dir), func(f *ast.File) bool {
		return slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
			fn, ok := d.(*ast.FuncDecl)
			return ok && fn.Recv == nil && fn.Name.Name == "init"
		})
	})
}

// directiveNames reports whether a //go:embed or //go:generate line of a Go file of the directory names base: a field
// of the line that is base, ends in /base, or is a pattern matching it.
func directiveNames(s side, dir, base string) bool {
	return slices.ContainsFunc(goFilesOf(s, dir), func(f *ast.File) bool {
		_, directives := fileDirectives(f)
		return slices.ContainsFunc(directives, func(c *ast.Comment) bool {
			if !strings.HasPrefix(c.Text, "//go:embed") && !strings.HasPrefix(c.Text, "//go:generate") {
				return false
			}
			return slices.ContainsFunc(strings.Fields(c.Text)[1:], func(field string) bool {
				matched, err := path.Match(path.Base(strings.Trim(field, "\"`")), base)
				return err == nil && matched
			})
		})
	})
}

// goFilesOf are the parsed Go files of a directory; one that does not parse is left out (its type check fails).
func goFilesOf(s side, dir string) []*ast.File {
	var files []*ast.File
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		if path.Dir(name) == dir && strings.HasSuffix(name, ".go") {
			if f, _, err := parse(name, s.files[name]); err == nil {
				files = append(files, f)
			}
		}
	}
	return files
}

// pathsBelow are the tracked paths in the directory dir or below it (dir itself when it is a file), sorted.
func pathsBelow(tracked map[string]bool, dir string) []string {
	var below []string
	for _, name := range slices.Sorted(maps.Keys(tracked)) {
		if name == dir || strings.HasPrefix(name, dir+"/") {
			below = append(below, name)
		}
	}
	return below
}

// uncompiledMoveRefusals refuses each moved Go file of the before side no unit compiles there: the compare never reads
// it (another platform's file).
func uncompiledMoveRefusals(before side, m *renameMap) []string {
	compiled := map[string]bool{}
	for _, u := range before.units {
		for _, name := range u.files {
			compiled[name] = true
		}
	}
	var refused []string
	for _, name := range slices.Sorted(maps.Keys(before.tracked)) {
		if movedPath(name, m) != name && !compiled[name] && changedFileRule(name, m, "") == changedFileGoCompare {
			refused = append(refused, name+" is moved but no unit compiles it; the proof cannot compare it")
		}
	}
	return refused
}
