// Package startupfx holds the rule that cep's Go code has no start-up effects, shared by archcheck (the gate) and
// astequal (the move proof, which checks it on both sides of the commit it proves).
//
// Every Go file under the root is judged, production and test alike, found by walking the tree rather than by the
// build's file list, so a file a build constraint leaves out on this machine is judged too. Left out: testdata and
// vendor trees and the directories and files the go command itself ignores (a name starting with "." or "_").
//
//   - R1: no init function.
//   - R2: every package-level variable's initialiser is pure: it computes a value and does nothing else (judge.go).
//   - R3: no cgo (no import of "C").
//   - R4: no //go:linkname directive (it lets a variable alias state outside the type checker's view).
//
// The judge fails closed: a form it does not recognise is an effect.
package startupfx

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Finding is one breach of the rule: a root-relative file, a line and what is wrong there.
type Finding struct {
	File    string
	Line    int
	Message string
}

// String is the finding as "<file>:<line>: <message>".
func (f Finding) String() string { return f.File + ":" + strconv.Itoa(f.Line) + ": " + f.Message }

// The findings' fixed texts.
const (
	initText     = "init function; cep's Go code has no init functions"
	cgoText      = `imports "C"; cep's Go code has no cgo`
	linknameText = "//go:linkname directive; cep's Go code has no linkname"
)

// Tree is every judged file under a root, with the packages each module there links.
type Tree struct {
	sources  []source
	programs map[string]*program // by module directory
}

// Check judges every Go file under root and gives its findings sorted by file, line and message.
func Check(root string) ([]Finding, error) {
	t, err := Load(root)
	if err != nil {
		return nil, err
	}
	return t.Findings(), nil
}

// Load reads every Go file under root. Files below a directory holding a go.mod are type-checked with that module's
// packages, so calls are followed from source; a file outside any module, one this machine's build leaves out and one
// whose package does not type-check are judged by their syntax alone, and any call in one of their initialisers is
// refused.
func Load(root string) (*Tree, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	files, modules, err := walk(abs)
	if err != nil {
		return nil, err
	}
	t := &Tree{sources: make([]source, len(files)), programs: map[string]*program{}}
	for _, m := range modules {
		if t.programs[m], err = loadModule(filepath.Join(abs, filepath.FromSlash(m))); err != nil {
			return nil, err
		}
	}
	for i, rel := range files {
		if t.sources[i], err = read(abs, rel, t.programs[moduleOf(rel, modules)]); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// Findings are the rule's breaches in the tree, sorted by file, line and message.
func (t *Tree) Findings() []Finding {
	var out []Finding
	for _, s := range t.sources {
		out = append(out, s.findings()...)
	}
	slices.SortFunc(out, func(a, b Finding) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), strings.Compare(a.Message, b.Message))
	})
	return out
}

// skipped reports a name the walk leaves out: testdata and vendor directories, and what the go command ignores.
func skipped(name string, dir bool) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
		dir && (name == "testdata" || name == "vendor")
}

// walk gives the root-relative Go files under root and the root-relative directories holding a go.mod ("." for
// root), each sorted.
func walk(root string) (files, modules []string, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir() && rel != "." && skipped(d.Name(), true):
			return filepath.SkipDir
		case d.IsDir():
		case d.Name() == "go.mod":
			modules = append(modules, filepath.ToSlash(filepath.Dir(rel)))
		case strings.HasSuffix(d.Name(), ".go") && !skipped(d.Name(), false):
			files = append(files, rel)
		}
		return nil
	})
	slices.Sort(files)
	slices.Sort(modules)
	return files, modules, err
}

// moduleOf is the innermost module directory holding rel, or "" when none does.
func moduleOf(rel string, modules []string) string {
	best := ""
	for _, m := range modules {
		if (m == "." || strings.HasPrefix(rel, m+"/")) && (best == "" || len(m) > len(best)) {
			best = m
		}
	}
	return best
}

// source is one judged file: its package in prog, or k nil and the reason when no package of prog holds it.
type source struct {
	untyped string
	rel     string
	fset    *token.FileSet
	file    *ast.File
	prog    *program
	k       *pkg
}

// read finds rel's syntax in the package of prog holding it, or parses it when none does (prog is nil outside any
// module) and tells prog which names it rebinds.
func read(root, rel string, prog *program) (source, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if prog != nil && prog.byFile[abs] != nil {
		k := prog.byFile[abs]
		return source{rel: rel, fset: prog.fset, file: k.files[slices.Index(k.names, abs)], prog: prog, k: k}, nil
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, abs, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return source{}, fmt.Errorf("%s: %w", rel, err)
	}
	s := source{rel: rel, fset: fset, file: f, untyped: "in a file outside any module"}
	if prog == nil {
		return s, nil
	}
	markNames(f, prog.untyped)
	s.untyped = "in a file this machine's build leaves out"
	if why, ok := prog.broken[abs]; ok {
		s.untyped = "in a package that does not type-check (" + why + ")"
	}
	return s, nil
}

// findings judges the file: R1, R3 and R4 by its syntax, R2 with its type-checked package when it has one.
func (s source) findings() []Finding {
	at := func(pos token.Pos, msg string) Finding {
		return Finding{File: s.rel, Line: s.fset.Position(pos).Line, Message: msg}
	}
	out := syntaxFindings(s.file, at)
	for _, spec := range packageVars(s.file) {
		for _, r := range s.judgeSpec(spec) {
			out = append(out, at(r.pos, r.name+" has a start-up effect: "+r.reason))
		}
	}
	return out
}

// syntaxFindings are R1, R3 and R4 in f.
func syntaxFindings(f *ast.File, at func(token.Pos, string) Finding) []Finding {
	var out []Finding
	for _, d := range f.Decls {
		if isInit(d) {
			out = append(out, at(d.Pos(), initText))
		}
	}
	if spec := importsC(f); spec != nil {
		out = append(out, at(spec.Pos(), cgoText))
	}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:linkname") {
				out = append(out, at(c.Pos(), linknameText))
			}
		}
	}
	return out
}

// isInit reports an init function.
func isInit(d ast.Decl) bool {
	fd, ok := d.(*ast.FuncDecl)
	return ok && fd.Recv == nil && fd.Name.Name == "init"
}

// importsC is f's first import of "C", or nil.
func importsC(f *ast.File) *ast.ImportSpec {
	for _, spec := range f.Imports {
		if spec.Path.Value == `"C"` || spec.Path.Value == "`C`" {
			return spec
		}
	}
	return nil
}

// packageVars are f's package-level var specs.
func packageVars(f *ast.File) []*ast.ValueSpec {
	var out []*ast.ValueSpec
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			for _, s := range gd.Specs {
				out = append(out, s.(*ast.ValueSpec))
			}
		}
	}
	return out
}
