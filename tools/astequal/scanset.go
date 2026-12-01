package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// driversDir holds the proof drivers; a driver naming a path in a package's directory, or its import path, is in
// that package's objects' fixed sets (design note §2.10 (ii)).
const driversDir = "gate/proofs/drivers/"

// leftoverFixedSet is the fixed set of one mapped Go object (design note §2.10): the repo paths its bare old
// spelling is searched in, a net keyed "gate/nets.json#<id>". (i) every net in nets (gate/nets.json at the before
// side) whose mutation names a path in the declaring package's directory (its file, or each +++ path of its
// patch), whose pkg is that directory, or any of whose named files holds a reference to the object; (ii) every
// file of drivers under gate/proofs/drivers/ that spells, inside a string, a path in that directory or the
// package's import path; the map's scan paths; and the files that reference the object at the before side with
// the declaring package's files, or, for a #local, only its enclosing declaration's file. The before side is the one
// movedSide names; the nets and drivers spell the unmoved paths.
func leftoverFixedSet(before *typeCheckedSide, tg target, nets []byte, drivers map[string][]byte,
	m *renameMap) map[string]bool {
	declared := before.fset.Position(tg.obj.Pos()).Filename
	dir := path.Dir(declared)
	fixed := scanList(m)
	referencing := referencingFiles(before, tg.id)
	if m.goNames[tg.entry].path.hasLocal {
		fixed[declared] = true
	} else {
		maps.Copy(fixed, referencing)
		for name := range before.files {
			if path.Dir(name) == dir {
				fixed[name] = true
			}
		}
	}
	maps.Copy(fixed, netsPlantingInto(nets, dir, referencing, m))
	importPath := strings.TrimSuffix(tg.obj.Pkg().Path(), "_test")
	if below, ok := strings.CutSuffix(importPath, "/"+dir); ok {
		importPath = below + "/" + unmovedDirectory(dir, m)
	}
	for name, body := range drivers {
		if strings.HasPrefix(name, driversDir) && slices.ContainsFunc(driverStrings(name, body), func(s string) bool {
			return namesPackage(s, dir, importPath, before.files, m)
		}) {
			fixed[name] = true
		}
	}
	return fixed
}

// scanList is the map's scan paths as a set, never nil.
func scanList(m *renameMap) map[string]bool {
	listed := map[string]bool{}
	for _, p := range m.scan {
		listed[p] = true
	}
	return listed
}

// netsPlantingInto keys "gate/nets.json#<id>" each net whose mutation names a path in dir, whose pkg is dir, or
// any of whose named files is referencing. The nets are the before side's, so each path is read under the moves.
func netsPlantingInto(nets []byte, dir string, referencing map[string]bool, m *renameMap) map[string]bool {
	planting := map[string]bool{}
	for _, net := range netObjects(nets) {
		paths := netPaths(net)
		inDir := slices.ContainsFunc(paths, func(p string) bool {
			return path.Dir(movedPath(p, m)) == dir || referencing[movedPath(p, m)]
		})
		if inDir || net.has("pkg") && movedPath(path.Clean(net.stringAt("pkg")), m) == dir {
			planting[netsFile+"#"+net.stringAt("id")] = true
		}
	}
	return planting
}

// referencingFiles are the type-checked files at the before side holding an identifier that defines or uses the
// object whose objectID is id.
func referencingFiles(before *typeCheckedSide, id string) map[string]bool {
	files := map[string]bool{}
	for name, f := range before.files {
		info := before.typeInfoOfFile(name)
		ast.Inspect(f, func(n ast.Node) bool {
			ident, ok := n.(*ast.Ident)
			if !ok || files[name] {
				return !files[name]
			}
			obj := info.Defs[ident]
			if obj == nil {
				obj = info.Uses[ident]
			}
			if obj != nil && before.objectID(originOf(obj)) == id {
				files[name] = true
			}
			return true
		})
	}
	return files
}

// netPaths are the files a net's mutation names (gate/bench/nets.py's _paths): its file, or the path of each
// "--- " / "+++ " header pair of its patch, the a/ and b/ prefixes dropped when both carry them. A hunk line that
// reads like a header pair only adds a path, which widens the fixed set.
func netPaths(net *jsonObject) []string {
	if !net.has("patch") {
		return []string{net.stringAt("file")}
	}
	var paths []string
	lines := strings.Split(net.stringAt("patch"), "\n")
	for i := 0; i+1 < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "--- ") || !strings.HasPrefix(lines[i+1], "+++ ") {
			continue
		}
		old, _, _ := strings.Cut(lines[i][4:], "\t")
		added, _, _ := strings.Cut(lines[i+1][4:], "\t")
		if strings.HasPrefix(old, "a/") && strings.HasPrefix(added, "b/") {
			added = added[2:]
		}
		paths = append(paths, added)
	}
	return paths
}

// driverStrings are a driver's string values: a Go file's STRING tokens unquoted, any other file's quoted spans
// (textLineParts' approximation) without their quotes.
func driverStrings(name string, body []byte) []string {
	var values []string
	if strings.HasSuffix(name, ".go") {
		for _, tok := range goTokens(body) {
			if v, err := strconv.Unquote(tok.text); tok.kind == token.STRING && err == nil {
				values = append(values, v)
			}
		}
		return values
	}
	for line := range strings.SplitSeq(string(body), "\n") {
		code, spans := textLineParts(line)
		for _, s := range spans {
			values = append(values, strings.Trim(code[s.start:s.end], `"'`))
		}
	}
	return values
}

// namesPackage reports whether a driver's string names the package: the directory itself, a path directly in it
// (in the root directory only a file the before side type-checks, so a bare word is no path), or the import path as
// a whole word not followed by '/' (a subpackage). The string spells unmoved paths.
func namesPackage(s, dir, importPath string, files map[string]*ast.File, m *renameMap) bool {
	clean := movedPath(path.Clean(s), m)
	if clean == dir || path.Dir(clean) == dir && (dir != "." || files[clean] != nil) {
		return true
	}
	return slices.ContainsFunc(wordOccurrences(s, importPath), func(at int) bool {
		end := at + len(importPath)
		return end == len(s) || s[end] != '/'
	})
}

// fenceRefusals refuses each rename of an exported package-level object of package P whose old and new spellings
// disagree on a prefix that tools/importcheck/rules.json's fences (or test_fences) list for an importer of P: a
// fence names the identifiers an importer may select from P, so the rename moves the object across it. A member
// is selected through its type's name, which a member rename leaves unchanged.
func fenceRefusals(m *renameMap, targets []target, rules []byte, module string) []string {
	top, msg := decodeMap(rules)
	if msg != "" {
		return []string{"tools/importcheck/rules.json does not decode: " + msg}
	}
	var refused []string
	for _, tg := range targets {
		g := m.goNames[tg.entry]
		if len(g.path.scope) != 1 || g.path.hasLocal || !tg.obj.Exported() {
			continue
		}
		dir := strings.TrimPrefix(strings.TrimPrefix(tg.obj.Pkg().Path(), module), "/")
		old := g.path.lastName()
		for _, table := range []string{"fences", "test_fences"} {
			for importer, prefix := range fencesOn(top, table, dir) {
				if strings.HasPrefix(old, prefix) != strings.HasPrefix(g.to, prefix) {
					refused = append(refused, fmt.Sprintf("go[%d]: %s → %s crosses the import fence %s → %s prefix %q",
						tg.entry, old, g.to, importer, dir, prefix))
				}
			}
		}
	}
	slices.Sort(refused)
	return slices.Compact(refused)
}

// fencesOn yields each importer's fenced prefix for the imported directory dir in rules' table.
func fencesOn(rules *jsonObject, table, dir string) func(yield func(importer, prefix string) bool) {
	return func(yield func(importer, prefix string) bool) {
		importers, _ := rules.vals[table].(*jsonObject)
		if importers == nil {
			return
		}
		for _, importer := range importers.keys {
			fenced, _ := importers.vals[importer].(*jsonObject)
			if fenced == nil {
				continue
			}
			for _, prefix := range fenced.stringListAt(dir) {
				if !yield(importer, prefix) {
					return
				}
			}
		}
	}
}
