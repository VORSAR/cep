package main

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
)

// Production code is not followed as the moved code is: a text given to it is a path when it may open a file at all.

// mayOpen reports a function of the module, or of fileLibraries, that may open a file by a name it is given.
func (r *textReader) mayOpen(fn *types.Func) bool {
	if opens, judged := r.openers[fn]; judged {
		return opens
	}
	r.openers[fn] = isFileLibrary(fn) || r.run.inModule(fn) && !isTestFileObject(r.c, fn) && productionOpens(r.run, fn)
	return r.openers[fn]
}

// fileLibraries are the packages of the standard library, beside those openedArgs lists functions of, whose functions
// open files by the names they are given.
var fileLibraries = []string{"archive/zip", "crypto/tls", "database/sql", "debug/buildinfo", "debug/elf", "debug/macho",
	"debug/pe", "go/build", "go/importer", "net", "net/http", "plugin"}

// isFileLibrary reports a function of fileLibraries.
func isFileLibrary(fn *types.Func) bool {
	return fn.Pkg() != nil && slices.Contains(fileLibraries, fn.Pkg().Path())
}

// productionOpens reports whether the module's function fn may open a path: its code does, or that of a function it
// reaches, through an interface too.
func productionOpens(r *runReader, fn *types.Func) bool {
	seen := map[string]bool{}
	for used := []types.Object{fn}; len(used) > 0; {
		var next []types.Object
		for _, obj := range used {
			for _, m := range r.mayRun(obj) {
				code := r.reachedOnce(r.k.key(m), seen)
				if slices.ContainsFunc(code, (*runCode).opensFile) {
					return true
				}
				for _, rc := range code {
					next = append(next, rc.interfaceCalls()...)
				}
			}
		}
		used = next
	}
	return false
}

// opensFile reports whether the code itself calls a function that opens a path or runs a command, which may open what
// it is given, or passes one on.
func (rc *runCode) opensFile() bool {
	return slices.ContainsFunc(rc.calls, func(x *ast.CallExpr) bool {
		fn := callee(rc.info, x)
		return len(openedBy(rc.info, x)) > 0 || fn != nil && (isFileLibrary(fn) || fn.Pkg() != nil && readsDirectory(fn))
	}) || passesOpener(rc.info, rc.body)
}

// passesOpener reports whether the node names a function that opens a path other than to call it.
func passesOpener(info *types.Info, node ast.Node) bool {
	return slices.ContainsFunc(uncalled(info, node), func(id *ast.Ident) bool {
		fn, _ := info.Uses[id].(*types.Func)
		return opensPath(fn)
	})
}

// interfaceCalls are the interface methods the code calls.
func (rc *runCode) interfaceCalls() []types.Object {
	var methods []types.Object
	for _, x := range rc.calls {
		if fn := callee(rc.info, x); fn != nil && isInterfaceMethod(fn) {
			methods = append(methods, fn)
		}
	}
	return methods
}

// mayRun are what a use of obj may run: obj itself, or, for an interface's method, the module's methods it may be.
func (r *runReader) mayRun(obj types.Object) []types.Object {
	fn, isFunc := obj.(*types.Func)
	switch {
	case !isFunc:
		return []types.Object{obj}
	case !isInterfaceMethod(fn):
		return []types.Object{fn.Origin()}
	}
	var methods []types.Object
	for _, m := range r.named[fn.Name()] {
		if mayImplement(m, fn) {
			methods = append(methods, m)
		}
	}
	return methods
}

// isPrinted reports an argument that a test's output shows: a message's, a subtest's name, and the name go/parser gives
// the positions of a source it is handed.
func isPrinted(info *types.Info, fn *types.Func, call *ast.CallExpr, i int) bool {
	switch fn.Pkg().Path() {
	case "testing":
		return slices.Contains(messages, fn.Name()) || fn.Name() == "Run" && i == 0
	case "go/parser":
		return isParsedText(info, fn, call) && i == 1
	}
	return false
}

// isInFileSystem reports a function that reads a name in a file system it is given, not in the working directory.
func isInFileSystem(fn *types.Func) bool {
	return fn.Pkg().Path() == "io/fs" || fn.Pkg().Path() == "embed" || strings.HasPrefix(fn.FullName(), "(*os.Root).")
}

// textFuncUse is libraryUse of a function of package strings or bytes.
func textFuncUse(fn *types.Func, i int) (how textUse, held bool) {
	result := fn.Signature().Results().At(0).Type().Underlying()
	if s, ok := result.(*types.Slice); ok {
		result = s.Elem().Underlying()
	}
	if s, ok := result.(*types.Slice); ok { // bytes.Split's
		result = s.Elem().Underlying()
	}
	b, isBasic := result.(*types.Basic)
	switch {
	case i == 1 && slices.Contains(lookedFor, fn.Name()):
		return comparesText, false
	case !isBasic:
		return 0, false
	case b.Kind() == types.String || b.Kind() == types.Byte:
		return 0, true
	}
	return comparesText, false
}
