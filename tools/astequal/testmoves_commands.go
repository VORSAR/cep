package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
)

// A command runs in its Dir, and in the directory of the code that starts it when Dir is empty. So moved code may make
// a command only with exec.Command, and must give it at once a Dir that is never empty and names one directory from
// every package; any other way to make or to change one is refused.

// commandUses say how the declaration node may start a command in its own directory, each at the node that does.
func commandUses(info *types.Info, node ast.Node) map[ast.Node]string {
	u := commandReader{info: info, node: node, uses: map[ast.Node]string{}, named: map[*ast.Ident]bool{},
		given: map[ast.Expr]bool{}}
	ast.Inspect(node, u.giveDirs)
	ast.Inspect(node, u.read)
	return u.uses
}

// commandReader finds the commands of one declaration: uses is commandUses', named are the names of os/exec's Cmd that
// make none, a pointer's and a literal's, and given the places of a Dir that the code gives a real directory.
type commandReader struct {
	info  *types.Info
	node  ast.Node
	uses  map[ast.Node]string
	named map[*ast.Ident]bool
	given map[ast.Expr]bool
}

const (
	noDir     = "makes an exec.Cmd with no Dir"
	unsureDir = "gives an exec.Cmd a Dir that may be empty or relative"
)

// giveDirs records the assignments of n that give a command's Dir a real directory.
func (u commandReader) giveDirs(n ast.Node) bool {
	targets, values := pairedTargets(n)
	for i, target := range targets {
		u.given[target] = u.isDir(target) && isRealDirectory(u.info, u.node, values[i])
	}
	return true
}

// read records how the node n itself makes a command, or changes its Dir.
func (u commandReader) read(n ast.Node) bool {
	for _, target := range assignedTargets(n) {
		if u.isDir(target) && !u.given[target] {
			u.uses[target] = unsureDir
		}
	}
	switch x := n.(type) {
	case *ast.StarExpr:
		u.named[typeIdent(x.X)] = true
	case *ast.UnaryExpr:
		if u.isDir(x.X) { // its address
			u.uses[x] = unsureDir
		}
	case *ast.CompositeLit:
		u.named[typeIdent(x.Type)] = true
		u.literal(x)
	case *ast.Ident:
		u.name(x)
	}
	return true
}

// name records a name of the type Cmd that makes one: that of a variable, a field or new.
func (u commandReader) name(id *ast.Ident) {
	if tn, ok := u.info.Uses[id].(*types.TypeName); ok && isCmd(tn.Type()) && !u.named[id] {
		u.uses[id] = noDir
	}
}

// literal records a literal of a command, or of a pointer to one in a list, with no real directory.
func (u commandReader) literal(x *ast.CompositeLit) {
	t := u.info.TypeOf(x)
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	if !isCmd(t) {
		return
	}
	u.uses[x] = noDir
	for _, e := range x.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok && isDirElement(e) {
			if delete(u.uses, x); !isRealDirectory(u.info, u.node, kv.Value) {
				u.uses[x] = unsureDir
			}
		}
	}
}

// isDir reports a selection of a command's Dir.
func (u commandReader) isDir(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	return ok && isCmdDir(u.info.Uses[sel.Sel])
}

// isCmdDir reports the field Dir of an os/exec.Cmd.
func isCmdDir(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && v.IsField() && v.Name() == "Dir" && v.Pkg() != nil && v.Pkg().Path() == "os/exec"
}

// isCmd reports os/exec's type Cmd.
func isCmd(t types.Type) bool { return t != nil && types.TypeString(t, nil) == "os/exec.Cmd" }

// isDirElement reports a composite literal's element that sets a field Dir.
func isDirElement(e ast.Expr) bool {
	kv, ok := e.(*ast.KeyValueExpr)
	if !ok {
		return false
	}
	key, ok := kv.Key.(*ast.Ident)
	return ok && key.Name == "Dir"
}

// typeIdent is the name a type expression ends in; nil for a type that is not a name.
func typeIdent(e ast.Expr) *ast.Ident {
	if e == nil {
		return nil
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	}
	return nil
}

// givenDirectory are the names of the functions node calls for a command it gives a directory at once: the statement
// puts the call's result in a variable, and one after it in the same list gives the variable's Dir a value (which
// commandUses judges), with no use of the variable between the two but to set its other fields.
func givenDirectory(info *types.Info, node ast.Node) map[*ast.Ident]bool {
	given := map[*ast.Ident]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		list := statementsOf(n)
		for i, stmt := range list {
			if made, cmd := madeBy(info, stmt); made != nil && setsDirFirst(info, list[i+1:], cmd) {
				given[made] = true
			}
		}
		return true
	})
	return given
}

// statementsOf are the statements n runs one after the other.
func statementsOf(n ast.Node) []ast.Stmt {
	switch n := n.(type) {
	case *ast.BlockStmt:
		return n.List
	case *ast.CaseClause:
		return n.Body
	case *ast.CommClause:
		return n.Body
	}
	return nil
}

// madeBy is the name of the function whose result the statement stmt puts in a variable alone, and the variable; nil
// for another statement.
func madeBy(info *types.Info, stmt ast.Stmt) (*ast.Ident, types.Object) {
	var n ast.Node = stmt
	if decl, ok := stmt.(*ast.DeclStmt); ok {
		if gd := decl.Decl.(*ast.GenDecl); len(gd.Specs) == 1 {
			n = gd.Specs[0]
		}
	}
	targets, values := pairedTargets(n)
	if len(targets) != 1 {
		return nil, nil
	}
	id, isName := ast.Unparen(targets[0]).(*ast.Ident)
	call, isCall := ast.Unparen(values[0]).(*ast.CallExpr)
	if !isName || !isCall {
		return nil, nil
	}
	return typeIdent(call.Fun), info.ObjectOf(id)
}

// setsDirFirst reports whether the statements give cmd's Dir a value before they use cmd for anything but a field's
// assignment.
func setsDirFirst(info *types.Info, stmts []ast.Stmt, cmd types.Object) bool {
	for _, stmt := range stmts {
		fields, sets := fieldsSet(info, stmt, cmd)
		uses := false
		ast.Inspect(stmt, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			uses = uses || ok && info.Uses[id] == cmd && !fields[id]
			return true
		})
		if uses || sets {
			return sets && !uses
		}
	}
	return false
}

// fieldsSet are the names of cmd the statement stmt assigns a field of; sets reports its Dir among them.
func fieldsSet(info *types.Info, stmt ast.Stmt, cmd types.Object) (names map[*ast.Ident]bool, sets bool) {
	names = map[*ast.Ident]bool{}
	targets, _ := pairedTargets(stmt)
	for _, target := range targets {
		sel, ok := ast.Unparen(target).(*ast.SelectorExpr)
		if !ok {
			continue
		}
		if id, ok := ast.Unparen(sel.X).(*ast.Ident); ok && info.Uses[id] == cmd {
			names[id] = true
			sets = sets || isCmdDir(info.Uses[sel.Sel])
		}
	}
	return names, sets
}

// realDirectories are the functions whose result is a directory that is never empty and no package's, by package path
// and name.
var realDirectories = map[[2]string]bool{{"testing", "TempDir"}: true, {"os", "TempDir"}: true}

// isRealDirectory reports a value that names one directory from every package and is never empty, however the
// declaration node runs: a constant absolute path, a call of one of realDirectories, a path joined to such a value, or
// a local that is given nothing else.
func isRealDirectory(info *types.Info, node ast.Node, e ast.Expr) bool {
	if text, isConst := constantText(info, e); isConst {
		return path.IsAbs(text)
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		return givesDirectory(info, node, x)
	case *ast.Ident:
		values, all := givenValues(info, node, info.ObjectOf(x))
		return all && !slices.ContainsFunc(values, func(v ast.Expr) bool {
			return v.End() > x.Pos() || !isRealDirectory(info, node, v) // a later value may be put there in a loop
		})
	}
	return false
}

// givesDirectory is isRealDirectory of a call.
func givesDirectory(info *types.Info, node ast.Node, call *ast.CallExpr) bool {
	fn := calledFunc(info, call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	joins := fn.FullName() == "path/filepath.Join" && !call.Ellipsis.IsValid() && len(call.Args) > 0
	return realDirectories[[2]string{fn.Pkg().Path(), fn.Name()}] || joins && isRealDirectory(info, node, call.Args[0])
}

// givenValues are the values the declaration node gives the local obj, "" for one declared with none, as text's is; all
// is false when it may hold another: it is a parameter, takes a part of a value or one of several results, or its
// address is taken.
func givenValues(info *types.Info, node ast.Node, obj types.Object) (values []ast.Expr, all bool) {
	if !isLocalVar(obj) || slices.Contains(addressed(info, node), obj) {
		return nil, false
	}
	stores, paired := 0, 0
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Defs[id] == obj {
			stores++
		}
		if spec, ok := n.(*ast.ValueSpec); ok && len(spec.Values) == 0 && specDeclares(info, spec, obj) {
			empty := &ast.BasicLit{ValuePos: spec.End(), Kind: token.STRING, Value: `""`}
			values, paired = append(values, empty), paired+1
		}
		stores += len(named(allTargets(n), info.Uses, obj))
		targets, given := pairedTargets(n)
		for _, i := range append(named(targets, info.Uses, obj), named(targets, info.Defs, obj)...) {
			values, paired = append(values, given[i]), paired+1
		}
		return true
	})
	return values, paired > 0 && paired == stores
}

// specDeclares reports whether the variable declaration spec declares obj.
func specDeclares(info *types.Info, spec *ast.ValueSpec, obj types.Object) bool {
	return slices.ContainsFunc(spec.Names, func(id *ast.Ident) bool { return info.Defs[id] == obj })
}

// allTargets are the places the node n stores to, whatever it stores: an assignment's and a range's.
func allTargets(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.RangeStmt:
		return []ast.Expr{n.Key, n.Value}
	}
	return nil
}

// named are the indexes of the expressions that are a name objects gives obj.
func named(exprs []ast.Expr, objects map[*ast.Ident]types.Object, obj types.Object) []int {
	var indexes []int
	for i, e := range exprs {
		if e == nil {
			continue
		}
		if id, ok := ast.Unparen(e).(*ast.Ident); ok && objects[id] == obj {
			indexes = append(indexes, i)
		}
	}
	return indexes
}
