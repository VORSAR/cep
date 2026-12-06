package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// harnessRoot is a declaration a test binary runs outside every test: TestMain, an init function, or a test-file
// function a package-level var's initialiser calls, by symbolic key; at names it in a message.
type harnessRoot struct{ key, at string }

// harnessRoots are the harness roots of the test files of dirs at the side c, in file and source order.
func harnessRoots(c *typeCheckedSide, dirs map[string]bool) []harnessRoot {
	k := newSymbolicKeyer(c, map[string]string{})
	var roots []harnessRoot
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if !strings.HasSuffix(name, "_test.go") || !dirs[path.Dir(name)] {
			continue
		}
		info := c.typeInfoOfFile(name)
		for _, decl := range c.files[name].Decls {
			roots = append(roots, declHarnessRoots(c, k, info, decl)...)
		}
	}
	return roots
}

// declHarnessRoots are one top-level declaration's harness roots: TestMain or an init function itself, and each
// test-file function a var declaration's initialisers call, with the named var it initialises.
func declHarnessRoots(c *typeCheckedSide, k *symbolicKeyer, info *types.Info, decl ast.Decl) []harnessRoot {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if fn := info.Defs[d.Name]; d.Recv == nil && fn != nil && (fn.Name() == "TestMain" || fn.Name() == "init") {
			return []harnessRoot{{k.key(fn), fmt.Sprintf("%s (%s)", fn.Name(), positionOf(c, d.Pos()))}}
		}
	case *ast.GenDecl:
		if d.Tok == token.VAR {
			return varHarnessRoots(c, k, info, d)
		}
	}
	return nil
}

// varHarnessRoots are the test-file functions a var declaration's initialisers call, and each named var whose
// initialiser calls one.
func varHarnessRoots(c *typeCheckedSide, k *symbolicKeyer, info *types.Info, d *ast.GenDecl) []harnessRoot {
	var roots []harnessRoot
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		called := initialiserCalls(c, k, info, vs)
		if len(called) == 0 {
			continue
		}
		roots = append(roots, called...)
		for _, n := range vs.Names {
			if obj := info.Defs[n]; obj != nil && n.Name != "_" {
				roots = append(roots, harnessRoot{k.key(obj), called[0].at})
			}
		}
	}
	return roots
}

// initialiserCalls are the test-file functions a value spec's initialisers call.
func initialiserCalls(c *typeCheckedSide, k *symbolicKeyer, info *types.Info, vs *ast.ValueSpec) []harnessRoot {
	var called []harnessRoot
	for _, v := range vs.Values {
		ast.Inspect(v, func(n ast.Node) bool {
			if call, isCall := n.(*ast.CallExpr); isCall {
				if fn := calledFunc(info, call); fn != nil && isTestFileObject(c, fn) {
					called = append(called, harnessRoot{k.key(fn), fmt.Sprintf(
						"a package-level var's initialiser (%s)", positionOf(c, call.Pos()))})
				}
			}
			return true
		})
	}
	return called
}

// calledFunc is the function or method a call names; nil for a call of a value or a conversion.
func calledFunc(info *types.Info, call *ast.CallExpr) *types.Func {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		fn, _ := info.Uses[fun].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := info.Uses[fun.Sel].(*types.Func)
		return fn
	}
	return nil
}

// isTestFileObject reports an object declared in a _test.go file of the side c.
func isTestFileObject(c *typeCheckedSide, obj types.Object) bool {
	name := c.fset.Position(obj.Pos()).Filename
	return c.files[name] != nil && strings.HasSuffix(name, "_test.go")
}

// harnessUser is a body change's line for a changed declaration a harness root reaches, at either side: the harness
// runs in every test of the binary, so no listing of tests can accept the change; "" when no root reaches it.
func (cs *changeState) harnessUser(sym string) string {
	for _, side := range []struct {
		g     *referenceGraph
		roots []harnessRoot
	}{{cs.gb, cs.hb}, {cs.ga, cs.ha}} {
		for _, r := range side.roots {
			if side.g.reached(r.key)[sym] {
				return fmt.Sprintf("%s differs and is used by %s; a body change keeps the harness", cs.canon(sym), r.at)
			}
		}
	}
	return ""
}
