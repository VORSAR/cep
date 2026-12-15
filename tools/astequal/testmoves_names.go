package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// A test binary and a package have names a test can read: os.Args[0] is the binary's path, a stack names functions by
// their package, %T spells a type with its package's name. A move changes each, so moved code that reads one computes
// something else in its destination, though every token of it is equal.

// namingObjects are what names the running test binary, or the package or file of the code that asks, by package path
// and name (a method or a field as ".<Name>").
var namingObjects = map[[2]string]bool{
	{"os", "Args"}: true, {"os", "Executable"}: true,
	{"runtime", "FuncForPC"}: true, {"runtime", "CallersFrames"}: true, {"runtime", "Stack"}: true,
	{"runtime/debug", "Stack"}: true, {"runtime/debug", "PrintStack"}: true, {"runtime/debug", "ReadBuildInfo"}: true,
	{"runtime/pprof", "Lookup"}: true,                          // a profile's text names functions, as a stack does
	{"flag", "CommandLine"}:     true, {"flag", "Usage"}: true, // the command line's flag set is named os.Args[0]
	{"log", "Lshortfile"}: true, {"log", "Llongfile"}: true, {"log/slog", ".AddSource"}: true,
	{"testing", "Coverage"}: true, {"testing", ".ArtifactDir"}: true,
}

// typeNamingObjects are what of package reflect spells a type with its package's name or path: Name does for the type
// arguments of an instantiated type.
var typeNamingObjects = map[string]bool{
	"(reflect.Type).String": true, "(reflect.Type).Name": true, "(reflect.Type).PkgPath": true,
	"(reflect.Value).String": true,
}

// nameRefusals refuse each read, in the moved or copied declaration node, of a name the move changes: one of
// namingObjects; and a type's spelling with its package, when the type may be one a test file declares, which takes
// the destination's name (a type that stays keeps its own). What only sets os.Args reads nothing (unreadArgs), and nor
// does a registration on flag.CommandLine. A failure's text, which the testing package's methods format, is no read: no
// passing test sees it.
func nameRefusals(c *typeCheckedSide, p movedPair, node ast.Node, info *types.Info) []string {
	r := nameReader{c: c, info: info, unread: unreadArgs(info, node), testTypes: declaresTestType(c, node)}
	ast.Inspect(node, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isFlagCall(call, info) {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && isCommandLine(sel.X, info) {
				r.unread[sel.X.(*ast.SelectorExpr).Sel] = true
			}
		}
		return true
	})
	var refused []string
	ast.Inspect(node, func(n ast.Node) bool {
		if what := r.reads(n); what != "" {
			refused = append(refused, fmt.Sprintf("%s %s reads %s (%s), which names the test binary or the package it "+
				"runs in", p.at, p.path, what, positionOf(c, n.Pos())))
		}
		return true
	})
	return refused
}

// nameReader finds the reads of one declaration: unread are the names that read nothing, and testTypes reports that the
// declaration's package has a type of a test file, which a value of an interface type may then hold.
type nameReader struct {
	c         *typeCheckedSide
	info      *types.Info
	unread    map[*ast.Ident]bool
	testTypes bool
}

// reads is what the node itself reads of nameRefusals' names, as <package>.<Name>; "" for nothing.
func (r nameReader) reads(n ast.Node) string {
	switch n := n.(type) {
	case *ast.Ident:
		obj := r.info.Uses[n]
		if obj == nil || obj.Pkg() == nil || r.unread[n] {
			return ""
		}
		if namingObjects[[2]string{obj.Pkg().Path(), memberName(obj)}] || r.testTypes && spellsType(obj) {
			return obj.Pkg().Name() + "." + obj.Name()
		}
	case *ast.CallExpr:
		if r.printsTestType(n) {
			return "fmt." + calledFunc(r.info, n).Name()
		}
	}
	return ""
}

// memberName is an object's name, after a dot when it is a method or a field.
func memberName(obj types.Object) string {
	switch obj := obj.(type) {
	case *types.Func:
		if obj.Signature().Recv() != nil {
			return "." + obj.Name()
		}
	case *types.Var:
		if obj.IsField() {
			return "." + obj.Name()
		}
	}
	return obj.Name()
}

// spellsType reports a method of package reflect that spells a type with its package (typeNamingObjects), or the
// PkgPath field of a method or a struct field.
func spellsType(obj types.Object) bool {
	if fn, ok := obj.(*types.Func); ok {
		return typeNamingObjects[fn.FullName()]
	}
	return obj.Pkg().Path() == "reflect" && memberName(obj) == ".PkgPath"
}

// printsTestType reports a call of a fmt function that may print the name of a test file's type: an argument printed
// with %T or %#v (or under a format that is no constant) whose type may hold one, or a reflect.Type, which prints as
// the type it describes.
func (r nameReader) printsTestType(call *ast.CallExpr) bool {
	fn := calledFunc(r.info, call)
	if !r.testTypes || fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
		return false
	}
	return slices.ContainsFunc(fmtPrintedArgs(r.info, call), func(arg printedArg) bool {
		return arg.typeNames && r.holdsTestType(r.info.TypeOf(arg.expr), map[types.Type]bool{})
	}) || slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
		t := r.info.TypeOf(arg)
		return t != nil && types.TypeString(t, nil) == "reflect.Type"
	})
}

// holdsTestType reports a type whose spelling names one a test file declares: the type itself, one it is made of, or
// whatever an interface or a type parameter in its place may be.
func (r nameReader) holdsTestType(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	if named, ok := types.Unalias(t).(*types.Named); ok && isTestFileObject(r.c, named.Obj()) {
		return true
	}
	return types.IsInterface(t) ||
		slices.ContainsFunc(spelledParts(t), func(part types.Type) bool { return r.holdsTestType(part, seen) })
}

// spelledParts are the types t's spelling spells in turn: a named type's type arguments, a struct literal's fields',
// any other type's elements'.
func spelledParts(t types.Type) []types.Type {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		return slices.Collect(t.TypeArgs().Types())
	case *types.Struct:
		var parts []types.Type
		for f := range t.Fields() {
			parts = append(parts, f.Type())
		}
		return parts
	}
	return innerTypes(t)
}

// declaresTestType reports whether some test file of the package holding node declares a type, at package level or in a
// function.
func declaresTestType(c *typeCheckedSide, node ast.Node) bool {
	file := c.fset.Position(node.Pos()).Filename
	for _, cu := range c.units {
		if !slices.Contains(cu.unit.files, file) {
			continue
		}
		for id, obj := range cu.info.Defs {
			if _, isType := obj.(*types.TypeName); isType &&
				strings.HasSuffix(c.fset.Position(id.Pos()).Filename, "_test.go") {
				return true
			}
		}
	}
	return false
}

// unreadArgs are the names of os.Args in node that read nothing of it: the whole variable assigned a new value, or
// itself assigned to _; and one saved in a local that only ever goes back into os.Args, as a test that replaces the
// arguments for the code it tests does. An element, a slice or the address of os.Args is a read.
func unreadArgs(info *types.Info, node ast.Node) map[*ast.Ident]bool {
	u := argsUse{info: info, unread: map[*ast.Ident]bool{}, saved: map[types.Object]*ast.Ident{},
		restored: map[*ast.Ident]bool{}}
	ast.Inspect(node, func(n ast.Node) bool {
		targets, values := pairedTargets(n)
		for i := range targets {
			u.store(targets[i], values[i])
		}
		return true
	})
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] != nil && !u.restored[id] {
			delete(u.saved, info.Uses[id]) // the saved value goes somewhere else too
		}
		return true
	})
	for _, args := range u.saved {
		u.unread[args] = true
	}
	return u.unread
}

// pairedTargets are the targets an assignment or a variable's declaration stores to, each with its own value; none for
// another node, an operator assignment or one value of several results.
func pairedTargets(n ast.Node) (targets, values []ast.Expr) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
			targets, values = n.Lhs, n.Rhs
		}
	case *ast.ValueSpec:
		for _, name := range n.Names {
			targets = append(targets, name)
		}
		values = n.Values
	}
	if len(targets) != len(values) {
		return nil, nil
	}
	return targets, values
}

// argsUse gathers how one declaration stores os.Args: saved are the locals holding it, each with the name it was read
// by, and restored the names of locals assigned to os.Args.
type argsUse struct {
	info     *types.Info
	unread   map[*ast.Ident]bool
	saved    map[types.Object]*ast.Ident
	restored map[*ast.Ident]bool
}

// store reads one assignment of value to target.
func (u argsUse) store(target, value ast.Expr) {
	if args := u.argsName(target); args != nil {
		u.unread[args] = true
		if id, ok := ast.Unparen(value).(*ast.Ident); ok {
			u.restored[id] = true
		}
	}
	args, id := u.argsName(value), (*ast.Ident)(nil)
	if args != nil {
		id, _ = ast.Unparen(target).(*ast.Ident)
	}
	switch {
	case id == nil:
	case id.Name == "_":
		u.unread[args] = true
	case isLocalDefinition(u.info.Defs[id]):
		u.saved[u.info.Defs[id]] = args
	}
}

// isLocalDefinition reports the definition of a variable inside a function: no other declaration can read it.
func isLocalDefinition(obj types.Object) bool {
	return obj != nil && !isPackageVar(obj)
}

// argsName is the name of os.Args when e is that variable whole; nil for any other expression.
func (u argsUse) argsName(e ast.Expr) *ast.Ident {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if sel, isSel := ast.Unparen(e).(*ast.SelectorExpr); isSel {
		id, ok = sel.Sel, true
	}
	if !ok {
		return nil
	}
	v, isVar := u.info.Uses[id].(*types.Var)
	if !isVar || !isPackageVar(v) || v.Pkg().Path() != "os" || v.Name() != "Args" {
		return nil
	}
	return id
}
