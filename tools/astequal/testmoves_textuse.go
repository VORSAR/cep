package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// Text that has the shape of a path (pathForm) names a file only in code that opens it. So each such text of the moved
// code is followed to its uses, through the variables, struct fields and helpers of the moved code that hold it. Text
// the code only compares or prints is text. Text it opens, or hands to production code that may open files, is a path.
// Any other text is unsure, and proves nothing: a function this file does not know makes a move refused, not accepted.

// textUse is what code does with a text.
type textUse uint8

const (
	opensText    textUse = 1 << iota // it opens the path
	handsText                        // it hands the text to production code that may open it, or only compare it
	comparesText                     // its result depends on how the text is written
	printsText                       // it writes the text in a test's output
	losesText                        // it hands the text on where its use is not followed
)

// isText reports a text that names no file the code opens.
func (u textUse) isText() bool { return u&(opensText|handsText|losesText) == 0 }

// isPath reports a text whose only use, beside a test's output, is to name a file the code opens. Production code that
// may open a file is taken to open text that starts as no other text does, with a dot or two: dotted.
func (u textUse) isPath(dotted bool) bool {
	if dotted && u&handsText != 0 {
		u = u&^handsText | opensText
	}
	return u&^printsText == opensText
}

// textReader follows the texts of some declarations of one side.
type textReader struct {
	c        *typeCheckedSide
	infos    map[ast.Node]*types.Info // each declaration → its file's type information
	parents  map[ast.Node]ast.Node
	declared map[token.Pos]bool          // the objects the declarations declare, by place
	used     map[token.Pos][]*ast.Ident  // the names that use each object, by its place
	funcs    map[token.Pos]*ast.FuncDecl // the functions among the declarations, by place
	results  map[token.Pos]bool          // the named results of their functions
	run      *runReader
	asksName bool                 // a declaration asks a test for its name, which holds a subtest's
	openers  map[*types.Func]bool // each production function judged → whether it may open a file
	readers  map[*types.Func]bool // each judged → whether it only reads a text it is given
	keepers  map[*runCode]bool    // the code of each judged → whether it may keep one
}

// newTextReader reads the declarations nodes of run's side.
func newTextReader(run *runReader, nodes []ast.Node) *textReader {
	c := run.c
	r := &textReader{c: c, run: run, infos: map[ast.Node]*types.Info{}, parents: map[ast.Node]ast.Node{},
		declared: map[token.Pos]bool{}, used: map[token.Pos][]*ast.Ident{}, funcs: map[token.Pos]*ast.FuncDecl{},
		results: map[token.Pos]bool{}, openers: map[*types.Func]bool{},
		readers: map[*types.Func]bool{}, keepers: map[*runCode]bool{}}
	for _, node := range nodes {
		if r.infos[node] != nil { // a spec of two names is the declaration of each
			continue
		}
		info := c.typeInfoOfFile(c.fset.Position(node.Pos()).Filename)
		r.infos[node] = info
		var open []ast.Node
		ast.Inspect(node, func(n ast.Node) bool {
			if n == nil {
				open = open[:len(open)-1]
				return true
			}
			if len(open) > 0 {
				r.parents[n] = open[len(open)-1]
			}
			open = append(open, n)
			r.list(info, n)
			return true
		})
	}
	return r
}

// list records what the node n declares or uses.
func (r *textReader) list(info *types.Info, n ast.Node) {
	switch n := n.(type) {
	case *ast.FuncDecl:
		r.funcs[n.Name.Pos()] = n
	case *ast.FuncType:
		for _, name := range resultNames(n) {
			r.results[name.Pos()] = true
		}
	case *ast.Ident:
		if obj := info.Defs[n]; obj != nil {
			r.declared[obj.Pos()] = true
		}
		if obj := info.Uses[n]; obj != nil {
			r.used[obj.Pos()] = append(r.used[obj.Pos()], n)
			r.asksName = r.asksName || obj.Pkg() != nil && obj.Pkg().Path() == "testing" && obj.Name() == "Name"
		}
	}
}

// declaration is the declaration that holds n, with its type information.
func (r *textReader) declaration(n ast.Node) (ast.Node, *types.Info) {
	for r.parents[n] != nil {
		n = r.parents[n]
	}
	return n, r.infos[n]
}

// heldText is an expression whose value holds the text: fields are the struct fields the text lies in, each after a
// dot, the innermost first.
type heldText struct {
	at     ast.Expr
	fields string
}

// anyPart is the fields of a text that lies somewhere in what a function returns, or deeper than maxFields. A struct
// may hold another of its own type, and that one another, so a text is followed through no more fields than that.
const (
	anyPart   = "*"
	maxFields = 8
)

// inField is the fields of the text in the struct whose field name holds it.
func (h heldText) inField(name string) string {
	if strings.Count(h.fields, ".") == maxFields {
		return anyPart
	}
	return h.fields + "." + name
}

// in is the same text in the value of the expression around it.
func (h heldText) in(e ast.Expr) (textUse, []heldText) { return 0, []heldText{{e, h.fields}} }

// useOf is what the declarations do with the text e.
func (r *textReader) useOf(e ast.Expr) textUse {
	var use textUse
	seen := map[heldText]bool{}
	for queue := []heldText{{at: e}}; len(queue) > 0; queue = queue[1:] {
		if seen[queue[0]] {
			continue
		}
		seen[queue[0]] = true
		if _, info := r.declaration(queue[0].at); queue[0].fields == anyPart && !holdsText(info.TypeOf(queue[0].at)) {
			use |= comparesText // a number, or a yes or no
			continue
		}
		how, next := r.step(queue[0])
		use, queue = use|how, append(queue, next...)
	}
	return use
}

// step is what the node around h does with the text, and what holds it next.
func (r *textReader) step(h heldText) (textUse, []heldText) {
	around := r.parents[h.at]
	if same := sameValue(h.at, around); same != nil {
		return h.in(same)
	}
	switch p := around.(type) {
	case *ast.BinaryExpr, *ast.CaseClause, *ast.SwitchStmt:
		return comparesText, nil
	case *ast.IndexExpr:
		return r.indexed(h, p)
	case *ast.CompositeLit, *ast.KeyValueExpr:
		return r.element(h, p)
	case *ast.SelectorExpr:
		return r.selected(h, p)
	case *ast.CallExpr:
		return r.given(h, p)
	case *ast.AssignStmt, *ast.ValueSpec, *ast.RangeStmt:
		return r.stored(h, p)
	case *ast.ReturnStmt:
		return r.returned(h, p)
	case *ast.ExprStmt:
		return 0, nil
	}
	return losesText, nil
}

// sameValue is the node around e when it is an expression whose value holds that of e: e itself, what e points to, a
// part of it, e with other text, or the address of a struct e makes; nil for any other.
func sameValue(e ast.Expr, around ast.Node) ast.Expr {
	switch p := around.(type) {
	case *ast.ParenExpr, *ast.StarExpr, *ast.SliceExpr, *ast.TypeAssertExpr:
		return p.(ast.Expr)
	case *ast.BinaryExpr:
		if p.Op == token.ADD {
			return p
		}
	case *ast.UnaryExpr:
		if _, made := e.(*ast.CompositeLit); made && p.Op == token.AND {
			return p
		}
	}
	return nil
}

// indexed follows a list or a map to its element, and judges a key: looked up, it is compared; stored, it is not
// followed.
func (r *textReader) indexed(h heldText, x *ast.IndexExpr) (textUse, []heldText) {
	if x.X == h.at {
		return h.in(x)
	}
	switch p := r.parents[x].(type) {
	case *ast.AssignStmt:
		if slices.Contains(p.Lhs, ast.Expr(x)) {
			return losesText, nil
		}
	case *ast.IncDecStmt:
		return losesText, nil
	}
	return comparesText, nil
}

// element follows a text to the composite literal it is an element of.
func (r *textReader) element(h heldText, around ast.Node) (textUse, []heldText) {
	kv, isPair := around.(*ast.KeyValueExpr)
	if isPair {
		around = r.parents[kv]
	}
	lit, isLit := around.(*ast.CompositeLit)
	_, info := r.declaration(h.at)
	if !isLit || info.TypeOf(lit) == nil {
		return losesText, nil
	}
	t := info.TypeOf(lit).Underlying()
	if p, ok := t.(*types.Pointer); ok { // the type of an element &T{…} that leaves out &T
		t = p.Elem().Underlying()
	}
	st, isStruct := t.(*types.Struct)
	switch {
	case !isStruct:
		return h.in(lit)
	case isPair:
		if field := info.Uses[typeIdent(kv.Key)]; field != nil {
			return 0, []heldText{{lit, h.inField(field.Name())}}
		}
		return losesText, nil
	}
	return 0, []heldText{{lit, h.inField(st.Field(slices.Index(lit.Elts, h.at)).Name())}}
}

// selected follows a struct to the field that holds the text, and a value to its method.
func (r *textReader) selected(h heldText, x *ast.SelectorExpr) (textUse, []heldText) {
	if x.Sel == h.at { // a name of another package
		return h.in(x)
	}
	_, info := r.declaration(x)
	sel := info.Selections[x]
	if sel == nil || sel.Kind() == types.MethodExpr {
		return losesText, nil
	}
	if call, isCall := r.parents[x].(*ast.CallExpr); sel.Kind() == types.MethodVal {
		if !isCall || call.Fun != ast.Expr(x) {
			return losesText, nil
		}
		return r.handed(h, sel.Obj().(*types.Func), call)
	}
	fields, known := h.fieldsIn(sel.Obj().Name())
	switch {
	case !known || len(sel.Index()) > 1: // a field of what holds no struct, or of an embedded one
		return losesText, nil
	case fields == noPart:
		return 0, nil
	}
	return 0, []heldText{{x, fields}}
}

// noPart is the fields of a text that lies in another field than the one selected.
const noPart = "-"

// fieldsIn are the fields the text lies in inside the struct's field name; known is false when h is no struct's.
func (h heldText) fieldsIn(name string) (fields string, known bool) {
	if h.fields == anyPart {
		return anyPart, true
	}
	outer, inner, known := strings.CutLast(h.fields, ".")
	if known && inner != name {
		return noPart, true
	}
	return outer, known
}

// given follows a text to the function it is an argument of.
func (r *textReader) given(h heldText, call *ast.CallExpr) (textUse, []heldText) {
	_, info := r.declaration(call)
	fun := info.Types[ast.Unparen(call.Fun)]
	switch {
	case !slices.Contains(call.Args, h.at): // the function itself
		return losesText, nil
	case fun.IsType(), isBuiltinCall(info, call, "append"):
		return h.in(call)
	case isBuiltinCall(info, call, "len"):
		return comparesText, nil
	case fun.IsBuiltin():
		return losesText, nil
	}
	if fn := callee(info, call); fn != nil {
		return r.handed(h, fn, call)
	}
	return r.givenLiteral(h, call)
}

// handed is what the function fn does with the text its call is given, as an argument or behind its receiver.
func (r *textReader) handed(h heldText, fn *types.Func, call *ast.CallExpr) (textUse, []heldText) {
	_, info := r.declaration(call)
	i := slices.Index(call.Args, h.at)
	how, held := libraryUse(info, fn, call, i)
	if how == printsText && fn.Name() == "Run" && r.asksName {
		return losesText, nil
	}
	switch param := paramOf(fn.Origin(), i); {
	case slices.Contains(openedBy(info, call), h.at):
		return opensText, nil
	case held: // fmt and strings give one text of all they are given
		return 0, []heldText{{at: call}}
	case how != 0:
		return how, nil
	case r.funcs[fn.Origin().Pos()] != nil && param != nil:
		return r.heldBy(param, h.fields)
	}
	return r.handedOn(fn, call)
}

// handedOn is handed for a function that is followed no further. What one that only reads the text returns may hold it.
func (r *textReader) handedOn(fn *types.Func, call *ast.CallExpr) (textUse, []heldText) {
	switch {
	case r.mayOpen(fn):
		return handsText, nil
	case r.onlyReads(fn):
		return comparesText, []heldText{{call, anyPart}}
	}
	return losesText, nil
}

// givenLiteral follows a text to the function literals the called local may be.
func (r *textReader) givenLiteral(h heldText, call *ast.CallExpr) (textUse, []heldText) {
	node, info := r.declaration(call)
	id, isName := ast.Unparen(call.Fun).(*ast.Ident)
	if !isName {
		return losesText, nil
	}
	values, all := givenValues(info, node, info.ObjectOf(id))
	if !all {
		return losesText, nil
	}
	var use textUse
	var next []heldText
	for _, v := range values {
		lit, isLit := ast.Unparen(v).(*ast.FuncLit)
		if !isLit {
			return losesText, nil
		}
		params := fieldObjects(info, lit.Type.Params)
		if len(params) == 0 {
			return losesText, nil
		}
		how, held := r.heldBy(params[min(slices.Index(call.Args, h.at), len(params)-1)], h.fields)
		use, next = use|how, append(next, held...)
	}
	return use, next
}

// stored follows a text to the variables an assignment, a declaration or a range puts it in.
func (r *textReader) stored(h heldText, stmt ast.Node) (textUse, []heldText) {
	_, info := r.declaration(h.at)
	var use textUse
	var next []heldText
	for _, target := range targetsOf(info, stmt, h.at) {
		id, isName := ast.Unparen(target).(*ast.Ident)
		switch {
		case !isName:
			use |= losesText
		case id.Name != "_":
			how, held := r.heldBy(info.ObjectOf(id), h.fields)
			use, next = use|how, append(next, held...)
		}
	}
	return use, next
}

// targetsOf are the places the statement puts the value of e in; none when e is one of its targets.
func targetsOf(info *types.Info, stmt ast.Node, e ast.Expr) []ast.Expr {
	var targets, values []ast.Expr
	switch n := stmt.(type) {
	case *ast.AssignStmt:
		targets, values = n.Lhs, n.Rhs
	case *ast.ValueSpec:
		for _, name := range n.Names {
			targets = append(targets, name)
		}
		values = n.Values
	case *ast.RangeStmt:
		if n.X != e {
			return nil
		}
		switch info.TypeOf(e).Underlying().(type) {
		case *types.Slice, *types.Array, *types.Pointer: // its keys are numbers
		default:
			targets = append(targets, n.Key)
		}
		return slices.DeleteFunc(append(targets, n.Value), func(e ast.Expr) bool { return e == nil })
	}
	i := slices.Index(values, e)
	switch {
	case i < 0:
		return nil
	case len(values) == len(targets):
		return targets[i : i+1]
	}
	return targets
}

// heldBy are the uses of the variable obj, which holds the text. A variable other code declares is not followed, and
// nor is a named result.
func (r *textReader) heldBy(obj types.Object, fields string) (textUse, []heldText) {
	if obj == nil || !r.declared[obj.Pos()] || r.results[obj.Pos()] {
		return losesText, nil
	}
	var next []heldText
	for _, id := range r.used[obj.Pos()] {
		next = append(next, heldText{id, fields})
	}
	return 0, next
}

// returned follows a text a function returns to the function's calls. A method may be called through an interface,
// and a function literal by any code it is handed to, so neither is followed.
func (r *textReader) returned(h heldText, stmt ast.Node) (textUse, []heldText) {
	for stmt != nil {
		if _, isLit := stmt.(*ast.FuncLit); isLit {
			return losesText, nil
		}
		fd, isDecl := stmt.(*ast.FuncDecl)
		if !isDecl {
			stmt = r.parents[stmt]
			continue
		}
		if fd.Recv != nil {
			return losesText, nil
		}
		var next []heldText
		for _, id := range r.used[fd.Name.Pos()] {
			call, isCall := r.parents[id].(*ast.CallExpr)
			if !isCall || call.Fun != ast.Expr(id) {
				return losesText, nil
			}
			next = append(next, heldText{call, h.fields})
		}
		return 0, next
	}
	return losesText, nil
}

// messages are the methods of package testing that print their arguments.
var messages = []string{"Error", "Errorf", "Fatal", "Fatalf", "Log", "Logf", "Skip", "Skipf"}

// lookedFor are the functions of packages strings and bytes whose argument 1 is text to look for, which no part of the
// result is.
var lookedFor = []string{"Cut", "CutLast", "CutPrefix", "CutSuffix", "Replace", "ReplaceAll", "Split", "SplitAfter",
	"SplitAfterN", "SplitAfterSeq", "SplitN", "SplitSeq", "Trim", "TrimLeft", "TrimPrefix", "TrimRight", "TrimSuffix"}

// comparers are the other functions whose result depends on how their arguments are written, and holds none of it. A
// command's arguments are read in the command's directory, which is the same for every package (commandUses).
var comparers = []string{"cmp.Compare", "errors.Is", "maps.Equal", "os/exec.Command", "os/exec.CommandContext",
	"path.IsAbs", "path.Match", "path/filepath.IsAbs", "path/filepath.Match", "reflect.DeepEqual", "slices.Compare",
	"slices.Contains", "slices.Equal", "slices.Index"}

// holders are the functions of no file whose result holds the text of their arguments.
var holders = []string{"bytes.NewReader", "fmt.Sprint", "fmt.Sprintf", "fmt.Sprintln", "path.Base", "path.Clean",
	"path.Dir", "path.Join", "path/filepath.Base", "path/filepath.Clean", "path/filepath.Dir", "path/filepath.FromSlash",
	"path/filepath.Join", "path/filepath.ToSlash", "strings.NewReader"}

// libraryUse is what a function of the standard library does with the text of its argument i, or reports that its
// result holds the text; neither for a function that is not known to do only that.
func libraryUse(info *types.Info, fn *types.Func, call *ast.CallExpr, i int) (how textUse, held bool) {
	if fn.Pkg() == nil {
		return 0, fn.FullName() == "(error).Error"
	}
	switch at := fn.Pkg().Path(); {
	case isPrinted(info, fn, call, i):
		return printsText, false
	case slices.Contains(comparers, fn.FullName()), isInFileSystem(fn):
		return comparesText, false
	case slices.Contains(holders, fn.FullName()):
		return 0, true
	case (at == "strings" || at == "bytes") && fn.Signature().Recv() == nil:
		return textFuncUse(fn, i)
	}
	return 0, false
}
