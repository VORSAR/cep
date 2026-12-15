package startupfx

import (
	"go/ast"
	"go/token"
	"go/types"
)

// The judge follows a call into the declaration this machine's build compiles. A file that build leaves out (another
// system's, the race detector's) may declare the same function, or a method that shadows a promoted one, for another
// build, and no types say what that one does: a call of any name such a file declares is refused. A variable it
// declares counts as rebound (rebound.go).

// elsewhere is what the files the build leaves out declare: functions by directory and name, methods by name alone,
// since with no types a receiver's embedding is unknown.
type elsewhere struct {
	functions map[[2]string]bool
	methods   map[string]bool
}

// markElsewhere records what f, a file of the directory dir that no loaded package holds, declares.
func (p *program) markElsewhere(dir string, f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil {
				p.other.methods[d.Name.Name] = true
			} else {
				p.other.functions[[2]string{dir, d.Name.Name}] = true
			}
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				for _, spec := range d.Specs {
					for _, n := range spec.(*ast.ValueSpec).Names {
						p.untyped[n.Name] = true
					}
				}
			}
		}
	}
}

// builtElsewhere reports a function or method of the module that another build may compile another body for: recv is
// the type a method is selected on, nil for a function.
func (p *program) builtElsewhere(fn *types.Func, recv types.Type) bool {
	if fn.Signature().Recv() == nil {
		return fn.Pkg() != nil && p.other.functions[[2]string{p.main[fn.Pkg().Path()], fn.Name()}]
	}
	return p.other.methods[fn.Name()] && (p.isModules(fn.Pkg()) || p.isModuleType(recv))
}

// isModules reports a package of the module.
func (p *program) isModules(pkg *types.Package) bool { return pkg != nil && p.main[pkg.Path()] != "" }

// isModuleType reports a type the module declares, or a pointer to one.
func (p *program) isModuleType(t types.Type) bool {
	if t == nil {
		return false
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && p.isModules(named.Obj().Pkg())
}
