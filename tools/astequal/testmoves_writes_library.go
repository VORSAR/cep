package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"slices"
	"strings"
)

// What a function outside the module does with the memory it is given. It may write any of it, unless it is listed here
// as one that only reads, or writes behind one argument. One that only reads may still run the code it is given: a
// function, or a method of a value it prints, encodes or compares.

// What a function outside the module writes of the memory it is given, beside the index of the one argument whose.
const (
	onlyReceiver = -1
	nothing      = -2
	everything   = -3
)

// readingPackages are the packages whose functions write nothing of the memory they are given, but for those
// libraryWrites lists and the methods of a pointer, which may change what it points to.
var readingPackages = map[string]bool{"errors": true, "strings": true, "testing": true, "time": true, "unicode": true,
	"unicode/utf8": true}

// libraryWrites are the functions outside the module that write nothing of the memory they are given, or only the
// receiver's or the named argument's.
var libraryWrites = map[string]int{
	"(*bytes.Buffer).Len": nothing, "(*bytes.Buffer).String": nothing, "(*bytes.Buffer).Write": onlyReceiver,
	"(*encoding/json.Encoder).Encode": onlyReceiver, "(*go/types.Config).Check": 3,
	"(*os/exec.Cmd).Environ": nothing,
	"(*strings.Builder).Cap": nothing, "(*strings.Builder).Len": nothing, "(*strings.Builder).String": nothing,
	"(*strings.Reader).Len": nothing, "(*strings.Reader).Size": nothing, "(*strings.Replacer).Replace": nothing,
	"(*sync/atomic.Int32).Load": nothing, "(*sync/atomic.Int64).Load": nothing, "(*time.Location).String": nothing,
	"(encoding/binary.bigEndian).Uint16": nothing, "(encoding/binary.bigEndian).Uint32": nothing,
	"(encoding/binary.bigEndian).Uint64": nothing, "(encoding/binary.littleEndian).Uint16": nothing,
	"(encoding/binary.littleEndian).Uint32": nothing, "(encoding/binary.littleEndian).Uint64": nothing,
	"(time.Time).AppendBinary": 0, "(time.Time).AppendFormat": 0, "(time.Time).AppendText": 0,
	"bytes.Clone": nothing, "bytes.Contains": nothing, "bytes.Equal": nothing, "bytes.Fields": nothing,
	"bytes.HasPrefix": nothing, "bytes.NewReader": nothing, "bytes.ReplaceAll": nothing, "bytes.Split": nothing,
	"bytes.TrimSpace": nothing, "crypto/sha256.Sum256": nothing, "encoding/hex.EncodeToString": nothing,
	"encoding/json.Marshal": nothing, "encoding/json.Unmarshal": 1, "encoding/json/v2.Marshal": nothing,
	"encoding/json/v2.Unmarshal": 1, "errors.As": 1, "fmt.Errorf": nothing, "fmt.Fprint": 0, "fmt.Fprintf": 0,
	"fmt.Fprintln": 0,
	"fmt.Sprint":   nothing, "fmt.Sprintf": nothing, "fmt.Sprintln": nothing, "maps.Clone": nothing, "maps.Copy": 0,
	"maps.Equal": nothing, "maps.Keys": nothing, "maps.Values": nothing, "os.WriteFile": nothing,
	"reflect.DeepEqual": nothing, "reflect.TypeOf": nothing, "reflect.ValueOf": nothing,
	"slices.BinarySearch": nothing, "slices.Clone": nothing, "slices.Concat": nothing,
	"slices.Contains": nothing, "slices.ContainsFunc": nothing, "slices.Equal": nothing, "slices.EqualFunc": nothing,
	"slices.Index": nothing, "slices.IndexFunc": nothing, "slices.IsSorted": nothing, "slices.Max": nothing,
	"slices.Min": nothing, "slices.Sorted": nothing, "slices.Values": nothing, "unicode/utf8.AppendRune": 0,
	"unicode/utf8.EncodeRune": 0,
}

// calledMethods are the methods a listed function may call of a value it is given: those that give a value's text or
// its encoding, read one, or compare an error.
var calledMethods = []string{"AppendBinary", "AppendText", "As", "Error", "Format", "GoString", "Is", "IsZero",
	"MarshalBinary", "MarshalJSON", "MarshalJSONTo", "MarshalText", "String", "UnmarshalBinary", "UnmarshalJSON",
	"UnmarshalJSONFrom", "UnmarshalText", "Unwrap"}

// libraryWrite is what the function fn, declared outside the module, writes of the memory it is given.
func libraryWrite(fn *types.Func) int {
	if writes, listed := libraryWrites[fn.FullName()]; listed {
		return writes
	}
	recv := fn.Signature().Recv()
	if recv != nil && types.TypeString(recv.Type(), nil) == "reflect.Value" && !writesValue(fn.Name()) {
		return nothing
	}
	if readingPackages[fn.Pkg().Path()] && (recv == nil || !isPointer(recv.Type()) || isHandle(recv.Type())) {
		return nothing
	}
	return everything
}

// writesValue reports a method of reflect's Value that changes what it describes, or runs it.
func writesValue(name string) bool {
	return strings.HasPrefix(name, "Set") || slices.Contains([]string{"Call", "CallSlice", "Clear", "Close", "Grow",
		"Recv", "Send", "Seq", "Seq2", "TryRecv", "TrySend"}, name)
}

// handedOn are the stores a listed function makes: what an argument holds, put in what another refers to.
func handedOn(info *types.Info, x *ast.CallExpr) []memoryStore {
	fn := callee(info, x)
	switch {
	case fn == nil || len(x.Args) != 2:
	case fn.FullName() == "maps.Copy":
		return []memoryStore{{target: x.Args[0], value: x.Args[1], into: true}}
	case assertsError(fn):
		return []memoryStore{{target: x.Args[1], value: &ast.UnaryExpr{Op: token.AND, X: x.Args[0]}, into: true}}
	}
	return nil
}

// assertsError reports a function of package errors that gives an error as its own type.
func assertsError(fn *types.Func) bool {
	return fn != nil && (fn.FullName() == "errors.As" || fn.FullName() == "errors.AsType")
}

// handedValue is an argument of a call, value, which the function called may put in what another refers to: that of the
// variable to.
type handedValue struct {
	rc    *runCode
	to    types.Object
	value ast.Expr
}

// handedBy are the values the call x of a function outside the test files may hand on: what a production function
// stores (storedParams), and, for a library's that is not listed, anything an argument may come to refer to by its
// type; a listed one's stores are handedOn's. A call of a function's value may run any of those the code names so.
func (a *aliases) handedBy(rc *runCode, x *ast.CallExpr) []handedValue {
	fn, tv := callee(rc.info, x), rc.info.Types[ast.Unparen(x.Fun)]
	run := []*types.Func{fn}
	switch {
	case tv.IsType() || tv.IsBuiltin():
		return nil
	case fn == nil:
		run = a.values
	case isTestFileObject(a.r.c, fn):
		return nil
	}
	var handed []handedValue
	for _, fn := range run {
		for _, s := range a.storedParams(rc, x, fn) {
			value := givenTo(x, s.from)
			for _, to := range a.receiving(rc, x, fn, s.to) {
				if to != nil && value != nil {
					handed = append(handed, handedValue{rc, to, value})
				}
			}
		}
	}
	return handed
}

// receiving are the variables the call x may give fn as its parameter i: the one the argument starts from, and for the
// receiver of a method's value those it is taken of.
func (a *aliases) receiving(rc *runCode, x *ast.CallExpr, fn *types.Func, i int) []types.Object {
	if i >= 0 || callee(rc.info, x) != nil {
		if arg := givenTo(x, i); arg != nil {
			return []types.Object{rc.root(arg)}
		}
		return nil
	}
	var objs []types.Object
	for _, from := range a.code {
		for _, sel := range from.methodValues {
			if from.info.Uses[sel.Sel] == fn {
				objs = append(objs, from.root(sel.X))
			}
		}
	}
	return objs
}

// storedParams are the parameters whose memory the call x of fn may put behind others.
func (a *aliases) storedParams(rc *runCode, x *ast.CallExpr, fn *types.Func) []storedParam {
	if a.r.inModule(fn) {
		return a.r.storedParams(fn)
	}
	switch {
	case fn.FullName() == "maps.Copy":
		return []storedParam{{from: 1, to: 0}}
	case fn.Pkg() == nil || libraryWrite(fn) != everything:
		return nil
	}
	return keptArgs(rc.info, x)
}

// keptArgs are the arguments of the call x whose memory others may come to refer to, by their types alone (mayKeep).
func keptArgs(info *types.Info, x *ast.CallExpr) []storedParam {
	var stored []storedParam
	for to := -1; to < len(x.Args); to++ {
		for from := -1; from < len(x.Args); from++ {
			dest, value := givenTo(x, to), givenTo(x, from)
			if from != to && dest != nil && value != nil && mayKeep(info.TypeOf(dest), info.TypeOf(value)) {
				stored = append(stored, storedParam{from, to})
			}
		}
	}
	return stored
}

// givenTo is what the call x passes to the parameter i, or for -1 what it selects its function from; nil for neither.
func givenTo(x *ast.CallExpr, i int) ast.Expr {
	if i >= 0 && i < len(x.Args) {
		return x.Args[i]
	}
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && i == -1 {
		return sel.X
	}
	return nil
}

// mayKeep reports whether what a value of type to refers to may come to refer to the memory a value of type value does.
func mayKeep(to, value types.Type) bool {
	if to == nil || value == nil || isHandle(to) {
		return false
	}
	dest := reachOf(types.NewPointer(to)) // a method may take its receiver's address
	given := reachOf(value)
	return given.anything && (dest.anything || len(dest.regions) > 1) ||
		slices.ContainsFunc(given.regions, dest.holdsRegion)
}

// outsideValue is an expression of the test-file code whose value may be, hold or refer to one of the type of method, a
// method code outside the test files may call.
type outsideValue struct {
	rc     *runCode
	value  ast.Expr
	method *types.Func
}

// outsideValues gathers the code's outsideValue expressions. A value reaches code outside the test files in an
// interface, behind which its type is not known; but the test-file code made it, at an expression of its own type.
func (a *aliases) outsideValues() []outsideValue {
	methods := map[string][]*types.Func{} // a type → its methods
	for _, rc := range a.code {
		if method, isFunc := rc.obj.(*types.Func); isFunc && isCalledOutside(method) {
			of := varName(receiverTypeName(method))
			methods[of] = append(methods[of], method)
		}
	}
	if len(methods) == 0 {
		return nil
	}
	held := map[types.Type]typeNames{}
	var values []outsideValue
	for _, rc := range a.code {
		for e, t := range typedExprs(rc) {
			if held[t] == nil {
				held[t] = heldTypes(t)
			}
			for of := range held[t] {
				for _, method := range methods[of] {
					values = append(values, outsideValue{rc, e, method})
				}
			}
		}
	}
	return values
}

// typedExprs are rc's expressions, each with its type.
func typedExprs(rc *runCode) iter.Seq2[ast.Expr, types.Type] {
	return func(yield func(ast.Expr, types.Type) bool) {
		more := true
		ast.Inspect(rc.body, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok && more {
				if t := rc.info.TypeOf(e); t != nil {
					more = yield(e, t)
				}
			}
			return more
		})
	}
}

// isCalledOutside reports a method that code outside the test files may call: one an interface of another package may
// have, or of its own when that has production code.
func isCalledOutside(method *types.Func) bool {
	return receiverTypeName(method) != nil && (method.Exported() || !strings.HasSuffix(method.Pkg().Name(), "_test"))
}

// bindMethods passes what a call of a function outside the test files is given to the parameters of the test-file
// methods it may call: those of calledMethods for a library's, any for a production function.
func (a *aliases) bindMethods(rc *runCode, x *ast.CallExpr) {
	inModule := a.r.inModule(callee(rc.info, x))
	for _, to := range a.code {
		method, isFunc := to.obj.(*types.Func)
		if !isFunc || !isCalledOutside(method) || !inModule && !slices.Contains(calledMethods, method.Name()) {
			continue
		}
		for param := range method.Signature().Params().Variables() {
			for _, arg := range x.Args {
				if passesTo(rc.info.TypeOf(arg), param.Type()) {
					a.pass(rc, param, arg)
				}
			}
		}
	}
}

// runsGiven records what a call of fn writes by running the code it is given, when fn is a library's, or nil for a call
// of a value.
func (a *aliases) runsGiven(rc *runCode, x *ast.CallExpr, fn *types.Func) {
	if tv := rc.info.Types[ast.Unparen(x.Fun)]; tv.IsType() || tv.IsBuiltin() || fn != nil && a.r.inModule(fn) {
		return
	}
	for _, arg := range x.Args {
		a.valuesWrite(rc, x, arg)
		a.methodsWrite(rc, x, arg)
	}
}

// methodsWrite records what the production methods that the library call x may call of its argument arg write behind
// their receiver: those of the types the argument may hold, and of every type when it may hold an interface.
func (a *aliases) methodsWrite(rc *runCode, x *ast.CallExpr, arg ast.Expr) {
	vars := a.mentioned(rc, arg)
	if len(vars) == 0 {
		return
	}
	held := heldTypes(rc.info.TypeOf(arg))
	for _, name := range calledMethods {
		for _, m := range a.r.named[name] {
			if !isTestFileObject(a.r.c, m) && (held[anyType] || held[varName(receiverTypeName(m))]) {
				a.wrote("calls "+types.ExprString(x.Fun)+" on "+types.ExprString(arg)+", which may run "+m.FullName(),
					a.r.changed(vars, a.r.writesBehind(m, -1), false))
			}
		}
	}
}

// typeNames are named types, each as <package path>.<Name>, the same for the copies of a package its test variants
// make.
type typeNames map[string]bool

// anyType stands in typeNames for an interface, whose value may be of any type.
const anyType = "any"

// heldTypes are the named types a value of type t may be, hold or refer to.
func heldTypes(t types.Type) typeNames {
	held, seen := typeNames{}, map[types.Type]bool{}
	for queue := []types.Type{t}; len(queue) > 0; queue = queue[1:] {
		at := types.Unalias(queue[0])
		if seen[at] {
			continue
		}
		seen[at] = true
		if named, ok := at.(*types.Named); ok && named.Obj().Pkg() != nil {
			held[varName(named.Obj())] = true
		}
		switch u := at.Underlying().(type) {
		case *types.Interface:
			held[anyType] = true
		case *types.Struct:
			for f := range u.Fields() {
				queue = append(queue, f.Type())
			}
		case *types.Tuple:
			for v := range u.Variables() {
				queue = append(queue, v.Type())
			}
		default:
			queue = append(queue, elementTypes(at)...)
		}
	}
	return held
}

// valuesWrite records what a call of no function the code names may write of its argument arg: what the production and
// the library functions the code names as values write behind a parameter that takes it, and all of it when the
// function called is a production variable's.
func (a *aliases) valuesWrite(rc *runCode, x *ast.CallExpr, arg ast.Expr) {
	t := rc.info.TypeOf(arg)
	how := "calls " + types.ExprString(x.Fun) + " on " + types.ExprString(arg)
	if root := rc.root(x.Fun); callee(rc.info, x) == nil && isPackageVar(root) && !isTestFileObject(a.r.c, root) {
		reach := reachOf(t)
		a.wrote(how, a.r.changed(a.mentioned(rc, arg), reach.regions, reach.anything))
	}
	for _, fn := range a.values {
		for i := -1; i < fn.Signature().Params().Len(); i++ {
			if param := paramOf(fn, i); param != nil && passesTo(t, param.Type()) {
				regions, anything := a.r.givenRegions(fn, i, t)
				a.wrote(how+", which may run "+fn.FullName(), a.r.changed(a.mentioned(rc, arg), regions, anything))
			}
		}
	}
}
