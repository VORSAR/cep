package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// unit is one type-check: a package or one of its test variants, as go list -test names it.
type unit struct {
	// path is the import path without the variant suffix ("github.com/vorsar/cep/internal/runtime";
	// "…/runtime_test" for an external test package).
	path string
	// variant is go list's ImportPath ("…/runtime", "…/runtime [….test]", "…/runtime_test [….test]").
	variant string
	// files are the repo-relative paths of the Go files it compiles, sorted by name (the go command's order).
	files []string
	// importMap is go list's ImportMap: an import path → the variant it resolves to.
	importMap map[string]string
}

// side is one revision as the core sees it: every tracked file it reads, and the module's units.
type side struct {
	// files maps a repo-relative path to its bytes: every Go file of every unit, every changed file, every file the
	// leftover scan reads.
	files map[string][]byte
	// units are the module units only (the main module; gate/proofs is a second module, see §2.10).
	units []unit
	// external imports standard library and third-party packages (participle): the adapter's gc importer over go
	// list's export data; tests use importer.ForCompiler(fset, "source", nil).
	external types.Importer
	// module is the module path, "github.com/vorsar/cep".
	module string
	// changed are the repo-relative paths git diff names between the two sides (renames off), both sides' names.
	changed []string
}

// verdict is the core's answer. Exit 2 when refused is non-empty, else 1 when differ is non-empty, else 0.
type verdict struct {
	// refused holds one line each, §2.12's texts.
	refused []string
	// differ holds one line each: a differing key, a differing line, or an identifier whose object changed.
	differ []string
	// linked holds "linked <before key> -> <to>": renames the core derived (P2, P3), printed with exit 0 too.
	linked []string
	// checked holds "checked <path>:<line>: <old spelling>": leftover hits in checked files, printed, never refused.
	checked                       []string
	files, decls, idents, renamed int
}

// checkedUnit is one unit after its type-check: its package and the facts go/types recorded for its files.
type checkedUnit struct {
	unit unit
	pkg  *types.Package
	info *types.Info
}

// checkedSide is one side type-checked: every module unit in the order it was checked (imports first), every Go
// file a unit compiles parsed once, and the file set all their positions are in.
type checkedSide struct {
	fset  *token.FileSet
	files map[string]*ast.File // repo-relative path → its one syntax tree, shared by every unit that compiles it
	units []checkedUnit
	// clauses maps each object a unit's Implicits records for a type switch's *ast.CaseClause to that clause's
	// position (its case or default keyword): go/types declares every clause's object at the switch's symbol, so
	// objectID uses the clause's position to make each clause's object its own id (design note §2.4 item 2).
	clauses map[types.Object]token.Pos
}

// checkSide type-checks one side, module units from source: it parses every file a unit lists once into fset, then
// checks the units in import order, a unit's module imports resolving through its importMap to the package already
// checked for that variant and every other import to s.external. A file missing from s.files, an import cycle among
// the units, or a unit's first type error is returned.
func checkSide(s side, fset *token.FileSet) (*checkedSide, error) {
	c := &checkedSide{fset: fset, files: map[string]*ast.File{}, clauses: map[types.Object]token.Pos{}}
	for _, u := range s.units {
		for _, name := range u.files {
			if c.files[name] != nil {
				continue
			}
			body, ok := s.files[name]
			if !ok {
				return nil, fmt.Errorf("type-check %s: %s is not in the side", u.variant, name)
			}
			f, err := parser.ParseFile(fset, name, body, parser.ParseComments)
			if err != nil {
				return nil, fmt.Errorf("type-check %s: %w", u.variant, err)
			}
			c.files[name] = f
		}
	}
	order, err := importOrder(s.units, c.files)
	if err != nil {
		return nil, err
	}
	checked := map[string]*types.Package{}
	for _, u := range order {
		files := make([]*ast.File, 0, len(u.files))
		for _, name := range u.files {
			files = append(files, c.files[name])
		}
		info := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Implicits:  map[ast.Node]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Scopes:     map[ast.Node]*types.Scope{},
		}
		conf := types.Config{Importer: unitImporter{importMap: u.importMap, checked: checked, external: s.external}}
		pkg, err := conf.Check(u.path, fset, files, info)
		if err != nil {
			return nil, fmt.Errorf("type-check %s: %w", u.variant, err)
		}
		checked[u.variant] = pkg
		c.units = append(c.units, checkedUnit{unit: u, pkg: pkg, info: info})
		c.recordClauses(info)
	}
	return c, nil
}

// resolve is the variant an import path of the unit names: its importMap entry, else the path itself.
func (u unit) resolve(importPath string) string {
	if v, ok := u.importMap[importPath]; ok {
		return v
	}
	return importPath
}

// importOrder orders units so that every unit follows the module units it imports, keeping the given order where
// imports do not decide it; an import cycle among them is an error naming it.
func importOrder(units []unit, files map[string]*ast.File) ([]unit, error) {
	index := map[string]int{}
	for i, u := range units {
		index[u.variant] = i
	}
	const visiting, done = 1, 2
	state := make([]int, len(units))
	var order []unit
	var stack []string
	var visit func(i int) error
	visit = func(i int) error {
		u := units[i]
		switch state[i] {
		case done:
			return nil
		case visiting:
			from := slices.Index(stack, u.variant)
			return fmt.Errorf("import cycle: %s", strings.Join(append(slices.Clone(stack[from:]), u.variant), " -> "))
		}
		state[i] = visiting
		stack = append(stack, u.variant)
		deps, err := moduleImports(u, files, index)
		if err != nil {
			return err
		}
		for _, d := range deps {
			if err := visit(index[d]); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		state[i] = done
		order = append(order, u)
		return nil
	}
	for i := range units {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// moduleImports returns the variants of units (index: variant → position) the unit's files import, sorted.
func moduleImports(u unit, files map[string]*ast.File, index map[string]int) ([]string, error) {
	deps := map[string]bool{}
	for _, name := range u.files {
		for _, spec := range files[name].Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("type-check %s: %s: import path %s: %w", u.variant, name, spec.Path.Value, err)
			}
			if _, ok := index[u.resolve(p)]; ok {
				deps[u.resolve(p)] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(deps)), nil
}

// unitImporter resolves one unit's imports: a module variant already checked, else the side's external importer.
type unitImporter struct {
	importMap map[string]string
	checked   map[string]*types.Package // variant → its checked package
	external  types.Importer
}

// Import returns the package an import path of the unit names; the external importer is asked for the resolved path.
func (im unitImporter) Import(importPath string) (*types.Package, error) {
	v := unit{importMap: im.importMap}.resolve(importPath)
	if pkg, ok := im.checked[v]; ok {
		return pkg, nil
	}
	return im.external.Import(v)
}

// objectID names an object within this side, so that one declaration reached from several units is one id. An
// object declared in a module file is "<declaring package path>@<file>:<line>:<col>" (a package and its in-package
// test variant share the path and the syntax tree, so their objects for one declaration share the id); any other
// object is "<package path or universe>.<name>", a field or method of such a type naming the struct or receiver type
// before the name ("image.image.Point.X", "strings.*strings.Builder.Len", "universe.error.Error"). A type switch
// clause's object takes its clause's position (c.clauses), so each clause's object is its own id.
func (c *checkedSide) objectID(obj types.Object) string {
	at := obj.Pos()
	if clause, ok := c.clauses[obj]; ok {
		at = clause
	}
	if pos := c.fset.Position(at); obj.Pkg() != nil && c.files[pos.Filename] != nil {
		return fmt.Sprintf("%s@%s:%d:%d", obj.Pkg().Path(), pos.Filename, pos.Line, pos.Column)
	}
	pkg := "universe"
	if obj.Pkg() != nil {
		pkg = obj.Pkg().Path()
	}
	name := obj.Name()
	switch o := obj.(type) {
	case *types.Func:
		if recv := o.Origin().Signature().Recv(); recv != nil {
			name = types.TypeString(recv.Type(), nil) + "." + name
		}
	case *types.Var:
		if owner := fieldOwner(o.Origin()); o.IsField() && owner != "" {
			name = owner + "." + name
		}
	}
	return pkg + "." + name
}

// fieldOwner names the struct a non-module field belongs to: a package-level named type's string form, followed by
// the field names leading to it through anonymous structs nested in that type; "" for a non-field, or when no
// package-level type holds it.
func fieldOwner(field *types.Var) string {
	if !field.IsField() || field.Pkg() == nil {
		return ""
	}
	scope := field.Pkg().Scope()
	for _, n := range scope.Names() {
		tn, ok := scope.Lookup(n).(*types.TypeName)
		if !ok {
			continue
		}
		if st, ok := tn.Type().Underlying().(*types.Struct); ok {
			if at := structPath(st, field); at != "" {
				return types.TypeString(tn.Type(), nil) + strings.TrimSuffix(at, "."+field.Name())
			}
		}
	}
	return ""
}

// structPath returns ".f.g….<field>" when st holds field through the anonymous struct fields f, g, …; "" when it
// does not.
func structPath(st *types.Struct, field *types.Var) string {
	for f := range st.Fields() {
		if f == field {
			return "." + f.Name()
		}
		if inner, ok := f.Type().(*types.Struct); ok {
			if at := structPath(inner, field); at != "" {
				return "." + f.Name() + at
			}
		}
	}
	return ""
}
