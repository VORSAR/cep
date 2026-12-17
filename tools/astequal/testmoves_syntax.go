package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"
)

// unqualifiedText prints a declaration node whole: each node with its type and every field go/ast gives it, by the
// field's name, so two declarations print alike only when their trees are alike. The printer walks the fields of the
// node itself and knows no list of forms, so no child, mark or token can be left out unsaid; what it does leave out, or
// prints another way, is said here:
//   - a position prints as set or unset, which is what it tells beside its place (an alias's =, a call's ...);
//   - comments and go/ast's deprecated object links are left out (isUncompared), but for the //go: lines, which follow
//     the tree (besideText);
//   - a selector on an imported package name prints as its object alone, since a qualifier comes or goes with a move;
//   - a string literal that is a path prints as the path form reads it (when form is set), and any other text the code
//     opens after its path.
//
// A spec is printed under its declaration's keyword, which is no part of it, and a constant with its value. An
// Example's output comment, which go test checks, follows as the canonical form prints it.
func unqualifiedText(c *typeCheckedSide, node ast.Node, form *pathForm) string {
	name := c.fset.Position(node.Pos()).Filename
	info := c.typeInfoOfFile(name)
	p := syntaxPrinter{info: info, form: form, paths: opened(info, node)}
	text := keywordOf(c.files[name], node) + p.text(node) + withoutGenerate(besideText(c, node))
	if fn, ok := node.(*ast.FuncDecl); ok {
		if output := exampleOutput(fn, c.files[name].Comments); output != "" {
			text += "output comment:\n" + output
		}
	}
	return text
}

// withoutGenerate is text with no //go:generate line: go generate reads one for its whole file, wherever it stands, and
// neither the compiler nor a test does.
func withoutGenerate(text string) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, "//go:generate ") {
			b.WriteString(line)
		}
	}
	return b.String()
}

// keywordOf is the keyword of the declaration of file that holds the spec node, on a line of its own; "" for any other
// node.
func keywordOf(file *ast.File, node ast.Node) string {
	if gd, _ := groupOf(file, node); gd != nil {
		return gd.Tok.String() + "\n"
	}
	return ""
}

// syntaxPrinter prints nodes as unqualifiedText says, one line for each node, field and token.
type syntaxPrinter struct {
	b     strings.Builder
	info  *types.Info
	form  *pathForm
	paths map[ast.Expr]openedPath // what the code opens
}

// text is the printed node.
func (p *syntaxPrinter) text(n ast.Node) string {
	p.node("", n)
	return p.b.String()
}

// line prints one line; a string in it is quoted, so it holds no other.
func (p *syntaxPrinter) line(format string, args ...any) { fmt.Fprintf(&p.b, format+"\n", args...) }

// node prints the node n, the value of the field named field.
func (p *syntaxPrinter) node(field string, n ast.Node) {
	if path, ok := p.form.pathOf(p.info, n, p.paths); ok {
		p.line("%s%T path:%s", field, n, path)
		if _, isLit := n.(*ast.BasicLit); isLit {
			return
		}
	}
	if sel, ok := n.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok && isPackageName(p.info, id) {
			p.node(field, sel.Sel)
			return
		}
	}
	p.line("%s%T {", field, n)
	for f, v := range reflect.ValueOf(n).Elem().Fields() {
		if !isUncompared(f.Type) {
			p.value(f.Name+": ", v)
		}
	}
	p.line("}")
}

// value prints the value v of the field named field: a node, a list of them, a position, or what only prints as itself
// (a name, a literal's text, a token, a direction, a mark).
func (p *syntaxPrinter) value(field string, v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			p.line("%snil", field)
			return
		}
		p.node(field, v.Interface().(ast.Node)) // every field of these kinds holds one: TestUnqualifiedText… walks them
	case reflect.Slice:
		p.line("%s%d [", field, v.Len())
		for _, e := range v.Seq2() {
			p.value("", e)
		}
		p.line("]")
	case reflect.String:
		p.line("%s%q", field, v.String())
	default:
		if pos, ok := v.Interface().(token.Pos); ok {
			p.line("%sset=%t", field, pos.IsValid())
			return
		}
		p.line("%s%v", field, v.Interface())
	}
}

// isUncompared reports the type of a field the text leaves out: a comment, or a link of go/ast's deprecated object
// resolution.
func isUncompared(t reflect.Type) bool {
	if t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	switch t {
	case reflect.TypeFor[*ast.CommentGroup](), reflect.TypeFor[*ast.Object](), reflect.TypeFor[*ast.Scope]():
		return true
	}
	return false
}
