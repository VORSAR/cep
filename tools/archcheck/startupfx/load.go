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
	Standard       bool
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

// Loader loads trees one after another and keeps the standard library's packages they link: every tree links the same
// ones, and they are most of what loading a tree costs. It keeps nothing else of a tree: another library may be a
// directory of the tree itself, which the next tree in its place holds other files in. The zero value is not ready; one
// Loader, with the trees it loaded, is for one goroutine at a time.
type Loader struct {
	fset     *token.FileSet
	standard map[string]*pkg // by standardKey
	declared declarations    // the packages of standard
}

// NewLoader is a Loader that has loaded nothing.
func NewLoader() *Loader {
	return &Loader{fset: token.NewFileSet(), standard: map[string]*pkg{}, declared: newDeclarations()}
}

// declarations lead from what code names to the source that declares it, in the packages added to them.
type declarations struct {
	funcs map[*types.Func]funcSource // every function and method
	vars  map[*types.Var]varSource   // each package-level variable that has a single initialiser
}

// funcSource is a function's or method's declaration and the package holding it.
type funcSource struct {
	k    *pkg
	decl *ast.FuncDecl
}

// varSource is a package-level variable's initialiser and the package declaring the variable.
type varSource struct {
	k     *pkg
	value ast.Expr
}

func newDeclarations() declarations {
	return declarations{funcs: map[*types.Func]funcSource{}, vars: map[*types.Var]varSource{}}
}

// program is every package one module's packages and tests link, each type-checked from source in one universe, so
// a call is followed into any of them, the standard library's included.
type program struct {
	*Loader
	own     declarations        // the program's packages that its Loader does not keep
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
		"-json=ImportPath,Name,Dir,GoFiles,IgnoredGoFiles,ImportMap,Standard,Module,Error", "./...")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "PWD="+dir,
		"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0")
	return cmd
}

// listModule is the standard output of listCommand in the module at dir.
func listModule(dir string) ([]byte, error) {
	cmd := listCommand(dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("go list in %s: %s", dir, cmp.Or(first, err.Error()))
	}
	return out, nil
}

// listEntries decodes the packages go list printed for the module at dir, dependencies first.
func listEntries(dir string, listing []byte) ([]listEntry, error) {
	var entries []listEntry
	dec := jsontext.NewDecoder(bytes.NewReader(listing))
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
// synthesized test mains left out; listing is what go list printed there, nil when it has not been asked yet. A package
// that does not load is left out with its reason, and so is each that imports it: their files are judged by syntax
// alone.
func (l *Loader) loadModule(dir string, listing []byte) (*program, error) {
	if listing == nil {
		var err error
		if listing, err = listModule(dir); err != nil {
			return nil, err
		}
	}
	entries, err := listEntries(dir, listing)
	if err != nil {
		return nil, err
	}
	p := &program{Loader: l, own: newDeclarations(), byPath: map[string]*pkg{}, byFile: map[string][]*pkg{},
		memo: map[ast.Node]string{}, onStack: map[ast.Node]int{},
		main: map[string]string{}, other: elsewhere{map[[2]string]bool{}, map[string]bool{}},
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

// add loads one entry: a standard package the Loader holds already as it is, any other package from its source.
func (p *program) add(e listEntry) error {
	k := p.standard[e.standardKey()]
	if k == nil || !p.linksAs(k, e) {
		var err error
		if k, err = p.check(e); err != nil {
			return err
		}
		p.declare(k)
	}
	p.byPath[e.ImportPath] = k
	if e.Standard {
		p.standard[e.standardKey()] = k
	}
	if !e.isMain() {
		return nil
	}
	p.main[e.path()] = e.Dir
	for _, name := range k.names {
		p.byFile[name] = append(p.byFile[name], k)
	}
	return nil
}

// standardKey identifies a package of the standard library by its source, which no tree changes: "" for any other
// package, which no two trees share.
func (e listEntry) standardKey() string {
	if !e.Standard {
		return ""
	}
	return strings.Join(append([]string{e.ImportPath, e.Dir}, e.GoFiles...), "\x00")
}

// linksAs reports whether e's imports lead, in this program, to the packages the kept package k was checked with.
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
	p.declare(k)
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

// declare records what k declares: for every tree of the Loader when k is one of the standard packages it keeps, else
// for the program alone.
func (p *program) declare(k *pkg) {
	in := p.own
	if k.entry.Standard {
		in = p.declared
	}
	for _, f := range k.files {
		for _, d := range f.Decls {
			in.add(k, d)
		}
	}
}

// funcSource is where the program or a standard package it links declares fn; its decl is nil when neither does.
func (p *program) funcSource(fn *types.Func) funcSource {
	if src, ok := p.own.funcs[fn]; ok {
		return src
	}
	return p.declared.funcs[fn]
}

// varSource is where the program or a standard package it links gives the package-level variable v its value; its value
// is nil when neither does with a single initialiser.
func (p *program) varSource(v *types.Var) varSource {
	if src, ok := p.own.vars[v]; ok {
		return src
	}
	return p.declared.vars[v]
}

// add records what the declaration d of package k declares.
func (in declarations) add(k *pkg, d ast.Decl) {
	if fd, ok := d.(*ast.FuncDecl); ok {
		if fn, ok := k.info.Defs[fd.Name].(*types.Func); ok {
			in.funcs[fn] = funcSource{k, fd}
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
				in.vars[v] = varSource{k, vs.Values[i]}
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
	return p.walker(p.withBodies(p.varSource(v).k), nil).callee(fun)
}
