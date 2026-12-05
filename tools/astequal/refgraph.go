package main

import (
	"go/ast"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// referenceGraph is the test files' top-level declarations of one side and the uses between them, a method reached
// through its receiver type; reachers returns every test function from which a declaration is reachable. A node is
// keyed by its object's symbolic key (example.com/m/p.TestA, example.com/m/p.fake.Write), the key the compare
// rewrites the declaration's name to.
type referenceGraph struct {
	edges map[string]map[string]bool // a node → the nodes its declaration uses
	tests map[string]bool            // the nodes that are test functions go test runs (TestMain is not one)
}

// newReferenceGraph builds the graph over the _test.go files of dirs: a node per top-level declaration (each method
// its own, each name of a var or const spec its own), an edge D → E when D's declaration uses an object E declares,
// and, for an edge D → T where T is a type, D → each method of T and *T.
func newReferenceGraph(c *typeCheckedSide, dirs map[string]bool) *referenceGraph {
	b := graphBuilder{
		g: &referenceGraph{edges: map[string]map[string]bool{}, tests: map[string]bool{}},
		k: newSymbolicKeyer(c, map[string]string{}), uses: map[string][]types.Object{}, methods: map[string][]string{},
	}
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		if !strings.HasSuffix(name, "_test.go") || !dirs[path.Dir(name)] {
			continue
		}
		info := c.typeInfoOfFile(name)
		for _, decl := range c.files[name].Decls {
			b.addDecl(decl, info)
		}
	}
	b.addEdges()
	return b.g
}

// graphBuilder is a reference graph being built: its nodes first, each with the objects its declaration uses and
// each type with its methods, then the edges.
type graphBuilder struct {
	g       *referenceGraph
	k       *symbolicKeyer
	uses    map[string][]types.Object // a node → the objects its declaration uses
	methods map[string][]string       // a type's node → its methods' nodes
}

// addDecl adds a node for each object a top-level declaration declares.
func (b *graphBuilder) addDecl(decl ast.Decl, info *types.Info) {
	for _, obj := range declaredObjects(decl, info) {
		key := b.k.key(obj)
		b.g.edges[key] = map[string]bool{}
		b.uses[key] = append(b.uses[key], usedObjects(decl, info)...)
		if recv := receiverTypeName(obj); recv != nil {
			b.methods[b.k.key(recv)] = append(b.methods[b.k.key(recv)], key)
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && isRunTestName(obj.Name()) {
			b.g.tests[key] = true
		}
	}
}

// addEdges adds an edge from each node to every other node its declaration uses, and to every method of a type it
// uses.
func (b *graphBuilder) addEdges() {
	for node, objs := range b.uses {
		for _, obj := range objs {
			used := b.k.key(obj)
			if _, isNode := b.g.edges[used]; isNode && used != node {
				b.g.edges[node][used] = true
			}
			for _, m := range b.methods[used] {
				b.g.edges[node][m] = true
			}
		}
	}
}

// isRunTestName reports a test function name go test runs as a test: isTestFunctionName's, TestMain left out.
func isRunTestName(name string) bool { return isTestFunctionName(name) && name != "TestMain" }

// declaredObjects are the package-level objects a top-level declaration declares: a function or method, each name of
// a var or const spec, each type; an import declares none.
func declaredObjects(decl ast.Decl, info *types.Info) []types.Object {
	var objs []types.Object
	switch d := decl.(type) {
	case *ast.FuncDecl:
		objs = append(objs, info.Defs[d.Name])
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.ValueSpec:
				for _, n := range s.Names {
					if n.Name != "_" {
						objs = append(objs, info.Defs[n])
					}
				}
			case *ast.TypeSpec:
				objs = append(objs, info.Defs[s.Name])
			}
		}
	}
	return slices.DeleteFunc(objs, func(obj types.Object) bool { return obj == nil })
}

// usedObjects are the objects a declaration's identifiers use, in source order.
func usedObjects(decl ast.Decl, info *types.Info) []types.Object {
	var objs []types.Object
	ast.Inspect(decl, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] != nil {
			objs = append(objs, info.Uses[id])
		}
		return true
	})
	return objs
}

// receiverTypeName is the type name a method's receiver names (T for a method of T or *T); nil for any other object.
func receiverTypeName(obj types.Object) *types.TypeName {
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil
	}
	recv := fn.Signature().Recv()
	if recv == nil {
		return nil
	}
	t := recv.Type()
	if p, isPtr := t.(*types.Pointer); isPtr {
		t = p.Elem()
	}
	if named, isNamed := t.(*types.Named); isNamed {
		return named.Origin().Obj()
	}
	return nil
}

// reached returns every declaration reachable from the given keys, the keys themselves included, a method reached
// through any use of its receiver type; the removal and body-change proofs read it for the helpers a test or a
// statement reaches.
func (g *referenceGraph) reached(from ...string) map[string]bool {
	seen := map[string]bool{}
	queue := slices.Clone(from)
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if seen[node] {
			continue
		}
		seen[node] = true
		queue = append(queue, slices.Sorted(maps.Keys(g.edges[node]))...)
	}
	return seen
}

// reachers returns every test function from which the declaration key is reachable, sorted; a test function reaches
// itself.
func (g *referenceGraph) reachers(key string) []string {
	var tests []string
	for _, test := range slices.Sorted(maps.Keys(g.tests)) {
		if g.reached(test)[key] {
			tests = append(tests, test)
		}
	}
	return tests
}
