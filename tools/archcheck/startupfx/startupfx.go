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
//   - R4: no //go:linkname directive (it lets a variable alias state outside the type checker's view) and no //go:debug
//     directive (it sets how the whole binary of its file runs, from its start on, so code that moves to another file
//     runs under another setting).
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
	godebugText  = "//go:debug directive; cep's Go code has no go:debug"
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

// Load is a new Loader's Load.
func Load(root string) (*Tree, error) { return NewLoader().Load(root) }

// Load reads every Go file under root. Files below a directory holding a go.mod are type-checked with that module's
// packages, so calls are followed from source; a file outside any module, one this machine's build leaves out and one
// whose package does not type-check are judged by their syntax alone, and any call in one of their initialisers is
// refused.
func (l *Loader) Load(root string) (*Tree, error) { return l.LoadListed(root, nil) }

// LoadListed is Load for a root whose own module the caller has listed already: listing is the standard output of a go
// list -deps -test -json ./... that succeeded there, under the Go environment listCommand sets and with at least the
// fields it asks for. A nil listing is asked for as Load does.
func (l *Loader) LoadListed(root string, listing []byte) (*Tree, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	files, modules, err := walk(abs)
	if err != nil {
		return nil, err
	}
	t := &Tree{programs: map[string]*program{}}
	for _, m := range modules {
		var listed []byte
		if m == "." {
			listed = listing
		}
		if t.programs[m], err = l.loadModule(filepath.Join(abs, filepath.FromSlash(m)), listed); err != nil {
			return nil, err
		}
	}
	for _, rel := range t.withLinked(abs, files) {
		s, err := read(abs, rel, t.programs[moduleOf(rel, modules)])
		if err != nil {
			return nil, err
		}
		t.sources = append(t.sources, s)
	}
	return t, nil
}

// withLinked adds to files, sorted, each file of a module's own package the walk left out though an import links it:
// one in a testdata directory, under a name starting with "_", or behind a symbolic link.
func (t *Tree) withLinked(root string, files []string) []string {
	for _, p := range t.programs {
		for name, ks := range p.byFile {
			rel, err := filepath.Rel(root, name)
			if rel = filepath.ToSlash(rel); err == nil && ks[0].entry.isMain() && !slices.Contains(files, rel) {
				files = append(files, rel)
			}
		}
	}
	slices.Sort(files)
	return files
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

// source is one judged file: the packages of prog holding it, the package itself and each test variant, or none and the
// reason.
type source struct {
	untyped string
	rel     string // the file below the root
	abs     string
	fset    *token.FileSet
	file    *ast.File // the first package's syntax
	prog    *program
	ks      []*pkg
}

// read finds rel's syntax in the packages of prog holding it, or parses it when none does (prog is nil outside any
// module) and tells prog which names it rebinds.
func read(root, rel string, prog *program) (source, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if prog != nil && len(prog.byFile[abs]) > 0 {
		ks := prog.byFile[abs]
		return source{rel: rel, abs: abs, fset: prog.fset, file: ks[0].fileAt(abs), prog: prog, ks: ks}, nil
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, abs, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return source{}, fmt.Errorf("%s: %w", rel, err)
	}
	s := source{rel: rel, abs: abs, fset: fset, file: f, untyped: "in a file outside any module"}
	if prog == nil {
		return s, nil
	}
	markNames(f, prog.untyped)
	prog.markElsewhere(filepath.Dir(abs), f)
	s.untyped = "in a file this machine's build leaves out"
	if why, ok := prog.broken[abs]; ok {
		s.untyped = "in a package that does not type-check (" + why + ")"
	}
	return s, nil
}

// findings judges the file: R1, R3 and R4 by its syntax, R2 in each package holding it. A package's test files may give
// its types methods, so one initialiser may run other code in a test variant than in the package itself.
func (s source) findings() []Finding {
	at := func(pos token.Pos, msg string) Finding {
		return Finding{File: s.rel, Line: s.fset.PositionFor(pos, false).Line, Message: msg}
	}
	out := syntaxFindings(s.file, at)
	for _, r := range s.refusals() {
		if f := at(r.pos, r.name+" has a start-up effect: "+r.reason); !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// refusals are the file's package-level variables with an effect, in each package holding it.
func (s source) refusals() []refusal {
	var out []refusal
	for _, k := range s.ks {
		for _, spec := range packageVars(k.fileAt(s.abs)) {
			out = append(out, s.judgeSpec(k, spec)...)
		}
	}
	if len(s.ks) == 0 {
		for _, spec := range packageVars(s.file) {
			out = append(out, s.judgeSpec(nil, spec)...)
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
			switch {
			case strings.HasPrefix(c.Text, "//go:linkname"):
				out = append(out, at(c.Pos(), linknameText))
			case strings.HasPrefix(c.Text, "//go:debug"):
				out = append(out, at(c.Pos(), godebugText))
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
