package main

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
)

// settled are the functions of libraries that give no relative path, or one that starts with a path they opened, which
// is judged where they are called.
var settled = []string{"(*os.File).Name", "(*os.Root).Name", "(*testing.common).ArtifactDir",
	"(*testing.common).TempDir", "(testing.TB).ArtifactDir", "(testing.TB).TempDir", "io/ioutil.TempDir",
	"os.Executable", "os.Getwd", "os.MkdirTemp", "os.TempDir", "os.UserCacheDir", "os.UserConfigDir", "os.UserHomeDir",
	"os/exec.LookPath", "path/filepath.Abs", "path/filepath.EvalSymlinks", "path/filepath.Glob", "runtime.GOROOT",
	"syscall.Getwd"}

// startKeepers are the functions of libraries whose result starts, or whose results each start, as their first argument
// does.
var startKeepers = []string{"bytes.Clone", "fmt.Sprint", "fmt.Sprintln", "maps.Values", "path.Clean", "path.Dir",
	"path.Join", "path/filepath.Clean", "path/filepath.Dir", "path/filepath.FromSlash", "path/filepath.Join",
	"path/filepath.ToSlash", "slices.Clone", "slices.Collect", "slices.Compact", "slices.Sorted", "slices.Values",
	"strings.Clone", "strings.Join", "strings.Repeat", "strings.Replace", "strings.ReplaceAll", "strings.ToLower",
	"strings.ToUpper", "strings.TrimRight", "strings.TrimSpace", "strings.TrimSuffix"}

// firstKeepers are those whose first result alone starts so.
var firstKeepers = []string{"path.Split", "path/filepath.Split", "strings.Cut", "strings.CutSuffix"}

// librarySources are the sources of what the library function fn gives the call.
func (r *placeReader) librarySources(s textSource, call *ast.CallExpr, fn *types.Func) (next []textSource, known bool) {
	name := fn.FullName()
	switch {
	case slices.Contains(settled, name):
		return nil, true
	case len(call.Args) == 0:
		return nil, false
	case slices.Contains(startKeepers, name), slices.Contains(firstKeepers, name) && s.result == 0:
		s.joined = s.joined || strings.HasPrefix(name, "path") // an empty path is cleaned to a dot
		s.first = s.first || name == "strings.Join" || call.Ellipsis.IsValid()
		return s.as(call.Args[0]), true
	}
	return r.madeSources(s, call, name)
}

// madeSources is librarySources for the functions that make a text of more than their first argument.
func (r *placeReader) madeSources(s textSource, call *ast.CallExpr, name string) (next []textSource, known bool) {
	switch name {
	case "maps.Keys":
		s.keys = true
		return s.as(call.Args[0]), true
	case "cmp.Or":
		return r.firstOf(s, call.Args), true
	case "fmt.Sprintf":
		return formatSources(s, call)
	case "runtime.Caller": // the code that calls it is in one file, and its caller is in the test's
		return nil, isZero(s.code.info, call.Args[0])
	}
	if variableReaders[name] {
		return r.environmentSources(s, call)
	}
	return nil, false
}

// formatSources are the sources of the start of the text a call of fmt.Sprintf makes: its format's own, or the text
// that the format starts with.
func formatSources(s textSource, call *ast.CallExpr) (next []textSource, known bool) {
	s.joined = true
	format, isConst := constantText(s.code.info, call.Args[0])
	if !isConst || !strings.HasPrefix(format, "%") {
		return s.as(call.Args[0]), true
	}
	isText := strings.HasPrefix(format, "%s") || strings.HasPrefix(format, "%v")
	if !isText || len(call.Args) < 2 {
		return nil, false
	}
	return s.as(call.Args[1]), true
}

// environmentSources are what the code read sets the variable of the environment that the call reads to; known is false
// when it sets it nowhere.
func (r *placeReader) environmentSources(s textSource, call *ast.CallExpr) (next []textSource, known bool) {
	name, _ := constantText(s.code.info, call.Args[0])
	for _, set := range r.gives.env[name] {
		set.joined, set.given = s.joined, s.given
		next = append(next, set)
	}
	return next, len(next) > 0
}

// isTextType reports a type of text.
func isTextType(t types.Type) bool {
	b, isBasic := t.Underlying().(*types.Basic)
	return isBasic && b.Info()&types.IsString != 0
}

// holdsText reports a type whose value may hold text: no number and no boolean.
func holdsText(t types.Type) bool {
	b, isBasic := t.Underlying().(*types.Basic)
	return !isBasic || b.Info()&types.IsString != 0
}

// isListOfTexts reports a list whose elements may hold text each, as no list of bytes does.
func isListOfTexts(t types.Type) bool {
	list, isList := t.Underlying().(interface{ Elem() types.Type })
	return isList && holdsText(list.Elem())
}

// namedVar is the variable or field e names; nil for another expression.
func namedVar(info *types.Info, e ast.Expr) types.Object {
	if id := typeIdent(e); id != nil {
		if v, isVar := info.ObjectOf(id).(*types.Var); isVar {
			return v
		}
	}
	return nil
}
