package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"unicode"
)

// A library stores text in memory it is given the address of, as a decoder of JSON does, and calls the methods of a
// value it is given as an interface. What it gives them is in no code this check reads, so a path that starts with it
// is not known, unless it is what a command printed.

// libraryCall records what the call of the library's function fn may give.
func (g givesReader) libraryCall(call *ast.CallExpr, fn *types.Func) {
	if isInterfaceMethod(fn) {
		g.params(fn, call)
	}
	if name, isConst := g.environment(call, fn); isConst {
		g.gives.env[name] = append(g.gives.env[name], g.value(call.Args[1], call).textSource)
	}
	fills := mayFill(fn, len(call.Args) > 1 || fn.Signature().Recv() != nil)
	for i, arg := range call.Args {
		param := paramOf(fn, i)
		if param == nil {
			continue
		}
		its, isInterface := param.Type().Underlying().(*types.Interface)
		if !isInterface || its.NumMethods() == 0 {
			if fills {
				g.fill(call, arg)
			}
			continue
		}
		for method := range its.Methods() {
			g.giveAnything(method)
		}
	}
}

// environment is the name of the variable of the environment that the call of fn sets, when it is a constant.
func (g givesReader) environment(call *ast.CallExpr, fn *types.Func) (name string, isConst bool) {
	if fn.Name() != "Setenv" || len(call.Args) != 2 {
		return "", false
	}
	return constantText(g.rc.info, call.Args[0])
}

// giveAnything records that other code than that read may call the interface's method, and so each method of the module
// it may run.
func (g givesReader) giveAnything(method *types.Func) {
	for _, m := range g.run.mayRun(method) {
		for param := range m.(*types.Func).Signature().Params().Variables() {
			g.gives.anything[param.Pos()] = true
		}
	}
}

// mayFill reports a library's function that may store what it reads in the memory it is given: none that prints it or
// writes it out, nor one of the standard library that is given nothing to read.
func mayFill(fn *types.Func, reads bool) bool {
	if fn.Pkg() == nil || strings.HasPrefix(fn.Name(), "Marshal") || strings.HasPrefix(fn.Name(), "Encode") {
		return false
	}
	domain, _, _ := strings.Cut(fn.Pkg().Path(), "/")
	switch fn.Pkg().Path() {
	case "fmt", "log":
		return strings.Contains(fn.Name(), "can")
	case "context", "errors", "log/slog", "maps", "slices", "sort", "sync", "sync/atomic", "testing":
		return false
	case "reflect":
		return fn.Name() == "ValueOf"
	}
	return reads || strings.Contains(domain, ".")
}

// fill records the variable whose address the argument of the library's call is, and every field of text of the struct
// it points to, as given what the library reads: its other arguments. An argument that is an interface may be the
// address of any value given to it (fillInterfaces).
func (g givesReader) fill(call *ast.CallExpr, arg ast.Expr) {
	var data []textSource
	for _, other := range otherArgs(placedCall{g.rc, call}, arg) {
		data = append(data, g.value(other, call).textSource)
	}
	filled := filledArg{g.value(arg, call).textSource, data}
	g.fillFrom(filled.arg, data)
	if types.IsInterface(g.rc.info.TypeOf(arg)) {
		g.fills = append(g.fills, filled)
	}
}

// filledArg is what a library fills with data.
type filledArg struct {
	arg  textSource
	data []textSource
}

// fillFrom is fill for the value s.
func (r *placeReader) fillFrom(s textSource, data []textSource) {
	if address, ok := ast.Unparen(s.expr).(*ast.UnaryExpr); ok && address.Op == token.AND {
		if obj := namedVar(s.code.info, address.X); obj != nil {
			r.gives.fill(obj, data)
		}
	}
	if p, isPointer := s.code.info.TypeOf(s.expr).Underlying().(*types.Pointer); isPointer {
		r.fillFields(p.Elem(), data, map[types.Type]bool{})
	}
}

// fillInterfaces is fill for each value that an interface given to a library may be.
func (r *placeReader) fillInterfaces() {
	for _, f := range r.fills {
		seen := map[startKey]bool{}
		for queue := []textSource{f.arg}; len(queue) > 0; queue = queue[1:] {
			s := queue[0]
			if s.expr == nil || seen[emptyKey(s)] {
				continue
			}
			seen[emptyKey(s)] = true
			r.fillFrom(s, f.data)
			if types.IsInterface(s.code.info.TypeOf(s.expr)) {
				next, _ := r.sources(s)
				queue = append(queue, next...)
			}
		}
	}
}

// fill records that a library stores in obj what it reads in the data.
func (g *givesIndex) fill(obj types.Object, data []textSource) {
	g.anything[obj.Pos()] = g.anything[obj.Pos()] || len(data) == 0
	g.data[obj.Pos()] = append(g.data[obj.Pos()], data...)
}

// fillFields is fill for the fields of text of t, of the types it is made of too, and of each type a type parameter
// stands for. A library's own types hold no field of the module's.
func (r *placeReader) fillFields(t types.Type, data []textSource, seen map[types.Type]bool) {
	if named, isNamed := types.Unalias(t).(*types.Named); seen[t] || isNamed && !r.run.inModule(named.Obj()) {
		return
	}
	seen[t] = true
	if param, isParam := types.Unalias(t).(*types.TypeParam); isParam {
		for _, arg := range r.typesGiven(param) {
			r.fillFields(arg, data, seen)
		}
		return
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for field := range u.Fields() {
			r.gives.fill(field, data)
			r.fillFields(field.Type(), data, seen)
		}
	case interface{ Elem() types.Type }:
		r.fillFields(u.Elem(), data, seen)
	}
}

// typesGiven are the types that the calls of the code read give the type parameter param of a function.
func (r *placeReader) typesGiven(param *types.TypeParam) []types.Type {
	var given []types.Type
	for _, rc := range r.code {
		ast.Inspect(rc.body, func(n ast.Node) bool {
			call, isCall := n.(*ast.CallExpr)
			if !isCall {
				return true
			}
			fn := callee(rc.info, call)
			called, isFunc := rc.info.TypeOf(call.Fun).(*types.Signature)
			if fn != nil && isFunc && fn.Origin().Signature().TypeParams().Len() > 0 {
				general := fn.Origin().Signature()
				given = append(given, typesFor(param, general.Params(), called.Params())...)
				given = append(given, typesFor(param, general.Results(), called.Results())...)
			}
			return true
		})
	}
	return given
}

// typesFor are the types of the variables called at the places where those of general have the type param, or a pointer
// to it or a list of it.
func typesFor(param *types.TypeParam, general, called *types.Tuple) []types.Type {
	var given []types.Type
	for i := range min(general.Len(), called.Len()) {
		if t := typeFor(param, general.At(i).Type(), called.At(i).Type()); t != nil {
			given = append(given, t)
		}
	}
	return given
}

// typeFor is the part of the type called at the place of param in the type general; nil for none.
func typeFor(param *types.TypeParam, general, called types.Type) types.Type {
	if tp, isParam := types.Unalias(general).(*types.TypeParam); isParam {
		if tp.Obj().Pos() == param.Obj().Pos() {
			return called
		}
		return nil
	}
	from, isFrom := general.Underlying().(interface{ Elem() types.Type })
	to, isTo := called.Underlying().(interface{ Elem() types.Type })
	if !isFrom || !isTo {
		return nil
	}
	return typeFor(param, from.Elem(), to.Elem())
}

// arePrinted reports data that commands print, each of which has a directory of its own (asksDirectory refuses any
// other). What a go list run in a tree prints names the tree's files, whatever package runs it.
func (r *placeReader) arePrinted(data []textSource) bool {
	seen, found := map[startKey]bool{}, false
	for queue := slices.Clone(data); len(queue) > 0; queue = queue[1:] {
		s := queue[0]
		if s.expr == nil || seen[emptyKey(s)] {
			continue
		}
		seen[emptyKey(s)] = true
		if r.isPrinted(s) {
			found = true
			continue
		}
		next, known := r.dataSources(s)
		if !known {
			return false
		}
		queue = append(queue, next...)
	}
	return found
}

// dataSources are what the data s is made of: a constant that may name a file is no command's, and nor is what a file
// holds.
func (r *placeReader) dataSources(s textSource) (next []textSource, known bool) {
	if text, isConst := constantText(s.code.info, s.expr); isConst {
		return nil, !strings.ContainsFunc(text, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) })
	}
	next, known = r.sources(s)
	if call, isCall := ast.Unparen(s.expr).(*ast.CallExpr); !known && isCall && len(openedBy(s.code.info, call)) == 0 {
		next = append(next, givenTexts(s)...)
		known = len(next) > 0
	}
	return next, known
}

// isPrinted reports the output of a command: what a call gives, or the variable a command's Stdout is.
func (r *placeReader) isPrinted(s textSource) bool {
	if call, isCall := ast.Unparen(s.expr).(*ast.CallExpr); isCall {
		name := fullName(callee(s.code.info, call))
		return name == "(*os/exec.Cmd).Output" || name == "(*os/exec.Cmd).CombinedOutput"
	}
	obj := namedVar(s.code.info, s.expr)
	isOutput := func(at token.Pos) bool { return r.gives.outputs[at] }
	return obj != nil && slices.ContainsFunc(r.gives.referring(obj), isOutput)
}

// isCmdStdout reports the field Stdout of an os/exec.Cmd.
func isCmdStdout(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && v.IsField() && v.Name() == "Stdout" && v.Pkg() != nil && v.Pkg().Path() == "os/exec"
}
