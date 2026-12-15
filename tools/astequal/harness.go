package main

import (
	"go/ast"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strings"
)

// harness is H(d), what a directory's test binary runs around its tests, read from the directory's _test.go files:
// TestMain, the init functions, the package-level blank variables and the flags the files register. Every text is a
// canonical text with package-relative keys (packageRelative), so two directories' equal harnesses print equal.
type harness struct {
	testmain string            // TestMain's text, or "absent"
	inits    []string          // the init functions' texts, sorted: a multiset
	blanks   []string          // the package-level var _ = … specs' texts, sorted: a multiset
	flags    map[string]string // a flag variable's package-relative key → the text of the flag call registering it
	// The same parts as source, for messages: TestMain's body ("absent" without one), the init functions' bodies and
	// the blank var specs, sorted, and each flag variable's flag call and flag name, by key.
	testmainSource            string
	initSources, blankSources []string
	flagSources, flagNames    map[string]string
	goleakOnly                bool // TestMain's body is one call goleak.VerifyTestMain(<its parameter>), with no option
	// helpers are the test-file declarations the harness roots reach (TestMain and init themselves left out), by
	// package-relative key: their canonical text and their source.
	helpers, helperSources map[string]string
}

// flagFuncs are the flag package's functions that register a flag and return its variable; the *Var forms register
// into a variable the caller passes.
var flagFuncs = []string{"Bool", "String", "Int", "Int64", "Uint", "Uint64", "Float64", "Duration", "Func", "Var"}

// harnessOf is H(dir) at the side r was rewritten from; r must hold dir among its compared directories, its
// identifiers rewritten to their symbolic keys and its comments not yet stripped by canonicalForm.
func harnessOf(r *rewrittenSide, dir string) harness {
	h := harness{testmain: "absent", flags: map[string]string{}, testmainSource: "absent",
		flagSources: map[string]string{}, flagNames: map[string]string{}}
	for _, name := range r.names {
		if path.Dir(name) != dir || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		info := r.side.typeInfoOfFile(name)
		pkgPath := strings.TrimSuffix(unitPathOf(r.side, name), "_test")
		for _, decl := range r.side.files[name].Decls {
			h.add(decl, info, pkgPath)
			h.addSource(r, decl, info, pkgPath)
		}
	}
	slices.Sort(h.inits)
	slices.Sort(h.blanks)
	slices.Sort(h.initSources)
	slices.Sort(h.blankSources)
	h.helpers, h.helperSources = harnessHelpers(r, dir)
	return h
}

// unitPathOf is the import path of the first unit compiling the file ("…/p" or "…/p_test").
func unitPathOf(c *typeCheckedSide, name string) string {
	for _, cu := range c.units {
		if slices.Contains(cu.unit.files, name) {
			return cu.unit.path
		}
	}
	return ""
}

// add takes one top-level declaration of a test file into the harness.
func (h *harness) add(decl ast.Decl, info *types.Info, pkgPath string) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv != nil {
			return
		}
		text := packageRelative(funcText(d), pkgPath)
		switch fn := info.Defs[d.Name]; {
		case fn != nil && fn.Name() == "TestMain":
			h.testmain = text
		case fn != nil && fn.Name() == "init":
			h.inits = append(h.inits, text)
			h.addInitFlags(d, info, pkgPath)
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			if s, ok := spec.(*ast.ValueSpec); ok {
				h.addValueSpec(s, info, pkgPath)
			}
		}
	}
}

// addValueSpec takes a blank var spec as a blank variable and a var initialised by a flag call as a flag.
func (h *harness) addValueSpec(s *ast.ValueSpec, info *types.Info, pkgPath string) {
	if slices.ContainsFunc(s.Names, func(n *ast.Ident) bool { return n.Name == "_" }) {
		h.blanks = append(h.blanks, packageRelative(specText(s), pkgPath))
	}
	for i, n := range s.Names {
		if i < len(s.Values) && isFlagCall(s.Values[i], info) {
			h.flags[packageRelative(n.Name, pkgPath)] = packageRelative(nodeText(s.Values[i]), pkgPath)
		}
	}
}

// addInitFlags takes each flag.*Var(&x, …) statement of an init function as the flag of x.
func (h *harness) addInitFlags(d *ast.FuncDecl, info *types.Info, pkgPath string) {
	for _, stmt := range d.Body.List {
		es, ok := stmt.(*ast.ExprStmt)
		if !ok || !isFlagCall(es.X, info) {
			continue
		}
		call := es.X.(*ast.CallExpr)
		if len(call.Args) == 0 {
			continue
		}
		if addr, isAddr := call.Args[0].(*ast.UnaryExpr); isAddr {
			if id, isIdent := addr.X.(*ast.Ident); isIdent {
				h.flags[packageRelative(id.Name, pkgPath)] = packageRelative(nodeText(call), pkgPath)
			}
		}
	}
}

// isFlagCall reports a call of one of the flag package's registering functions or a *Var form of one, or of the same
// method of flag.CommandLine, where those functions register.
func isFlagCall(e ast.Expr, info *types.Info) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := info.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "flag" ||
		fn.Signature().Recv() != nil && !isCommandLine(sel.X, info) {
		return false
	}
	return slices.Contains(flagFuncs, fn.Name()) || strings.HasSuffix(fn.Name(), "Var")
}

// isCommandLine reports the expression flag.CommandLine.
func isCommandLine(e ast.Expr, info *types.Info) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, ok := info.Uses[sel.Sel].(*types.Var)
	return ok && v.Pkg() != nil && v.Pkg().Path() == "flag" && v.Name() == "CommandLine"
}

// funcText is a function declaration's canonical text without its doc comment.
func funcText(d *ast.FuncDecl) string {
	bare := *d
	bare.Doc = nil
	return nodeText(&bare)
}

// specText is a value spec's canonical text without its comments.
func specText(s *ast.ValueSpec) string {
	bare := *s
	bare.Doc, bare.Comment = nil, nil
	return nodeText(&bare)
}

// packageRelative replaces, in a text of symbolic keys, each key's leading package path pkgPath (as "<pkgPath>." or
// "<pkgPath>_test.") with "§.", so the same harness in two directories prints one text; a path that only ends a
// longer path is kept.
func packageRelative(text, pkgPath string) string {
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_./~+-])` + regexp.QuoteMeta(pkgPath) + `(_test)?\.`)
	return re.ReplaceAllString(text, "${1}§.")
}
