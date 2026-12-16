package startupfx

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// listEntry is the part of one `go list -json` entry the loader reads.
type listEntry struct {
	ImportPath string
	Name       string
	Dir        string
	GoFiles    []string
	// the files the build leaves out, those importing "C" among them since cgo is off
	IgnoredGoFiles []string
	ImportMap      map[string]string
	Module         *struct{ Main bool }
	Error          *struct{ Err string }
}

// isMain reports a package of the module being loaded.
func (e listEntry) isMain() bool { return e.Module != nil && e.Module.Main }

// path is the import path without a test variant's suffix.
func (e listEntry) path() string {
	path, _, _ := strings.Cut(e.ImportPath, " ")
	return path
}

// pkg is one package (or test variant) the go command builds, parsed and type-checked from its source. A library's
// function bodies are type-checked only when the judge first reads one (withBodies): few of them ever are, and they are
// most of what a module links.
type pkg struct {
	entry listEntry
	files []*ast.File
	names []string // the absolute path of each of files
	types *types.Package
	// imports are the packages its import paths led to when it was checked
	imports map[string]*pkg
	info    *types.Info // the bodies' too, once bodies is set
	bodies  bool
	fault   string // why the bodies do not type-check, or ""
	// changed are the names of a library's variables its own code may change after its start-up (changedAtHome), once
	// gathered
	changed map[string]bool
}

// fileAt is the syntax of k's file at the absolute path abs.
func (k *pkg) fileAt(abs string) *ast.File { return k.files[slices.Index(k.names, abs)] }

// Loader loads trees one after another and keeps the library packages they link: two sides of a commit link the same
// ones, and they are most of what loading a tree costs. The zero value is not ready; one Loader is for one goroutine.
type Loader struct {
	fset      *token.FileSet
	libraries map[string]*pkg               // by library
	decls     map[*types.Func]*ast.FuncDecl // every declared function and method
	owner     map[*ast.FuncDecl]*pkg        // the package declaring each of decls
	initial   map[*types.Var]ast.Expr       // the single initialiser of each package-level variable that has one
	initPkg   map[*types.Var]*pkg           // the package declaring each of initial
}

// NewLoader is a Loader that has loaded nothing.
func NewLoader() *Loader {
	return &Loader{fset: token.NewFileSet(), libraries: map[string]*pkg{}, decls: map[*types.Func]*ast.FuncDecl{},
		owner: map[*ast.FuncDecl]*pkg{}, initial: map[*types.Var]ast.Expr{}, initPkg: map[*types.Var]*pkg{}}
}

// program is every package one module's packages and tests link, each type-checked from source in one universe, so
// a call is followed into any of them, the standard library's included.
type program struct {
	*Loader
	byPath  map[string]*pkg     // by go list's import path, test variants' suffixes kept
	byFile  map[string][]*pkg   // the module's package and test variants holding each absolute file
	broken  map[string]string   // why a package did not load, by import path and by each absolute file
	memo    map[ast.Node]string // each judged function declaration's or literal's first effect, "" for none
	onStack map[ast.Node]int    // those being judged, by depth
	main    map[string]string   // the directory of each of the module's own packages, by import path
	other   elsewhere           // what the module's files that no loaded package holds declare
	rebound map[string]bool     // the variables the module's code rebinds (rebound.go), once gathered
	library map[string]bool     // the names the libraries' code rebinds, once gathered
	abroad  map[string]varUse   // what the libraries do with each other's names (usesAbroad), once gathered
	// starting is the import path of the library whose own start-up is being judged (StartupWork), else ""
	starting string
	untyped  map[string]bool // the names the module's files that no loaded package holds rebind or declare
}

// listCommand is `go list` over the module at dir under the gate's Go environment: cgo off, so every package is read
// from its Go files alone.
func listCommand(dir string) *exec.Cmd {
	cmd := exec.Command("go", "list", "-e", "-deps", "-test",
		"-json=ImportPath,Name,Dir,GoFiles,IgnoredGoFiles,ImportMap,Module,Error", "./...")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "PWD="+dir,
		"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	return cmd
}

// listModule runs go list in the module at dir and decodes its entries, dependencies first.
func listModule(dir string) ([]listEntry, error) {
	cmd := listCommand(dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("go list in %s: %s", dir, cmp.Or(first, err.Error()))
	}
	var entries []listEntry
	dec := jsontext.NewDecoder(bytes.NewReader(out))
	for {
		var e listEntry
		if err := json.UnmarshalDecode(dec, &e); err != nil {
			if errors.Is(err, io.EOF) {
				return entries, nil
			}
			return nil, fmt.Errorf("go list in %s: %w", dir, err)
		}
		entries = append(entries, e)
	}
}

// loadModule type-checks every package go list names for the module at dir, the test variants included and the
// synthesized test mains left out. A package that does not load is left out with its reason, and so is each that
// imports it: their files are judged by syntax alone.
func (l *Loader) loadModule(dir string) (*program, error) {
	entries, err := listModule(dir)
	if err != nil {
		return nil, err
	}
	p := &program{Loader: l, byPath: map[string]*pkg{}, byFile: map[string][]*pkg{}, memo: map[ast.Node]string{},
		onStack: map[ast.Node]int{},
		main:    map[string]string{}, other: elsewhere{map[[2]string]bool{}, map[string]bool{}},
		untyped: map[string]bool{}, broken: map[string]string{}}
	for _, e := range entries {
		if e.Name == "main" && strings.HasSuffix(e.ImportPath, ".test") {
			continue
		}
		if err := p.add(e); err != nil {
			p.markBroken(e, err)
		}
	}
	return p, nil
}

// add loads one entry: a library the Loader holds already as it is, any other package from its source.
func (p *program) add(e listEntry) error {
	k := p.libraries[e.library()]
	if k == nil || !p.linksAs(k, e) {
		var err error
		if k, err = p.check(e); err != nil {
			return err
		}
		p.index(k)
	}
	p.byPath[e.ImportPath] = k
	if !e.isMain() {
		p.libraries[e.library()] = k
		return nil
	}
	p.main[e.path()] = e.Dir
	for _, name := range k.names {
		p.byFile[name] = append(p.byFile[name], k)
	}
	return nil
}

// library identifies a package outside the module by its source: "" for one of the module's, which is never shared.
func (e listEntry) library() string {
	if e.isMain() {
		return ""
	}
	return strings.Join(append([]string{e.ImportPath, e.Dir}, e.GoFiles...), "\x00")
}

// linksAs reports whether e's imports lead, in this program, to the packages the loaded library k was checked with.
func (p *program) linksAs(k *pkg, e listEntry) bool {
	for path, imported := range k.imports {
		if p.byPath[cmp.Or(e.ImportMap[path], path)] != imported {
			return false
		}
	}
	return e.Error == nil
}

// check parses and type-checks one entry, whose imports go list placed before it.
func (p *program) check(e listEntry) (*pkg, error) {
	if e.Error != nil {
		return nil, errors.New(e.Error.Err)
	}
	k := &pkg{entry: e, imports: map[string]*pkg{}, bodies: e.isMain(),
		info: &types.Info{Defs: map[*ast.Ident]types.Object{}}}
	mode := parser.SkipObjectResolution
	if k.bodies {
		k.info, mode = fullInfo(), mode|parser.ParseComments // R4 reads the module's comments
	}
	for _, name := range e.GoFiles {
		abs := filepath.Join(e.Dir, name)
		f, err := parser.ParseFile(p.fset, abs, nil, mode)
		if err != nil {
			return nil, err
		}
		k.files, k.names = append(k.files, f), append(k.names, abs)
	}
	var err error
	if k.types, err = p.typeCheck(k, k.info); err != nil {
		return nil, err
	}
	return k, nil
}

// fullInfo holds what the judge reads of a body.
func fullInfo() *types.Info {
	return &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
}

// typeCheck type-checks k's files into info, its function bodies only when k.bodies.
func (p *program) typeCheck(k *pkg, info *types.Info) (*types.Package, error) {
	conf := types.Config{Importer: importerFor(p, k), Sizes: types.SizesFor("gc", runtime.GOARCH),
		IgnoreFuncBodies: !k.bodies}
	return conf.Check(k.entry.path(), p.fset, k.files, info)
}

// withBodies is k with its function bodies type-checked, the first time by checking it again: its declarations get
// new objects beside those its importers hold, and both lead to the same syntax. A body that does not type-check, which
// a library that builds never has, is k's fault.
func (p *program) withBodies(k *pkg) *pkg {
	if k.bodies {
		return k
	}
	k.bodies = true
	info := fullInfo()
	if _, err := p.typeCheck(k, info); err != nil {
		k.fault = err.Error()
		return k
	}
	k.info = info
	p.index(k)
	return k
}

// markBroken records why e did not load for each of its files: the type checker's message without its position, or
// the first line of go list's or the parser's.
func (p *program) markBroken(e listEntry, err error) {
	why, _, _ := strings.Cut(err.Error(), "\n")
	if te, ok := errors.AsType[types.Error](err); ok {
		why = te.Msg
	}
	p.broken[e.ImportPath] = why
	for _, name := range e.GoFiles {
		p.broken[filepath.Join(e.Dir, name)] = why
	}
}

// index records k's function declarations and package-level initialisers.
func (l *Loader) index(k *pkg) {
	for _, f := range k.files {
		for _, d := range f.Decls {
			l.indexDecl(k, d)
		}
	}
}

func (l *Loader) indexDecl(k *pkg, d ast.Decl) {
	if fd, ok := d.(*ast.FuncDecl); ok {
		if fn, ok := k.info.Defs[fd.Name].(*types.Func); ok {
			l.decls[fn], l.owner[fd] = fd, k
		}
		return
	}
	gd, ok := d.(*ast.GenDecl)
	if !ok || gd.Tok != token.VAR {
		return
	}
	for _, s := range gd.Specs {
		vs := s.(*ast.ValueSpec)
		if len(vs.Values) != len(vs.Names) {
			continue
		}
		for i, n := range vs.Names {
			if v, ok := k.info.Defs[n].(*types.Var); ok {
				l.initial[v], l.initPkg[v] = vs.Values[i], k
			}
		}
	}
}

// importerFunc adapts a function to types.Importer.
type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// importerFor resolves k's imports through its ImportMap (vendored and test-variant paths) to the packages already
// checked, and records them.
func importerFor(p *program, k *pkg) types.Importer {
	return importerFunc(func(path string) (*types.Package, error) {
		if path == "unsafe" {
			return types.Unsafe, nil
		}
		key := cmp.Or(k.entry.ImportMap[path], path)
		if imported := p.byPath[key]; imported != nil {
			k.imports[path] = imported
			return imported.types, nil
		}
		return nil, fmt.Errorf("%s imports %s, which go list did not place before it", k.entry.ImportPath, key)
	})
}

// objectIn is the object fun names in the package declaring the package-level variable v.
func (p *program) objectIn(v *types.Var, fun ast.Expr) types.Object {
	return p.walker(p.withBodies(p.initPkg[v]), nil).callee(fun)
}
