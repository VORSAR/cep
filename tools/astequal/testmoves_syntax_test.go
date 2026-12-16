package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// syntaxMove moves TestA from p to q, its file's declarations being before there and after here, and returns the lines
// that differ or are refused. copies are the helpers of p/h_test.go, which stays, that the move copies: copied is the
// copy of it in q.
func syntaxMove(t *testing.T, before, after string, decls []string, stays, copied string, copies ...string) []string {
	t.Helper()
	header := func(pkg string) string { return "package " + pkg + "\n\nimport \"testing\"\n\n" }
	fset := token.NewFileSet()
	stayFile := header("p_test") + "func TestH(t *testing.T) {}\n\n" + stays
	b := module(t, fset, "p/p.go", moveProd, "p/a_test.go", header("p_test")+before, "p/h_test.go", stayFile)
	a := module(t, fset, "p/p.go", moveProd, "p/h_test.go", stayFile, "q/a_test.go", header("q_test")+copied+after)
	b.changed = []string{"p/a_test.go", "q/a_test.go"}
	a.changed = b.changed
	mv := testMove{from: "p", to: "q"}
	for _, d := range append([]string{"TestA"}, decls...) {
		mv.decls = append(mv.decls, "p/p_test."+d)
	}
	for _, c := range copies {
		mv.copies = append(mv.copies, pathMove{from: "p/p_test." + c, to: "q/q_test." + c})
	}
	o, err := compareKindSides(b, a, &renameMap{schema: 2, moves: []testMove{mv}}, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return slices.Concat(o.differ, o.refused)
}

// Each change keeps the declaration's nodes and tokens, in order, and only puts one in another place or drops a mark.
// Run with go test, the first two tests fail before such a move and pass after it: they check nothing any more.
func TestMoveChangingOnlyTheShapeOfADeclarationDiffers(t *testing.T) {
	t.Parallel()
	test := func(body string) string { return "func TestA(t *testing.T) {\n" + body + "\n}\n" }
	const bound = "\txs := []int{1, 2, 3}\n\tfor _, x := range xs[%] {\n\t\tif x > 1 {\n\t\t\tt.Fatal(x)\n\t\t}\n\t}"
	const myInt = "\tvar a any = my(1)\n\tif _, ok := a.(int); ok {\n\t\tt.Fatal(\"ran\")\n\t}"
	const receive = "\tc := make(chan int, 1)\n\tselect {\n\t%\n\t\tt.Fatal(\"ran\")\n\t}"
	with := func(body, part string) string { return test(strings.Replace(body, "%", part, 1)) }
	const helper, useHelper = "func hc(xs []int) []int { return xs[%] }\n\n", "\t_ = hc([]int{1})"
	const usesHelper = "func TestU(t *testing.T) { _ = hc(nil) }\n"
	for _, c := range []struct {
		name, before, after string
		decls, copies       []string
		stays, copied       string
		want                string
	}{
		{name: "a slice's bound", before: with(bound, "1:"), after: with(bound, ":1"),
			want: "q/q_test.TestA differs from p/p_test.TestA moved"},
		{name: "an alias made a new type", before: "type my = int\n\n" + test(myInt), after: "type my int\n\n" + test(myInt),
			decls: []string{"my"}, want: "q/q_test.my differs from p/p_test.my moved"},
		{name: "a copied helper's bound", before: test(useHelper), after: test(useHelper),
			stays: strings.Replace(helper, "%", "1:", 1) + usesHelper, copied: strings.Replace(helper, "%", ":1", 1),
			copies: []string{"hc"}, want: "q/q_test.hc differs from p/p_test.hc moved"},
		{name: "a receive moved into the default", before: with(receive, "case <-c:"), after: with(receive, "default:\n\t\t<-c"),
			want: "q/q_test.TestA differs from p/p_test.TestA moved"},
		{name: "a constant made a variable", before: "const n = 1\n\n" + test("\t_ = n"), after: "var n = 1\n\n" + test("\t_ = n"),
			decls: []string{"n"}, want: "q/q_test.n differs from p/p_test.n moved"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if lines := syntaxMove(t, c.before, c.after, c.decls, c.stays, c.copied, c.copies...); !slices.Contains(lines, c.want) {
				t.Errorf("lines %q, want one to be %q", lines, c.want)
			}
			same := c.copied
			if same != "" {
				same = strings.Replace(helper, "%", "1:", 1)
			}
			if lines := syntaxMove(t, c.before, c.before, c.decls, c.stays, same, c.copies...); len(lines) > 0 {
				t.Errorf("moved as it is: lines %q, want none", lines)
			}
		})
	}
}

// outsideDeclarations are the go/ast node types no declaration's compared text holds: files, packages, comments,
// which a move may change, and the parsed form of one.
var outsideDeclarations = []string{"Comment", "CommentGroup", "Directive", "File", "Package"}

// Every field of every node type a declaration may hold shows in the printed text: one that is set, taken away, or set
// in place of another of its type changes it. The node types are go/ast's own, read from its export data, so one a Go
// release adds joins the test.
func TestUnqualifiedTextShowsEveryFieldOfEveryNode(t *testing.T) {
	t.Parallel()
	for _, node := range astNodeTypes(t) {
		texts := map[string]string{nodeSyntax(reflect.New(node).Interface().(ast.Node)): "no field"}
		full := reflect.New(node)
		for i := range node.NumField() {
			full.Elem().Field(i).Set(sampleOf(t, node.Field(i).Type))
		}
		whole := nodeSyntax(full.Interface().(ast.Node))
		for i := range node.NumField() {
			f := node.Field(i)
			if !f.IsExported() {
				t.Errorf("%s.%s is not exported: the text cannot show it", node, f.Name)
				continue
			}
			only, without := reflect.New(node), reflect.New(node)
			without.Elem().Set(full.Elem())
			without.Elem().Field(i).SetZero()
			only.Elem().Field(i).Set(sampleOf(t, f.Type))
			text := nodeSyntax(only.Interface().(ast.Node))
			if isUncompared(f.Type) {
				if nodeSyntax(without.Interface().(ast.Node)) != whole {
					t.Errorf("%s.%s is a comment or a deprecated link, and the text shows it", node, f.Name)
				}
				continue
			}
			if nodeSyntax(without.Interface().(ast.Node)) == whole {
				t.Errorf("%s without its %s prints as with it", node, f.Name)
			}
			if other, held := texts[text]; held {
				t.Errorf("%s with %s alone prints as with %s:\n%s", node, f.Name, other, text)
			}
			texts[text] = f.Name
		}
	}
}

// nodeSyntax is the printed text of a node alone, with no types to say what its names are.
func nodeSyntax(n ast.Node) string { return (&syntaxPrinter{info: &types.Info{}}).text(n) }

// astNodes are a value of each go/ast node type a declaration may hold.
func astNodes() []ast.Node {
	return []ast.Node{&ast.ArrayType{}, &ast.AssignStmt{}, &ast.BadDecl{}, &ast.BadExpr{}, &ast.BadStmt{}, &ast.BasicLit{},
		&ast.BinaryExpr{}, &ast.BlockStmt{}, &ast.BranchStmt{}, &ast.CallExpr{}, &ast.CaseClause{}, &ast.ChanType{},
		&ast.CommClause{}, &ast.CompositeLit{}, &ast.DeclStmt{}, &ast.DeferStmt{}, &ast.Ellipsis{}, &ast.EmptyStmt{},
		&ast.ExprStmt{}, &ast.Field{}, &ast.FieldList{}, &ast.ForStmt{}, &ast.FuncDecl{}, &ast.FuncLit{}, &ast.FuncType{},
		&ast.GenDecl{}, &ast.GoStmt{}, &ast.Ident{}, &ast.IfStmt{}, &ast.ImportSpec{}, &ast.IncDecStmt{}, &ast.IndexExpr{},
		&ast.IndexListExpr{}, &ast.InterfaceType{}, &ast.KeyValueExpr{}, &ast.LabeledStmt{}, &ast.MapType{}, &ast.ParenExpr{},
		&ast.RangeStmt{}, &ast.ReturnStmt{}, &ast.SelectStmt{}, &ast.SelectorExpr{}, &ast.SendStmt{}, &ast.SliceExpr{},
		&ast.StarExpr{}, &ast.StructType{}, &ast.SwitchStmt{}, &ast.TypeAssertExpr{}, &ast.TypeSpec{}, &ast.TypeSwitchStmt{},
		&ast.UnaryExpr{}, &ast.ValueSpec{}}
}

// astNodeTypes are the types of astNodes, which must be every exported struct type of go/ast whose pointer is a Node
// but outsideDeclarations.
func astNodeTypes(t *testing.T) []reflect.Type {
	t.Helper()
	pkg, err := exportImporter(token.NewFileSet()).Import("go/ast")
	if err != nil {
		t.Fatal(err)
	}
	node := pkg.Scope().Lookup("Node").Type().Underlying().(*types.Interface)
	var want []string
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || !tn.Exported() || slices.Contains(outsideDeclarations, name) {
			continue
		}
		if _, isStruct := tn.Type().Underlying().(*types.Struct); isStruct && types.Implements(types.NewPointer(tn.Type()), node) {
			want = append(want, name)
		}
	}
	var nodes []reflect.Type
	var names []string
	for _, n := range astNodes() {
		nodes = append(nodes, reflect.TypeOf(n).Elem())
		names = append(names, nodes[len(nodes)-1].Name())
	}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Fatalf("astNodes holds %q; go/ast declares %q", names, want)
	}
	return nodes
}

// sampleOf is a value of a node field's type t other than its zero: a node with nothing in it for a child.
func sampleOf(t *testing.T, typ reflect.Type) reflect.Value {
	t.Helper()
	for _, child := range []any{&ast.Ident{Name: "x"}, &ast.BranchStmt{Tok: token.BREAK}, &ast.GenDecl{Tok: token.VAR}, &ast.ValueSpec{}} {
		if v := reflect.ValueOf(child); typ.Kind() == reflect.Interface && v.Type().Implements(typ) {
			return v
		}
	}
	switch typ.Kind() {
	case reflect.Pointer:
		return reflect.New(typ.Elem())
	case reflect.Slice:
		return reflect.Append(reflect.Zero(typ), sampleOf(t, typ.Elem()))
	case reflect.Bool:
		return reflect.ValueOf(true).Convert(typ)
	case reflect.Int:
		return reflect.ValueOf(1).Convert(typ)
	case reflect.String:
		return reflect.ValueOf("s").Convert(typ)
	}
	t.Fatalf("no sample of %s", typ)
	return reflect.Value{}
}
