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

// A test file of a package may give a production type a method, and only that package's test binary has it. A test
// that moves leaves the methods of its old package's test files behind and meets those of its new one. Code that
// names such a method does not compile in another package, but code that asks for it (an interface, a library such as
// fmt, reflection) compiles and finds nothing, and a check it guards no longer runs. The same holds of any test
// declaration production code comes to use once the test files are compiled with it: a method in place of a promoted
// one, a function in place of a built-in one.

// testMethod is a method an in-package test file gives a production type, and where.
type testMethod struct{ typ, name, at string }

// binaryRefusals refuse move i when the test binary it leaves or the one it joins has a production type's method, or
// runs production code, that the other has not, and the moved code may see it: it uses production code of the package,
// or of one that imports it.
func (mp *moveProof) binaryRefusals(i int, mv testMove) []string {
	if mv.from == mv.to {
		return nil
	}
	var before, after []ast.Node
	for _, p := range mp.pairs {
		if b, a := declNodeOf(mp.bc, p.before), declNodeOf(mp.ac, p.after); p.move == i && b != nil && a != nil {
			before, after = append(before, b), append(after, a)
		}
	}
	var refused []string
	for _, end := range []struct {
		c    *typeCheckedSide
		s    side
		dir  string
		code []ast.Node
	}{{mp.bc, mp.before, mv.from, before}, {mp.ac, mp.after, mv.to, after}} {
		own := append(seenTestMethods(end.s, end.dir), productionUsesOfTests(end.c, path.Join(end.s.module, end.dir))...)
		if len(own) == 0 || !reachesPackage(end.c, end.code, path.Join(end.s.module, end.dir)) {
			continue
		}
		for _, what := range own {
			refused = append(refused, fmt.Sprintf("moves[%d]: %s in %s's test binary alone, and the moved code may see it", i,
				what, end.dir))
		}
	}
	return refused
}

// seenTestMethods are, in words, the methods the in-package test files of dir give production types that other code can
// find: an exported one always, since any package may ask for it, and an unexported one when a file of the package
// declares an interface with it, since no other package can.
func seenTestMethods(s side, dir string) []string {
	methods, asked := testMethods(s, dir)
	var seen []string
	for _, m := range methods {
		if ast.IsExported(m.name) || asked[m.name] {
			seen = append(seen, fmt.Sprintf("%s gives %s the method %s", m.at, m.typ, m.name))
		}
	}
	return seen
}

// testMethods are the methods the in-package test files of dir give production types, whatever build compiles them, and
// the method names of every interface the package's files write.
func testMethods(s side, dir string) (methods []testMethod, asked map[string]bool) {
	asked = map[string]bool{}
	testTypes := map[string]ast.Expr{} // a test file's type → what it is an alias of; nil for a type of its own
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		if path.Dir(name) != dir || !strings.HasSuffix(name, ".go") {
			continue
		}
		f, fset, err := parse(name, s.files[name])
		if err != nil || strings.HasSuffix(f.Name.Name, "_test") {
			continue
		}
		addInterfaceMethods(asked, f)
		if strings.HasSuffix(name, "_test.go") {
			addTestTypes(testTypes, f)
			methods = append(methods, methodsOf(f, fset)...)
		}
	}
	for i := range methods {
		methods[i].typ = productionType(methods[i].typ, testTypes)
	}
	return slices.DeleteFunc(methods, func(m testMethod) bool { return m.typ == "" }), asked
}

// methodsOf are the methods a file declares, each with the name its receiver's type is written by. A receiver that
// names no type is left out: the compiler refuses it, the parser does not, and a file no build compiles may hold one.
func methodsOf(f *ast.File, fset *token.FileSet) []testMethod {
	var methods []testMethod
	for _, decl := range f.Decls {
		d, ok := decl.(*ast.FuncDecl)
		if !ok || d.Recv == nil || len(d.Recv.List) == 0 {
			continue
		}
		if typ := baseTypeIdent(d.Recv.List[0].Type); typ != nil {
			at := fset.Position(d.Pos())
			methods = append(methods, testMethod{typ: typ.Name, name: d.Name.Name,
				at: fmt.Sprintf("%s:%d", at.Filename, at.Line)})
		}
	}
	return methods
}

// addInterfaceMethods adds the methods each interface literal of f lists.
func addInterfaceMethods(asked map[string]bool, f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		if it, ok := n.(*ast.InterfaceType); ok {
			for _, field := range it.Methods.List {
				for _, name := range field.Names {
					asked[name.Name] = true
				}
			}
		}
		return true
	})
}

// addTestTypes adds the package-level types a test file declares.
func addTestTypes(testTypes map[string]ast.Expr, f *ast.File) {
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			if ts, ok := spec.(*ast.TypeSpec); ok {
				testTypes[ts.Name.Name] = nil
				if ts.Assign.IsValid() {
					testTypes[ts.Name.Name] = ts.Type
				}
			}
		}
	}
}

// productionType is the production type a receiver's type name names, through the aliases the test files declare; ""
// for a type of the test files' own.
func productionType(name string, testTypes map[string]ast.Expr) string {
	for range len(testTypes) + 1 { // a valid chain of aliases ends
		aliased, isTest := testTypes[name]
		switch {
		case !isTest:
			return name
		case aliased == nil:
			return ""
		}
		id := baseTypeIdent(aliased)
		if id == nil {
			return ""
		}
		name = id.Name
	}
	return ""
}

// productionUsesOfTests are, in words, each use in a production file of the package importPath of a declaration of its
// test files, as the files of its test binary compile together: production code the package alone would compile to
// another meaning.
func productionUsesOfTests(c *typeCheckedSide, importPath string) []string {
	var uses []string
	for _, cu := range c.units {
		if cu.unit.path != importPath {
			continue
		}
		for _, name := range cu.unit.files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			ast.Inspect(c.files[name], func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && cu.info.Uses[id] != nil && isTestFileObject(c, cu.info.Uses[id]) {
					uses = append(uses, fmt.Sprintf("%s uses %s, which %s declares", positionOf(c, id.Pos()),
						cu.info.Uses[id].Name(), positionOf(c, cu.info.Uses[id].Pos())))
				}
				return true
			})
		}
	}
	return slices.Compact(uses)
}

// reachesPackage reports whether the declarations nodes use an object of the package importPath that its production
// files declare, or one of a package that imports it, directly or not.
func reachesPackage(c *typeCheckedSide, nodes []ast.Node, importPath string) bool {
	var queue []*types.Package
	for _, node := range nodes {
		for _, obj := range usedObjects(node, c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)) {
			if obj.Pkg() != nil && !isTestFileObject(c, obj) {
				queue = append(queue, obj.Pkg())
			}
		}
	}
	for seen := map[*types.Package]bool{}; len(queue) > 0; queue = queue[1:] {
		switch pkg := queue[0]; {
		case pkg.Path() == importPath:
			return true
		case !seen[pkg]:
			seen[pkg] = true
			queue = append(queue, pkg.Imports()...)
		}
	}
	return false
}
