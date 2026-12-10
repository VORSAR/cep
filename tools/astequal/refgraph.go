package main

import (
	"go/ast"
	"go/token"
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

// addDecl adds a node for each object a top-level declaration declares, with the objects its own part of the
// declaration uses (declParts), so the names of one grouped var or const block do not share their uses.
func (b *graphBuilder) addDecl(decl ast.Decl, info *types.Info) {
	for _, part := range declParts(decl) {
		obj := info.Defs[part.name]
		if obj == nil {
			continue
		}
		key := b.k.key(obj)
		b.g.edges[key] = map[string]bool{}
		for _, n := range part.nodes {
			b.uses[key] = append(b.uses[key], usedObjects(n, info)...)
		}
		if recv := receiverTypeName(obj); recv != nil {
			b.methods[b.k.key(recv)] = append(b.methods[b.k.key(recv)], key)
		}
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && isRunTestName(obj.Name()) {
			b.g.tests[key] = true
		}
	}
}

// declPart is one name a top-level declaration declares and the syntax that declares it: a function or method the
// whole declaration, a type its spec, a var or const name its spec's type and the value it is given.
type declPart struct {
	name  *ast.Ident
	nodes []ast.Node
}

// declParts are the parts of a top-level declaration, in source order; a blank name and an import declare none. A
// var or const name takes the value of its own index when the spec has one value per name, else every value (a
// call returning several); a const spec with no values takes the first preceding spec's type and values, as the Go
// spec's implicit repetition does.
func declParts(decl ast.Decl) []declPart {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return []declPart{{name: d.Name, nodes: []ast.Node{d}}}
	case *ast.GenDecl:
		var parts []declPart
		var repeated *ast.ValueSpec
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				parts = append(parts, declPart{name: s.Name, nodes: []ast.Node{s}})
			case *ast.ValueSpec:
				source := s
				if d.Tok == token.CONST && len(s.Values) == 0 && repeated != nil {
					source = repeated
				} else {
					repeated = s
				}
				parts = append(parts, valueSpecParts(s.Names, source)...)
			}
		}
		return parts
	}
	return nil
}

// valueSpecParts are the parts of the names of a var or const spec whose type and values are source's.
func valueSpecParts(names []*ast.Ident, source *ast.ValueSpec) []declPart {
	var parts []declPart
	for i, n := range names {
		if n.Name == "_" {
			continue
		}
		var nodes []ast.Node
		if source.Type != nil {
			nodes = append(nodes, source.Type)
		}
		if len(source.Values) == len(names) {
			nodes = append(nodes, source.Values[i])
		} else {
			for _, v := range source.Values {
				nodes = append(nodes, v)
			}
		}
		parts = append(parts, declPart{name: n, nodes: nodes})
	}
	return parts
}

// holds reports whether the part's syntax holds the node n.
func (p declPart) holds(n ast.Node) bool {
	return slices.ContainsFunc(p.nodes, func(m ast.Node) bool { return m.Pos() <= n.Pos() && n.End() <= m.End() })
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

// usedObjects are the objects the identifiers of a piece of syntax use, in source order.
func usedObjects(node ast.Node, info *types.Info) []types.Object {
	var objs []types.Object
	ast.Inspect(node, func(n ast.Node) bool {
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
