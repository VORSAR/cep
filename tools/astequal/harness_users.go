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
		if vs, ok := spec.(*ast.ValueSpec); ok {
			roots = append(roots, specHarnessRoots(c, k, info, vs)...)
		}
	}
	return roots
}

// specHarnessRoots are the test-file functions one value spec's initialisers call, and each named var of the spec
// when they call one.
func specHarnessRoots(c *typeCheckedSide, k *symbolicKeyer, info *types.Info, vs *ast.ValueSpec) []harnessRoot {
	called := initialiserCalls(c, k, info, vs)
	if len(called) == 0 {
		return nil
	}
	roots := called
	for _, n := range vs.Names {
		if obj := info.Defs[n]; obj != nil && n.Name != "_" {
			roots = append(roots, harnessRoot{k.key(obj), called[0].at})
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

// harnessHelpers are the test-file declarations of dir at the rewritten side r that its harness roots reach in the
// reference graph, TestMain and init functions left out, by package-relative key: canonical texts and sources.
func harnessHelpers(r *rewrittenSide, dir string) (texts, sources map[string]string) {
	var keys []string
	for _, root := range harnessRoots(r.side, map[string]bool{dir: true}) {
		keys = append(keys, root.key)
	}
	return helpersReached(r, dir, keys)
}

// helpersReached are the test-file declarations of dir at the rewritten side r that the roots keys reach in the
// reference graph, TestMain and init functions left out, by package-relative key: canonical texts and sources.
func helpersReached(r *rewrittenSide, dir string, keys []string) (texts, sources map[string]string) {
	texts, sources = map[string]string{}, map[string]string{}
	if len(keys) == 0 {
		return texts, sources
	}
	reached := newReferenceGraph(r.side, map[string]bool{dir: true}).reached(keys...)
	k := newSymbolicKeyer(r.side, map[string]string{})
	for _, name := range slices.Sorted(maps.Keys(r.side.files)) {
		if path.Dir(name) == dir && strings.HasSuffix(name, "_test.go") {
			t, src := fileHelpers(r, k, name, reached)
			maps.Copy(texts, t)
			maps.Copy(sources, src)
		}
	}
	return texts, sources
}

// fileHelpers are the reached declarations of one test file: their texts and sources, by package-relative key.
func fileHelpers(r *rewrittenSide, k *symbolicKeyer, name string, reached map[string]bool) (texts,
	sources map[string]string) {
	texts, sources = map[string]string{}, map[string]string{}
	info := r.side.typeInfoOfFile(name)
	pkgPath := strings.TrimSuffix(unitPathOf(r.side, name), "_test")
	for _, decl := range r.side.files[name].Decls {
		for _, obj := range declaredObjects(decl, info) {
			key := k.key(obj)
			if !reached[key] || obj.Name() == "TestMain" || obj.Name() == "init" {
				continue
			}
			node := declNodeOf(r.side, obj)
			hk := packageRelative(key, pkgPath)
			texts[hk], sources[hk] = packageRelative(declText(node), pkgPath), sourceOf(r, node)
		}
	}
	return texts, sources
}

// declText is a declaration node's canonical text without its comments.
func declText(n ast.Node) string {
	switch d := n.(type) {
	case *ast.FuncDecl:
		return funcText(d)
	case *ast.ValueSpec:
		return specText(d)
	case *ast.TypeSpec:
		bare := *d
		bare.Doc, bare.Comment = nil, nil
		return nodeText(&bare)
	}
	return nodeText(n)
}
