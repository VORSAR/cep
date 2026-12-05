package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// runPattern is a constant string a test passes to go test's -run flag: "-test.run=<re>" or "-run=<re>", or the
// element right after a constant "-test.run" or "-run" in one argument list or composite literal.
type runPattern struct {
	pattern string     // <re>
	value   string     // the constant string holding it
	expr    ast.Expr   // the constant expression
	sources []ast.Node // the syntax its value is spelled in: expr and the declarations of the constants it names
	file    string
	line    int
}

// spells reports whether the located literal l is part of the syntax the pattern's value is spelled in, at the side
// c: in its expression or in the declaration of a named constant it uses, in any file.
func (p runPattern) spells(c *typeCheckedSide, l goLiteral) bool {
	return slices.ContainsFunc(p.sources, func(n ast.Node) bool {
		return c.fset.Position(n.Pos()).Filename == l.edit.file && n.Pos() <= l.lit.Pos() && l.lit.End() <= n.End()
	})
}

// runPatterns lists the run patterns of every file of the side c, in file and source order: a constant string (a +
// chain of constants included, t.Name() not) that is an argument of a call or an element of a composite literal.
func runPatterns(c *typeCheckedSide) []runPattern {
	var found []runPattern
	for _, name := range slices.Sorted(maps.Keys(c.files)) {
		info := c.typeInfoOfFile(name)
		if info == nil {
			continue
		}
		ast.Inspect(c.files[name], func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				found = append(found, c.patternsIn(name, info, x.Args)...)
			case *ast.CompositeLit:
				var values []ast.Expr
				for _, e := range x.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						e = kv.Value
					}
					values = append(values, e)
				}
				found = append(found, c.patternsIn(name, info, values)...)
			}
			return true
		})
	}
	return found
}

// patternsIn are the run patterns of one argument list or literal's elements.
func (c *typeCheckedSide) patternsIn(name string, info *types.Info, elems []ast.Expr) []runPattern {
	var found []runPattern
	for i, e := range elems {
		s, ok := constantString(info, e)
		if !ok {
			continue
		}
		pattern, isPattern := strings.CutPrefix(s, "-test.run=")
		if !isPattern {
			pattern, isPattern = strings.CutPrefix(s, "-run=")
		}
		if (s == "-test.run" || s == "-run") && i+1 < len(elems) {
			if next, isConstant := constantString(info, elems[i+1]); isConstant {
				pattern, isPattern, s, e = next, true, next, elems[i+1]
			}
		}
		if isPattern {
			found = append(found, runPattern{pattern: pattern, value: s, expr: e, sources: c.constantSources(e),
				file: name, line: c.fset.Position(e.Pos()).Line})
		}
	}
	return found
}

// constantSources are the syntax a constant expression's value is spelled in: e itself and, for each named constant it
// uses, the value its declaration gives it, followed through constants declared from constants.
func (c *typeCheckedSide) constantSources(e ast.Expr) []ast.Node {
	sources := []ast.Node{e}
	seen := map[types.Object]bool{}
	for i := 0; i < len(sources); i++ {
		info := c.typeInfoOfFile(c.fset.Position(sources[i].Pos()).Filename)
		if info == nil {
			continue
		}
		ast.Inspect(sources[i], func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if k, isConst := info.Uses[id].(*types.Const); isConst && !seen[k] {
					seen[k] = true
					sources = append(sources, c.constantDeclaration(k)...)
				}
			}
			return true
		})
	}
	return sources
}

// constantDeclaration is the syntax that gives the named constant k its value, its part of its const declaration
// (declParts, implicit repetition included); none for a constant declared outside the side's parsed files.
func (c *typeCheckedSide) constantDeclaration(k *types.Const) []ast.Node {
	f := c.files[c.fset.Position(k.Pos()).Filename]
	if f == nil {
		return nil
	}
	var nodes []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if d, ok := n.(*ast.GenDecl); ok && d.Tok == token.CONST {
			for _, part := range declParts(d) {
				if part.name.Pos() == k.Pos() {
					nodes = part.nodes
				}
			}
			return false
		}
		return nodes == nil
	})
	return nodes
}

// firstRunElement is the part of a -run pattern that selects top-level tests, split as go test's testing package
// splits it: each alternative (a | outside brackets and parentheses) up to its first / outside them, several
// alternatives joined into one alternation.
func firstRunElement(re string) string {
	var alts []string
	var depth runSplitDepth
	start, cut := 0, -1
	for i := 0; i < len(re); i++ {
		switch c := re[i]; {
		case c == '\\':
			i++
		case depth.nests(c):
		case c == '/' && depth.topLevel() && cut < 0:
			cut = i
		case c == '|' && depth.topLevel():
			alts = append(alts, re[start:cmpCut(cut, i)])
			start, cut = i+1, -1
		}
	}
	alts = append(alts, re[start:cmpCut(cut, len(re))])
	if len(alts) == 1 {
		return alts[0]
	}
	return "(?:" + strings.Join(alts, ")|(?:") + ")"
}

// runSplitDepth is the bracket and parenthesis depth go test's split keeps while it scans a -run pattern: a ] with
// no [ open is a literal, and a parenthesis inside brackets does not nest.
type runSplitDepth struct{ brackets, parens int }

// nests updates the depth for the pattern's byte c and reports whether c is a bracket or a parenthesis.
func (d *runSplitDepth) nests(c byte) bool {
	switch c {
	case '[':
		d.brackets++
	case ']':
		d.brackets = max(d.brackets-1, 0)
	case '(':
		d.parens += oneIfZero(d.brackets)
	case ')':
		d.parens -= oneIfZero(d.brackets)
	default:
		return false
	}
	return true
}

// topLevel reports whether the scan is outside every bracket and parenthesis.
func (d *runSplitDepth) topLevel() bool { return d.brackets == 0 && d.parens == 0 }

// cmpCut is cut when an alternative's first element ended there, else end.
func cmpCut(cut, end int) int {
	if cut >= 0 {
		return cut
	}
	return end
}

// oneIfZero is 1 when n is 0, else 0.
func oneIfZero(n int) int {
	if n == 0 {
		return 1
	}
	return 0
}

// runPatternChecks is the run-pattern rule of a schema-2 rename over the before side's patterns: a pattern selecting a
// test function its directory's test binary renames must be a located literals entry, and a listed pattern, or an
// unlisted one of a directory where a test function is renamed, must select at the after side what it selected
// before under the rename.
func runPatternChecks(bc, ac *typeCheckedSide, m *renameMap, located []goLiteral) (printed, differ, refused []string) {
	renamed := renamedTestFunctions(bc, m)
	for _, p := range runPatterns(bc) {
		at := fmt.Sprintf("%s:%d", p.file, p.line)
		re, err := regexp.Compile(firstRunElement(p.pattern))
		if err != nil {
			printed = append(printed, "run pattern at "+at+" does not compile; not judged")
			continue
		}
		dir := path.Dir(p.file)
		renames := renamedIn(renamed, dir)
		afterRe := re // an unlisted pattern is the same at the after side
		i := slices.IndexFunc(located, func(l goLiteral) bool { return p.spells(bc, l) })
		switch stale := staleRunPatternRefusals(renamed, dir, re, p, at); {
		case i >= 0:
			afterValue := strings.Replace(p.value, decodedLiteral(located[i], false),
				decodedLiteral(located[i], true), 1)
			afterRe = afterPatternRegexp(afterValue, p)
		case len(stale) > 0:
			refused = append(refused, stale...)
			continue
		case len(renames) == 0:
			continue // no test of its binary is renamed, so it selects what it selected
		}
		before, after := selectedTests(bc, dir, re, renames), selectedTests(ac, dir, afterRe, nil)
		if !slices.Equal(before, after) {
			differ = append(differ, fmt.Sprintf("run pattern at %s: selects %v, before %v", at, after, before))
		}
	}
	return printed, differ, refused
}

// renamedTest is a test function a go entry renames, in the directory whose test binary runs it.
type renamedTest struct {
	entry   int    // the go entry's index
	dir     string // its test file's directory
	old, to string // its name and the entry's new name
}

// renamedTestFunctions are the test functions the map's go entries rename, resolved at the side c, in map order; an
// entry naming no package-level function of a _test.go file renames none (the rename path refuses one it cannot
// resolve).
func renamedTestFunctions(c *typeCheckedSide, m *renameMap) []renamedTest {
	var renamed []renamedTest
	for k, e := range m.goNames {
		if len(e.path.scope) != 1 || e.path.hasLocal || !isRunTestName(e.path.lastName()) {
			continue
		}
		obj, _, _ := c.resolveEntry(e)
		fn, ok := obj.(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Parent() != fn.Pkg().Scope() {
			continue
		}
		if file := c.fset.Position(fn.Pos()).Filename; strings.HasSuffix(file, "_test.go") {
			renamed = append(renamed, renamedTest{entry: k, dir: path.Dir(file), old: fn.Name(), to: e.to})
		}
	}
	return renamed
}

// renamedIn maps each test function renamed in directory dir, by its old name, to its new name.
func renamedIn(renamed []renamedTest, dir string) map[string]string {
	names := map[string]string{}
	for _, r := range renamed {
		if r.dir == dir {
			names[r.old] = r.to
		}
	}
	return names
}

// staleRunPatternRefusals refuses an unlisted pattern of directory dir for each test function of that directory it
// selects that the map renames, in map order.
func staleRunPatternRefusals(renamed []renamedTest, dir string, re *regexp.Regexp, p runPattern, at string) []string {
	var refused []string
	for _, r := range renamed {
		if r.dir == dir && re.MatchString(r.old) {
			refused = append(refused, fmt.Sprintf(`go[%d]: the run pattern "%s" at %s selects %s; list its rename in `+
				"literals", r.entry, p.value, at, r.old))
		}
	}
	return refused
}

// afterPatternRegexp compiles the first element of the after side's pattern, the value the literals entry makes of
// p's; a pattern that no longer compiles selects nothing.
func afterPatternRegexp(afterValue string, p runPattern) *regexp.Regexp {
	pattern := afterValue
	if p.value != p.pattern {
		pattern = strings.TrimPrefix(strings.TrimPrefix(afterValue, "-test.run="), "-run=")
	}
	re, err := regexp.Compile(firstRunElement(pattern))
	if err != nil {
		return regexp.MustCompile(`^\b$`) // matches no name
	}
	return re
}

// selectedTests are the test functions of directory dir's test files at the side c that re matches, each named as
// renamed renames it, sorted.
func selectedTests(c *typeCheckedSide, dir string, re *regexp.Regexp, renamed map[string]string) []string {
	selected := []string{}
	for name, f := range c.files {
		if path.Dir(name) != dir || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && isRunTestName(fn.Name.Name) &&
				re.MatchString(fn.Name.Name) {
				selected = append(selected, cmp.Or(renamed[fn.Name.Name], fn.Name.Name))
			}
		}
	}
	slices.Sort(selected)
	return selected
}
