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
	Error          *struct{ Err string }
}

// pkg is one package (or test variant) the go command builds, parsed and type-checked from its source.
type pkg struct {
	entry listEntry
	files []*ast.File
	names []string // the absolute path of each of files
	info  *types.Info
	types *types.Package
}

// program is every package one module's packages and tests link, each type-checked from source in one universe, so
// a call is followed into any of them, the standard library's included.
type program struct {
	fset    *token.FileSet
	byPath  map[string]*pkg               // by go list's import path, test variants' suffixes kept
	byFile  map[string]*pkg               // the package (the first in go list's order) holding each absolute file
	decls   map[*types.Func]*ast.FuncDecl // every declared function and method
	owner   map[*ast.FuncDecl]*pkg        // the package declaring each of decls
	broken  map[string]string             // why a package did not load, by import path and by each absolute file
	initial map[*types.Var]ast.Expr       // the single initialiser of each package-level variable that has one
	initPkg map[*types.Var]*pkg           // the package declaring each of initial
	memo    map[types.Object]string       // each judged function's (or function variable's) first effect, "" for none
	onStack map[types.Object]int          // those being judged, by depth
	rebound map[string]bool               // the package-level variables some code rebinds (rebound.go), once gathered
	untyped map[string]bool               // the names the files no loaded package holds rebind
}

// listCommand is `go list` over the module at dir under the gate's Go environment: cgo off, so every package is read
// from its Go files alone.
func listCommand(dir string) *exec.Cmd {
	cmd := exec.Command("go", "list", "-e", "-deps", "-test",
		"-json=ImportPath,Name,Dir,GoFiles,IgnoredGoFiles,ImportMap,Error", "./...")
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
func loadModule(dir string) (*program, error) {
	entries, err := listModule(dir)
	if err != nil {
		return nil, err
	}
	p := &program{fset: token.NewFileSet(), byPath: map[string]*pkg{}, byFile: map[string]*pkg{},
		decls: map[*types.Func]*ast.FuncDecl{}, owner: map[*ast.FuncDecl]*pkg{}, initial: map[*types.Var]ast.Expr{},
		initPkg: map[*types.Var]*pkg{}, memo: map[types.Object]string{},
		onStack: map[types.Object]int{}, untyped: map[string]bool{}, broken: map[string]string{}}
	for _, e := range entries {
		if e.Name == "main" && strings.HasSuffix(e.ImportPath, ".test") {
			continue
		}
		k, err := p.check(e)
		if err != nil {
			p.markBroken(e, err)
			continue
		}
		p.byPath[e.ImportPath] = k
		p.index(k)
	}
	return p, nil
}

// check parses and type-checks one entry, whose imports go list placed before it.
func (p *program) check(e listEntry) (*pkg, error) {
	if e.Error != nil {
		return nil, errors.New(e.Error.Err)
	}
	k := &pkg{entry: e, info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
		Instances: map[*ast.Ident]types.Instance{},
	}}
	for _, name := range e.GoFiles {
		abs := filepath.Join(e.Dir, name)
		f, err := parser.ParseFile(p.fset, abs, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		k.files, k.names = append(k.files, f), append(k.names, abs)
	}
	conf := types.Config{Importer: importerFor(p, e), Sizes: types.SizesFor("gc", runtime.GOARCH)}
	path, _, _ := strings.Cut(e.ImportPath, " ")
	var err error
	if k.types, err = conf.Check(path, p.fset, k.files, k.info); err != nil {
		return nil, err
	}
	return k, nil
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

// index records k's files, function declarations and package-level initialisers.
func (p *program) index(k *pkg) {
	for i, f := range k.files {
		if p.byFile[k.names[i]] == nil {
			p.byFile[k.names[i]] = k
		}
		for _, d := range f.Decls {
			p.indexDecl(k, d)
		}
	}
}

func (p *program) indexDecl(k *pkg, d ast.Decl) {
	if fd, ok := d.(*ast.FuncDecl); ok {
		if fn, ok := k.info.Defs[fd.Name].(*types.Func); ok {
			p.decls[fn], p.owner[fd] = fd, k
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
				p.initial[v], p.initPkg[v] = vs.Values[i], k
			}
		}
	}
}

// importerFunc adapts a function to types.Importer.
type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// importerFor resolves e's imports through its ImportMap (vendored and test-variant paths) to the packages already
// checked.
func importerFor(p *program, e listEntry) types.Importer {
	return importerFunc(func(path string) (*types.Package, error) {
		if path == "unsafe" {
			return types.Unsafe, nil
		}
		key := cmp.Or(e.ImportMap[path], path)
		if k := p.byPath[key]; k != nil {
			return k.types, nil
		}
		return nil, fmt.Errorf("%s imports %s, which go list did not place before it", e.ImportPath, key)
	})
}

// objectIn is the object fun names in the package declaring the package-level variable v.
func (p *program) objectIn(v *types.Var, fun ast.Expr) types.Object {
	return p.walker(p.initPkg[v], nil).callee(fun)
}
