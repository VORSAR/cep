package main

import (
	"fmt"
	"go/scanner"
	"go/token"
	"maps"
	"path"
	"slices"
	"strings"
)

// commandDirective is one //go:embed or //go:generate line: the repo-relative path of its file and the text after
// the directive's name.
type commandDirective struct{ file, arguments string }

// sideDirectives are the //go:embed and //go:generate lines of every .go file of the side, compiled by a unit or
// not (another platform's, one under an unmet build constraint), by file then source order: each line comment that
// starts one, read by go/scanner, so a string's text is never one.
func sideDirectives(s side) []commandDirective {
	var found []commandDirective
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		body := s.files[name]
		var sc scanner.Scanner
		sc.Init(token.NewFileSet().AddFile(name, -1, len(body)), body, nil, scanner.ScanComments)
		for {
			_, tok, text := sc.Scan()
			if tok == token.EOF {
				break
			}
			for _, prefix := range []string{"//go:embed", "//go:generate"} {
				if arguments, ok := strings.CutPrefix(text, prefix); ok && tok == token.COMMENT {
					found = append(found, commandDirective{file: name, arguments: arguments})
				}
			}
		}
	}
	return found
}

// directiveRefusals returns design note §2.7's refusals over the before side (beforeSide its files, before its type
// check): for each files[] entry, then each go[]
// entry, a //go:embed or //go:generate line that names the moved file (directive.namesFile), or that spells the
// object's old name as a whole word in a package the map touches: one that declares a renamed object or holds an old
// or new path of a moved file.
func directiveRefusals(before *typeCheckedSide, beforeSide side, m *renameMap, targets []target) []string {
	directives := sideDirectives(beforeSide)
	if len(directives) == 0 {
		return nil
	}
	var refused []string
	for i, move := range m.files {
		if slices.ContainsFunc(directives, func(d commandDirective) bool { return d.namesFile(move) }) {
			refused = append(refused, fmt.Sprintf("files[%d]: a //go:embed or //go:generate line names %s", i,
				path.Base(move.from)))
		}
	}
	touched := before.touchedPackageDirs(m, targets)
	for _, tg := range targets {
		old := m.goNames[tg.entry].path.lastName()
		if slices.ContainsFunc(directives, func(d commandDirective) bool {
			return touched[path.Dir(d.file)] && len(wordOccurrences(d.arguments, old)) > 0
		}) {
			refused = append(refused, fmt.Sprintf("go[%d]: a //go:embed or //go:generate line names %s", tg.entry, old))
		}
	}
	return refused
}

// touchedPackageDirs are the directories of the packages that declare a renamed object or hold an old or a new path
// of a files[] entry.
func (c *typeCheckedSide) touchedPackageDirs(m *renameMap, targets []target) map[string]bool {
	dirs := map[string]bool{}
	for _, move := range m.files {
		dirs[path.Dir(move.from)], dirs[path.Dir(move.to)] = true, true
	}
	for _, tg := range targets {
		dirs[path.Dir(c.fset.Position(tg.obj.Pos()).Filename)] = true
	}
	return dirs
}

// namesFile reports whether the directive names the moved file: its base name as a whole word in a directive of the
// file's own directory, or an argument that is a pattern the file enters or leaves — it matches the old or the new
// path, relative to the directive's directory, or a directory holding that path (go:embed takes a directory's files).
func (d commandDirective) namesFile(move pathMove) bool {
	dir := path.Dir(d.file)
	if path.Dir(move.from) == dir && len(wordOccurrences(d.arguments, path.Base(move.from))) > 0 {
		return true
	}
	for pattern := range strings.FieldsSeq(d.arguments) {
		pattern = path.Clean(strings.TrimPrefix(strings.Trim(pattern, "\"`"), "all:"))
		for _, moved := range []string{move.from, move.to} {
			if rel, ok := relativeTo(dir, moved); ok && matchesPathOrParent(pattern, rel) {
				return true
			}
		}
	}
	return false
}

// relativeTo is the path p below the directory dir ("." is the repository's root); ok is false when it is not below.
func relativeTo(dir, p string) (rel string, ok bool) {
	if dir == "." {
		return p, true
	}
	return strings.CutPrefix(p, dir+"/")
}

// matchesPathOrParent reports whether pattern (path.Match's syntax) matches rel or a directory above it, "." being
// the topmost.
func matchesPathOrParent(pattern, rel string) bool {
	for {
		if ok, err := path.Match(pattern, rel); pattern == rel || ok && err == nil {
			return true
		}
		if rel == "." {
			return false
		}
		rel = path.Dir(rel)
	}
}
