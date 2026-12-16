package startupfx

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

// StartupWork names what the package pkgPath, of the module at the tree's root or of any library it links, does when a
// binary starts beyond computing its variables, or is "" when it does nothing else: an init function, or a
// variable whose initialiser has an effect, a flag's registration included. A package whose source is not read, whole
// or in part, has work nobody can name; so has every package of a nil tree.
func (t *Tree) StartupWork(pkgPath string) string {
	if t == nil {
		return "is not read: no tree is loaded"
	}
	p := t.programs["."]
	if p == nil {
		return "is not read: the tree holds no module"
	}
	k := p.byPath[pkgPath]
	if k == nil {
		if why, ok := p.broken[pkgPath]; ok {
			return "is not read: it does not type-check (" + why + ")"
		}
		return "is not read: go list does not name it"
	}
	if name := cgoFile(k.entry); name != "" {
		return "is not read: " + name + ` imports "C"`
	}
	for _, f := range k.files {
		for _, d := range f.Decls {
			if isInit(d) {
				return "runs an init function"
			}
		}
	}
	if p.withBodies(k); k.fault != "" {
		return "is not read: it does not type-check (" + k.fault + ")"
	}
	return p.effectfulVariable(k)
}

// effectfulVariable names k's first variable whose initialiser has an effect. A body that reads a library's own
// variables is judged otherwise here than for another package that calls it, so no verdict is kept across the two.
func (p *program) effectfulVariable(k *pkg) string {
	if !k.entry.isMain() {
		judged := p.memo
		p.memo, p.starting = map[ast.Node]string{}, k.entry.path()
		defer func() { p.memo, p.starting = judged, "" }()
	}
	for _, f := range k.files {
		s := source{prog: p}
		for _, spec := range packageVars(f) {
			for i, v := range spec.Values {
				if call, ok := ast.Unparen(v).(*ast.CallExpr); ok && p.walker(k, nil).flagRegistration(call) {
					return "sets " + spec.Names[i].Name + " with an effect (registers a flag)"
				}
			}
			for _, r := range s.judgeSpec(k, spec) {
				return "sets " + r.name + " with an effect (" + r.reason + ")"
			}
		}
	}
	return ""
}

// cgoFile is the first of the package's files a build with cgo on compiles and that imports "C", or "". One that
// cannot be read counts: what it starts is unknown.
func cgoFile(e listEntry) string {
	withCgo := build.Default
	withCgo.CgoEnabled = true
	for _, name := range e.IgnoredGoFiles {
		if built, err := withCgo.MatchFile(e.Dir, name); err == nil && !built || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(e.Dir, name), nil, parser.ImportsOnly)
		if err != nil || importsC(f) != nil {
			return name
		}
	}
	return ""
}
