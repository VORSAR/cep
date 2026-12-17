package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"path"
	"slices"
	"strings"
)

// A test runs in its package's directory, and what it starts does too. A move changes that directory, so moved code
// that asks for it, or opens a file by a name relative to it, reads something else in its destination, though every
// token of it is equal.

// openedArgs are the functions that open, make or change a path relative to the working directory, by full name, each
// with the indexes of the arguments that name one; none for all of them. go/parser.ParseFile opens none when it is
// given the source.
var openedArgs = map[string][]int{
	"os.Chmod": {0}, "os.Chown": {0}, "os.Chtimes": {0}, "os.CopyFS": {0}, "os.Create": {0}, "os.CreateTemp": {0},
	"os.Lchown": {0}, "os.Link": {0, 1}, "os.Lstat": {0}, "os.Mkdir": {0}, "os.MkdirAll": {0}, "os.MkdirTemp": {0},
	"os.Open": {0}, "os.OpenFile": {0}, "os.OpenInRoot": {0}, "os.OpenRoot": {0}, "os.ReadDir": {0}, "os.ReadFile": {0},
	"os.Readlink": {0}, "os.Remove": {0}, "os.RemoveAll": {0}, "os.Rename": {0, 1}, "os.Stat": {0}, "os.Symlink": {1},
	"os.Truncate": {0}, "os.WriteFile": {0},
	"io/ioutil.ReadDir": {0}, "io/ioutil.ReadFile": {0}, "io/ioutil.TempDir": {0}, "io/ioutil.TempFile": {0},
	"io/ioutil.WriteFile": {0}, lookPath: {0},
	"path/filepath.EvalSymlinks": {0}, "path/filepath.Glob": {0}, "path/filepath.Walk": {0},
	"path/filepath.WalkDir": {0}, "go/parser.ParseDir": {1}, "go/parser.ParseFile": {1}, "go/build.ImportDir": {0},
	"text/template.ParseFiles": nil, "text/template.ParseGlob": nil, "(*text/template.Template).ParseFiles": nil,
	"(*text/template.Template).ParseGlob": nil, "html/template.ParseFiles": nil, "html/template.ParseGlob": nil,
	"(*html/template.Template).ParseFiles": nil, "(*html/template.Template).ParseGlob": nil,
	"(*go/build.Context).ImportDir": {0}, "(*go/build.Context).MatchFile": {0}, "debug/buildinfo.ReadFile": {0},
	"debug/elf.Open": {0}, "debug/macho.Open": {0}, "debug/macho.OpenFat": {0}, "debug/pe.Open": {0},
	"debug/plan9obj.Open": {0}, "runtime/coverage.WriteCountersDir": {0}, "runtime/coverage.WriteMetaDir": {0},
	"archive/zip.OpenReader": {0}, "crypto/tls.LoadX509KeyPair": {0, 1}, "net/http.ServeFile": {2}, "plugin.Open": {0},
	"(*testing.T).Chdir": {0}, "(*testing.common).Chdir": {0}, "(testing.TB).Chdir": {0},
}

// lookPath finds a program: it opens its argument as a path when that holds a separator, and looks for any other name
// in the directories of the variable PATH.
const lookPath = "os/exec.LookPath"

// openedPath is what is known of a path the code opens: its value when the code gives it one.
type openedPath struct {
	value string
	known bool
}

// opened are the paths node opens relative to its working directory: the arguments of openedArgs. An empty constant
// names none: no file has that name, and what makes a temporary file takes it for the system's directory.
func opened(info *types.Info, node ast.Node) map[ast.Expr]openedPath {
	paths := map[ast.Expr]openedPath{}
	ast.Inspect(node, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			for _, arg := range openedBy(info, call) {
				if text, isConst := constantText(info, arg); !isConst || text != "" {
					value, known := textOf(info, node, arg)
					isName := calledFunc(info, call).FullName() == lookPath && !strings.Contains(value, "/")
					paths[arg] = openedPath{value, known && !isName}
				}
			}
		}
		return true
	})
	return paths
}

// openedBy are the arguments of the call that name a path it opens.
func openedBy(info *types.Info, call *ast.CallExpr) []ast.Expr {
	fn := calledFunc(info, call)
	if !opensPath(fn) || isParsedText(info, fn, call) {
		return nil
	}
	var args []ast.Expr
	for i, arg := range call.Args {
		if at := openedArgs[fn.FullName()]; at == nil || slices.Contains(at, i) {
			args = append(args, arg)
		}
	}
	return args
}

// opensPath reports a function of openedArgs.
func opensPath(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	_, opens := openedArgs[fn.FullName()]
	return opens
}

// isParsedText reports a call of go/parser.ParseFile that is given the source: its file name names no file.
func isParsedText(info *types.Info, fn *types.Func, call *ast.CallExpr) bool {
	return fn.Name() == "ParseFile" && len(call.Args) > 2 && !info.Types[call.Args[2]].IsNil()
}

// uncalled are the identifiers of node that name a function other than to call it.
func uncalled(info *types.Info, node ast.Node) []*ast.Ident {
	called := map[*ast.Ident]bool{}
	var ids []*ast.Ident
	ast.Inspect(node, func(n ast.Node) bool { // a call is visited before the names it holds
		switch n := n.(type) {
		case *ast.CallExpr:
			switch fun := calledExpr(ast.Unparen(n.Fun)).(type) {
			case *ast.SelectorExpr:
				called[fun.Sel] = true
			case *ast.Ident:
				called[fun] = true
			}
		case *ast.Ident:
			if _, isFunc := info.Uses[n].(*types.Func); isFunc && !called[n] {
				ids = append(ids, n)
			}
		}
		return true
	})
	return ids
}

// constantText is the value of an expression that is a constant string.
func constantText(info *types.Info, e ast.Expr) (string, bool) {
	v := info.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(v), true
}

// textOf is the one text the string e has however the declaration node runs: a constant, two texts joined, what
// packages path and path/filepath make of them, or a local that is given nothing else; known is false for any other.
func textOf(info *types.Info, node ast.Node, e ast.Expr) (text string, known bool) {
	if text, isConst := constantText(info, e); isConst {
		return text, true
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit: // givenValues' own, for a local declared with no value
		return "", true
	case *ast.BinaryExpr:
		left, okLeft := textOf(info, node, x.X)
		right, okRight := textOf(info, node, x.Y)
		return left + right, okLeft && okRight
	case *ast.CallExpr:
		return pathTextOf(info, node, x)
	case *ast.Ident:
		values, all := givenValues(info, node, info.ObjectOf(x))
		if all && len(values) == 1 && values[0].End() <= x.Pos() {
			return textOf(info, node, values[0])
		}
	}
	return "", false
}

// pathTextOf is textOf a call of package path's or path/filepath's Clean, Dir, Base or Join, or of a conversion.
func pathTextOf(info *types.Info, node ast.Node, call *ast.CallExpr) (text string, known bool) {
	var texts []string
	for _, arg := range call.Args {
		text, ok := textOf(info, node, arg)
		if !ok {
			return "", false
		}
		texts = append(texts, text)
	}
	if info.Types[ast.Unparen(call.Fun)].IsType() {
		return strings.Join(texts, ""), true
	}
	fn := calledFunc(info, call)
	if fn == nil || fn.Pkg() == nil {
		return "", false
	}
	switch fn.FullName() {
	case "path.Clean", "path/filepath.Clean":
		return path.Clean(texts[0]), true
	case "path.Dir", "path/filepath.Dir":
		return path.Dir(texts[0]), true
	case "path.Base", "path/filepath.Base":
		return path.Base(texts[0]), true
	case "path.Join", "path/filepath.Join":
		return path.Join(texts...), true
	}
	return "", false
}

// directoryFuncs are the functions whose result depends on the directory a test runs in, by package path and name.
// What os.Environ lists holds the variable PWD.
var directoryFuncs = map[[2]string]bool{
	{"os", "Getwd"}: true, {"os", "Chdir"}: true, {"os", "DirFS"}: true, {"path/filepath", "Abs"}: true,
	{"os", "Environ"}: true, {"syscall", "Environ"}: true, {"syscall", "Getwd"}: true,
	{"runtime", "Caller"}: true, {"runtime", "Callers"}: true, {"os", "StartProcess"}: true,
}

// directoryUses say how the declaration node asks for the directory it runs in, each with its place: it calls one of
// directoryFuncs or uses it as a value, makes a command that may have no directory of its own (commandUses), or names
// the variable PWD, or a variable by a name that is no constant (unnamedVariable), or lists a directory that may be
// its own (unsureListing).
func directoryUses(c *typeCheckedSide, info *types.Info, node ast.Node) []string {
	passed, given, commands := uncalled(info, node), givenDirectory(info, node), commandUses(info, node)
	var uses []string
	ast.Inspect(node, func(n ast.Node) bool {
		how := ""
		if n != nil {
			how = commands[n]
		}
		switch x := n.(type) {
		case *ast.Ident:
			how = cmp.Or(how, directoryFunc(info, x, passed, given))
		case *ast.CallExpr:
			how = cmp.Or(how, unnamedVariable(info, x), unsureListing(info, node, x))
		}
		if e, ok := n.(ast.Expr); ok {
			if text, isConst := constantText(info, e); isConst && namesPWD(text) {
				how = "reads the variable PWD"
			} else if isConst && strings.HasPrefix(text, "/proc/") {
				how = "reads a process's own files"
			}
		}
		if how != "" {
			uses = append(uses, fmt.Sprintf("%s (%s)", how, positionOf(c, n.Pos())))
		}
		return true
	})
	return slices.Compact(uses)
}

// listings are the functions of openedArgs that list a directory, the one they run in for the path ".".
var listings = map[string]bool{"os.OpenRoot": true, "os.ReadDir": true, "path/filepath.Glob": true,
	"path/filepath.Walk": true, "path/filepath.WalkDir": true, "go/parser.ParseDir": true, "go/build.ImportDir": true}

// unsureListing is how a call lists a directory that may be the one it runs in, which Clean and Dir make of an empty
// name; "" for any other call.
func unsureListing(info *types.Info, node ast.Node, call *ast.CallExpr) string {
	fn := calledFunc(info, call)
	if fn == nil || !listings[fn.FullName()] {
		return ""
	}
	for _, arg := range openedBy(info, call) {
		if _, known := textOf(info, node, arg); !known && mayBeDot(info, node, arg) {
			return "calls " + fn.FullName() + " on a path that may be its own directory"
		}
	}
	return ""
}

// mayBeDot reports a path made, in the expression or in a local it names, with Clean or Dir of a name that may be
// empty.
func mayBeDot(info *types.Info, node ast.Node, e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			fn := calledFunc(info, x)
			found = found || fn != nil && dotMakers[fn.FullName()] && !isRealDirectory(info, node, x.Args[0])
		case *ast.Ident:
			values, _ := givenValues(info, node, info.ObjectOf(x))
			found = found || slices.ContainsFunc(values, func(v ast.Expr) bool {
				return v.End() <= x.Pos() && mayBeDot(info, node, v)
			})
		}
		return !found
	})
	return found
}

// dotMakers are the functions that give "." for an empty name.
var dotMakers = map[string]bool{"path.Clean": true, "path.Dir": true, "path/filepath.Clean": true,
	"path/filepath.Dir": true}

// directoryFunc is how id uses a function of directoryFuncs, or one that makes a command, unless it is called for a
// command of given: "calls <package>.<Name>", or "uses …" for a name of passed; "" for any other name.
func directoryFunc(info *types.Info, id *ast.Ident, passed []*ast.Ident, given map[*ast.Ident]bool) string {
	fn, ok := info.Uses[id].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Signature().Recv() != nil || given[id] {
		return ""
	}
	isPassed := slices.Contains(passed, id)
	if !readsDirectory(fn) && !(isPassed && variableReaders[fn.FullName()]) {
		return ""
	}
	how := "calls "
	if isPassed {
		how = "uses "
	}
	return how + fn.Pkg().Name() + "." + fn.Name()
}

// readsDirectory reports a function of directoryFuncs, one that makes a command, or a system call given a path.
func readsDirectory(fn *types.Func) bool {
	return directoryFuncs[[2]string{fn.Pkg().Path(), fn.Name()}] || isPathSyscall(fn) ||
		fn.FullName() == "os/exec.Command" || fn.FullName() == "os/exec.CommandContext"
}

// isPathSyscall reports a function of package syscall that is given text, which names a path, but for a variable's.
func isPathSyscall(fn *types.Func) bool {
	if fn.Pkg().Path() != "syscall" || strings.HasSuffix(fn.Name(), "env") {
		return false
	}
	for param := range fn.Signature().Params().Variables() {
		if b, ok := param.Type().Underlying().(*types.Basic); ok && b.Kind() == types.String {
			return true
		}
	}
	return false
}

// variableReaders are the functions that read the environment variable their argument names, or those its text does.
var variableReaders = map[string]bool{"os.Getenv": true, "os.LookupEnv": true, "os.ExpandEnv": true,
	"syscall.Getenv": true}

// unnamedVariable is how a call reads an environment variable by a name that is no constant, which may be PWD; "" for
// any other call.
func unnamedVariable(info *types.Info, call *ast.CallExpr) string {
	fn := calledFunc(info, call)
	if fn == nil || !variableReaders[fn.FullName()] {
		return ""
	}
	if _, isConst := constantText(info, call.Args[0]); isConst {
		return ""
	}
	return "calls " + fn.FullName() + " with a name that is no constant"
}

// namesPWD reports the name of the environment variable that holds the working directory, or text a shell or
// os.ExpandEnv reads it from.
func namesPWD(text string) bool {
	return text == "PWD" || strings.Contains(text, "$PWD") || strings.Contains(text, "${PWD}")
}
