package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing/fstest"
)

// A Go file's name alone decides whether go compiles it, for which platforms, and whether it holds tests. A commit that
// changes that stops the file's tests, or starts them, though every token of it stays.

// fileBuild is what a Go file's name tells go: the words for it, one text for every name go treats alike.
type fileBuild string

// fileBuildOf reads the base name of file.
func fileBuildOf(file string) fileBuild {
	name := path.Base(file)
	if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
		return "a file no package holds"
	}
	kind := "a file of the package"
	if strings.HasSuffix(name, "_test.go") {
		kind = "a test file"
	}
	if platforms := platformsOf(name); len(platforms) > 0 {
		kind += " for " + strings.Join(platforms, " ")
	}
	return fileBuild(kind)
}

// platformsOf are the GOOS and GOARCH names in the base name of a Go file that limit it to a platform, sorted; none for
// a name go leaves out. They are go/build's own reading: it lists them among the tags that decide whether a file is
// built, and the file it is given here has no other.
func platformsOf(name string) []string {
	const source = "package p\n"
	dir := fstest.MapFS{name: {Data: []byte(source)}}
	ctx := build.Context{
		IsDir: func(string) bool { return true },
		ReadDir: func(string) ([]fs.FileInfo, error) {
			info, err := dir.Stat(name)
			return []fs.FileInfo{info}, err
		},
		OpenFile: func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(source)), nil },
	}
	// The error says that this context, which is for no platform, builds no file of the directory: the tags are listed.
	pkg, _ := ctx.ImportDir("/p", 0)
	return pkg.AllTags
}

// isGOOS reports whether go reads the platform tag as an operating system: one that counts before an architecture.
func isGOOS(tag string) bool { return len(platformsOf("f_"+tag+"_amd64.go")) == 2 }

// fileBuildRefusal refuses a declaration or a file that goes from the Go file from to the Go file to when go builds the
// two differently; "" when it builds them alike.
func fileBuildRefusal(from, to string) string {
	b, a := fileBuildOf(from), fileBuildOf(to)
	if b == a {
		return ""
	}
	return fmt.Sprintf("go reads %s as %s and %s as %s", from, b, to, a)
}

// splitNamesRefusal refuses a file of a reshapes entry whose name has a second dot: go reads a name up to its first
// dot, so a_darwin.x_test.go is darwin's. The compare sees that only where the file is built; this refusal is one text
// on every platform.
func splitNamesRefusal(reshapes []testReshape) string {
	for i, r := range reshapes {
		for _, f := range r.to {
			if stem, isTest := strings.CutSuffix(f, "_test.go"); isTest && strings.LastIndex(stem, ".") > 0 {
				return fmt.Sprintf("reshapes[%d]: %s has a second dot, and go reads a name up to its first", i,
					path.Join(r.dir, f))
			}
		}
	}
	return ""
}

// moveBuildRefusals refuse each declaration of move i that lands, at the after side ac, in a file go builds differently
// from the one it leaves, by the files' names or by a // +build line of either, and each that lands in none: the name
// is there, but a library's type gives it (unfoundRefusals). A //go:build line is buildDiffer's. ac holds the files of
// this platform alone, so a declaration it lacks is looked for in the other files of the destination in after.
func moveBuildRefusals(bc, ac *typeCheckedSide, after side, i int, mv testMove) []string {
	var refused []string
	for _, p := range resolvedMovePairs(bc, ac, i, mv) {
		if p.before == nil {
			continue
		}
		from := bc.fset.Position(p.before.Pos()).Filename
		landed := map[string]*ast.File{}
		switch {
		case p.after == nil:
			landed = unbuiltFilesDeclaring(ac, after, mv.to, mustTestObject(cmp.Or(p.afterPath, p.path)))
		case declNodeOf(ac, p.after) == nil:
			refused = append(refused, unfoundRefusals(bc, ac, p)...)
		default:
			to := ac.fset.Position(p.after.Pos()).Filename
			landed[to] = ac.files[to]
		}
		for _, to := range slices.Sorted(maps.Keys(landed)) {
			msg := cmp.Or(fileBuildRefusal(from, to), plusBuildRefusal(from, bc.files[from]),
				plusBuildRefusal(to, landed[to]))
			if msg == "" && p.after == nil {
				msg = fmt.Sprintf("%s declares %s after the move, and go does not build that file here: %s", to, p.path,
					unbuiltReason(to, after.files[to]))
			}
			if msg != "" {
				refused = append(refused, p.at+" "+msg)
			}
		}
	}
	return refused
}

// unbuiltFilesDeclaring are the Go files of dir at the side s that declare o and that this platform does not build, so
// that c lacks them.
func unbuiltFilesDeclaring(c *typeCheckedSide, s side, dir string, o testObject) map[string]*ast.File {
	files := map[string]*ast.File{}
	for name, body := range s.files {
		if path.Dir(name) != dir || !strings.HasSuffix(name, ".go") || c.files[name] != nil {
			continue
		}
		if f, fset, err := parse(name, body); err == nil && declares(f, fset, o) {
			files[name] = f
		}
	}
	return files
}

// declares reports whether the file f declares the name of o at its top level, or its method when o has one.
func declares(f *ast.File, fset *token.FileSet, o testObject) bool {
	if o.member != "" {
		return slices.ContainsFunc(methodsOf(f, fset), func(m testMethod) bool {
			return m.typ == o.name && m.name == o.member
		})
	}
	return slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
		if fn, isFunc := d.(*ast.FuncDecl); isFunc && fn.Recv != nil {
			return false
		}
		return slices.ContainsFunc(declaredNames(d), func(id *ast.Ident) bool { return id.Name == o.name })
	})
}

// plusBuildRefusal refuses a file with a // +build line, which go obeys in a file without a //go:build one; "" for any
// other.
func plusBuildRefusal(name string, file *ast.File) string {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if constraint.IsPlusBuild(comment.Text) {
				return name + " has a // +build line, which the proof does not compare; write it as //go:build"
			}
		}
	}
	return ""
}
