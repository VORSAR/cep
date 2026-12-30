// Command archcheck holds Go code to ARCHITECTURE §3's rules.
//
//	go run ./tools/archcheck <files.nul>
//	go run ./tools/archcheck -tests <files.nul>
//	go run ./tools/archcheck -cases <file>...
//
// The named exceptions are read from tools/allowlists/ (purity.json, clock.json, testhygiene.json and
// generated.json), the one allowlist grammar's files: archcheck reads each entry's target, and the suppressions row
// validates the rest.
//
// Five checks, the first four by reading each file's syntax with the standard library only:
//   - imports: a package imports only the module packages tools/importcheck/rules.json lists for it
//     (the list is exhaustive), and third-party packages only where listed; where rules.json
//     fences an import, the package uses only the listed identifiers of that import (for example, expr
//     reads the model's expression node, never its params, streams or tables; expr reads table snapshots,
//     and only its tests may also build tables, through test_fences);
//   - clock: the wall-clock calls stay in internal/runtime, io, internal/playback and cmd; operator
//     packages do not import time, except the files clock.json lists;
//   - purity (non-test files): go statements and channels stay in internal/runtime, io/* and cmd;
//     sync only there, plus the named exceptions purity.json lists, each limited to its identifiers (no other
//     identifier, no dot-import); os, net and io only at the boundary; unsafe and //go:linkname nowhere;
//   - globals (non-test files): a package-level var is an error sentinel or a value built at its
//     declaration by a Must-constructor (regexp.MustCompile, participle.MustBuild: built from constants), or a
//     lookup table, each never written outside its declaration (an assignment, ++/--, delete or clear anywhere
//     in the package is a write), or event's sync.Pool. A generated file is skipped
//     only when generated.json lists it and its `// Code generated … DO NOT EDIT.` line precedes its package
//     clause (go/ast.IsGenerated); a file with that line that is not listed gets every check and a finding;
//   - startup-effects (package startupfx): no init function, no cgo, no //go:linkname or //go:debug, and no
//     package-level variable whose initialiser does more than compute its value. It judges every Go file of the
//     tree, test files and the gate's and the tools' own included, not the listed ones only, and it has no
//     exceptions.
//
// With -tests it reads _test.go files only and runs the sleep fence (the testhygiene row; testing.md rule 1): no
// time.Sleep, After, AfterFunc, Tick, NewTimer or NewTicker, and no dot-import of time, outside the files
// testhygiene.json lists.
//
// With -cases it lists, for the teeth (gate/runner/teeth.py), each named _test.go file's planted cases and the
// cases that assert nothing, as Cases reads them: "<path>: case <name>" and "<path>: fault <name>: <why>" lines, file
// by
// file in argument order, and exits 0; the gate's Python pin judges the listing.
//
// The first two modes print one "failed: <file>:<line>: <check>: <message>" line per finding, then, sorted, one
// "failed: tools/allowlists/<name>.json: <target>: does not exist (a stale target)" line per target of the lists
// that mode reads whose package directory or file is gone and one "…: <target>: waives nothing (an unused target)"
// line per target that exists but waives nothing, then GATE_COVERED with the number of files read, and
// exits 1 if anything failed, 2 on an internal error.
package main

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/constant"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/vorsar/cep/tools/archcheck/startupfx"
)

// RulesPath is where the import law lives, relative to the module root.
const RulesPath = "tools/importcheck/rules.json"

// Rules is tools/importcheck/rules.json.
type Rules struct {
	Module   string                         `json:"module"`
	Imports  map[string][]string            `json:"imports"`
	External map[string][]string            `json:"external"`
	Fences   map[string]map[string][]string `json:"fences"` // package -> imported package -> allowed identifier prefixes
	// TestImports are extra imports a package's _test.go files may have, never its production files (for example
	// internal/validate's tests read .cep programs through internal/parser).
	TestImports map[string][]string `json:"test_imports"`
	// TestFences are extra identifier prefixes a package's _test.go files may use from a fenced import, never its
	// production files (for example internal/expr's tests build tables with table.New).
	TestFences map[string]map[string][]string `json:"test_fences"`
	// TestExternal are third-party packages a package's _test.go files may import, never its production files (for
	// example goleak, which is test-only).
	TestExternal map[string][]string `json:"test_external"`
}

// LoadRules reads the import law.
func LoadRules(path string) (*Rules, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := &Rules{}
	if err := json.Unmarshal(data, r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// AllowlistsDir holds the named exceptions archcheck reads, relative to the module root (ADR-0015 §3.10).
const AllowlistsDir = "tools/allowlists"

var (
	clockCalls = []string{"Now", "Since", "Until", "Tick", "After", "AfterFunc", "NewTimer", "NewTicker", "Sleep"}
	operators  = []string{"internal/pattern", "internal/window", "internal/expr", "internal/text", "internal/table",
		"internal/partition"}
	// testWaits are the calls the sleep fence bans in a test (testing.md rule 1).
	testWaits = []string{"Sleep", "After", "AfterFunc", "Tick", "NewTimer", "NewTicker"}
)

// Lists is archcheck's reading of tools/allowlists/: Purity is ADR-0015 §2's named purity exceptions (package ->
// import path -> the only identifiers it may use from it: the only packages outside internal/runtime, io and cmd
// that may import sync or sync/atomic); Clock is the files of an operator package that may import time; Tests is the
// test files the sleep fence skips; Generated is the generated files the globals check skips.
type Lists struct {
	Purity                  map[string]map[string][]string
	Clock, Tests, Generated map[string]bool
}

// listFile is one allowlist as archcheck reads it: its rule and each entry's target. The grammar's other fields are
// the suppressions row's to validate, so they are ignored here.
type listFile struct {
	Rule    string `json:"rule"`
	Entries []struct {
		Target string `json:"target"`
	} `json:"entries"`
}

// readList reads <root>/tools/allowlists/<name>.json and gives its targets; the file's rule must be name.
func readList(root, name string) ([]string, error) {
	rel := AllowlistsDir + "/" + name + ".json"
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	var l listFile
	if err := jsonv2.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	if l.Rule != name {
		return nil, fmt.Errorf("%s: rule %q, want %q", rel, l.Rule, name)
	}
	targets := make([]string, len(l.Entries))
	for i, e := range l.Entries {
		targets[i] = e.Target
	}
	return targets, nil
}

// splitPurity splits a purity target "<package>: <import path>.<identifier>" at ": ", then at the last ".".
func splitPurity(target string) (pkg, imp, ident string, ok bool) {
	pkg, rest, cut := strings.Cut(target, ": ")
	imp, ident, dot := strings.CutLast(rest, ".")
	return pkg, imp, ident, cut && dot && pkg != "" && imp != "" && ident != ""
}

// LoadLists reads <root>/tools/allowlists/{purity,clock,testhygiene,generated}.json. A missing or unparsable file, a
// rule that is not the file's name, or a target that does not split (or is empty) is an error naming the file.
func LoadLists(root string) (*Lists, error) {
	l := &Lists{Purity: map[string]map[string][]string{}, Clock: map[string]bool{}, Tests: map[string]bool{},
		Generated: map[string]bool{}}
	purity, err := readList(root, "purity")
	if err != nil {
		return nil, err
	}
	for _, target := range purity {
		pkg, imp, ident, ok := splitPurity(target)
		if !ok {
			return nil, fmt.Errorf("%s/purity.json: target %q: want \"<package>: <import path>.<identifier>\"", AllowlistsDir,
				target)
		}
		if l.Purity[pkg] == nil {
			l.Purity[pkg] = map[string][]string{}
		}
		l.Purity[pkg][imp] = append(l.Purity[pkg][imp], ident)
	}
	clock, err := readList(root, "clock")
	if err != nil {
		return nil, err
	}
	for _, target := range clock {
		file, imp, ok := strings.Cut(target, ": ")
		if !ok || file == "" || imp != "time" {
			return nil, fmt.Errorf("%s/clock.json: target %q: want \"<file>: time\"", AllowlistsDir, target)
		}
		l.Clock[file] = true
	}
	for _, list := range []struct {
		name  string
		files map[string]bool
	}{{"testhygiene", l.Tests}, {"generated", l.Generated}} {
		name, files := list.name, list.files
		targets, err := readList(root, name)
		if err != nil {
			return nil, err
		}
		for _, target := range targets {
			if target == "" {
				return nil, fmt.Errorf("%s/%s.json: an empty target: want \"<file>\"", AllowlistsDir, name)
			}
			files[target] = true
		}
	}
	return l, nil
}

// exists reports whether root-relative rel is a directory (dir) or a file under root.
func exists(root, rel string, dir bool) bool {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && info.IsDir() == dir
}

// StaleTargetLines gives one finding per target whose package directory (purity) or file (clock, testhygiene,
// generated) is gone under root, sorted: "tools/allowlists/<name>.json: <target>: does not exist (a stale target)".
func StaleTargetLines(lists *Lists, root string) []string {
	var out []string
	exists := func(rel string, dir bool) bool { return exists(root, rel, dir) }
	stale := func(name, target string) {
		out = append(out, fmt.Sprintf("%s/%s.json: %s: does not exist (a stale target)", AllowlistsDir, name, target))
	}
	for pkg, imports := range lists.Purity {
		if exists(pkg, true) {
			continue
		}
		for imp, idents := range imports {
			for _, ident := range idents {
				stale("purity", pkg+": "+imp+"."+ident)
			}
		}
	}
	for file, listed := range lists.Clock {
		if listed && !exists(file, false) {
			stale("clock", file+": time")
		}
	}
	for name, files := range map[string]map[string]bool{"testhygiene": lists.Tests, "generated": lists.Generated} {
		for file, listed := range files {
			if listed && !exists(file, false) {
				stale(name, file)
			}
		}
	}
	slices.Sort(out)
	return out
}

// UnusedTargetLines gives one finding per target whose package directory or file exists under root but which waives
// nothing, sorted: "tools/allowlists/<name>.json: <target>: waives nothing (an unused target)". A purity target
// is used when a non-test Go file of its package selects <identifier> on a name the file gives <import path> (a package
// directory with no Go file at all is not judged: see holdsGo); a clock
// target when its file is in an operator package and imports time; a testhygiene target when the sleep fence would
// report its file unlisted; a generated target when its file is marked generated (isGenerated). A target that does not
// exist is StaleTargetLines'.
func UnusedTargetLines(lists *Lists, root string) ([]string, error) {
	var out []string
	unused := func(name, target string) {
		out = append(out, fmt.Sprintf("%s/%s.json: %s: waives nothing (an unused target)", AllowlistsDir, name, target))
	}
	for pkg, imports := range lists.Purity {
		if !exists(root, pkg, true) || !holdsGo(root, pkg) {
			continue
		}
		used, err := selected(root, pkg)
		if err != nil {
			return nil, err
		}
		for imp, idents := range imports {
			for _, ident := range idents {
				if !used[imp+"."+ident] {
					unused("purity", pkg+": "+imp+"."+ident)
				}
			}
		}
	}
	for file, listed := range lists.Clock {
		if !listed || !exists(root, file, false) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, src, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		dir := filepath.ToSlash(filepath.Dir(file))
		operator := slices.ContainsFunc(operators, func(op string) bool { return under(dir, op) })
		if !operator || !slices.ContainsFunc(parsed.Imports, func(spec *ast.ImportSpec) bool {
			return importPath(
				spec) == "time"
		}) {
			unused("clock", file+": time")
		}
	}
	for file, listed := range lists.Tests {
		if !listed || !exists(root, file, false) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		if len(CheckTest(&Lists{}, file, string(src))) == 0 {
			unused("testhygiene", file)
		}
	}
	for file, listed := range lists.Generated {
		if !listed || !exists(root, file, false) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, src, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if !isGenerated(parsed) {
			unused("generated", file)
		}
	}
	slices.Sort(out)
	return out, nil
}

// holdsGo reports whether root-relative directory dir holds a Go file. git holds no empty directory, so one without a
// Go file is a proof world's placeholder (support.create_purity_target_dirs gives each purity package one, for
// StaleTargetLines), and UnusedTargetLines does not judge its targets.
func holdsGo(root, dir string) bool {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	return err == nil && slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return strings.HasSuffix(e.Name(),
			".go")
	})
}

// selected gives every "<import path>.<identifier>" a non-test Go file of package directory pkg selects.
func selected(root, pkg string) (map[string]bool, error) {
	files, err := pkgFiles(root, pkg+"/x.go")
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for path, src := range files {
		file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		c := &checker{file: file}
		for _, spec := range file.Imports {
			imp := importPath(spec)
			locals := c.localNames(imp)
			ast.Inspect(file, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name != "." && slices.Contains(locals, x.Name) {
						used[imp+"."+sel.Sel.Name] = true
					}
				}
				return true
			})
		}
	}
	return used, nil
}

// displayName is how a module-relative package directory is shown: "" is the root package cep.
func displayName(dir string) string {
	if dir == "" {
		return "cep"
	}
	return dir
}

// under reports whether dir is base or below it.
func under(dir, base string) bool {
	return dir == base || strings.HasPrefix(dir, base+"/")
}

// key finds dir's entry in the rules: its own, else "io/*" or "cmd/*" for a package one level down.
func (r *Rules) key(dir string) (string, bool) {
	if _, ok := r.Imports[dir]; ok {
		return dir, true
	}
	for _, top := range []string{"io", "cmd"} {
		if rest, ok := strings.CutPrefix(dir, top+"/"); ok && !strings.Contains(rest, "/") {
			if _, ok := r.Imports[top+"/*"]; ok {
				return top + "/*", true
			}
		}
	}
	return "", false
}

func allows(list []string, target string) bool {
	for _, entry := range list {
		if entry == target {
			return true
		}
		if top, ok := strings.CutSuffix(entry, "/*"); ok {
			if rest, ok := strings.CutPrefix(target, top+"/"); ok && !strings.Contains(rest, "/") {
				return true
			}
		}
	}
	return false
}

type checker struct {
	rules    *Rules
	lists    *Lists
	fset     *token.FileSet
	path     string
	dir      string
	file     *ast.File
	test     bool
	findings []string
}

func (c *checker) report(pos token.Pos, format string, args ...any) {
	line := c.fset.Position(pos).Line
	c.findings = append(c.findings, fmt.Sprintf("%s:%d: %s", c.path, line, fmt.Sprintf(format, args...)))
}

// CheckSources runs every check over files[path]; the other entries of files are the rest of its package,
// which the globals check reads to see whether a package-level var is ever written. lists holds the named purity
// and clock exceptions and the generated files: a file generated marks is skipped by the globals check only if
// lists.Generated holds it, and is a "generated: …" finding on line 1 if not.
func CheckSources(rules *Rules, lists *Lists, path string, files map[string]string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, files[path], parser.ParseComments)
	if err != nil {
		return nil, err
	}
	dir := filepath.ToSlash(filepath.Dir(path))
	if dir == "." {
		dir = ""
	}
	c := &checker{rules: rules, lists: lists, fset: fset, path: path, dir: dir, file: file, test: strings.HasSuffix(path,
		"_test.go")}
	c.imports()
	c.fences()
	marked := isGenerated(file)
	if marked && !lists.Generated[path] {
		c.report(file.FileStart, "generated: the file says it is generated but %s/generated.json does not list it",
			AllowlistsDir)
	}
	if !under(dir, "bench") {
		c.clock()
		if !c.test {
			c.purity()
			if !marked || !lists.Generated[path] {
				if err := c.globals(files); err != nil {
					return nil, err
				}
			}
		}
	}
	return c.findings, nil
}

func importPath(spec *ast.ImportSpec) string {
	p, _ := strconv.Unquote(spec.Path.Value)
	return p
}

func stdlib(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".")
}

func (c *checker) imports() {
	key, ok := c.rules.key(c.dir)
	if !ok {
		c.report(c.file.Package, "imports: %s is not in %s: add it there, as ARCHITECTURE §3 says", displayName(c.dir),
			RulesPath)
		return
	}
	for _, spec := range c.file.Imports {
		p := importPath(spec)
		switch {
		case p == c.rules.Module || strings.HasPrefix(p, c.rules.Module+"/"):
			target := strings.TrimPrefix(strings.TrimPrefix(p, c.rules.Module), "/")
			if allows(c.rules.Imports[key], target) || (c.test && (target == c.dir || allows(c.rules.TestImports[key],
				target))) {
				continue
			}
			c.report(spec.Pos(), "imports: %s may not import %s (ARCHITECTURE §3; %s)", displayName(c.dir),
				displayName(target), RulesPath)
		case stdlib(p):
		default:
			listed := func(prefix string) bool { return strings.HasPrefix(p, prefix) }
			if !slices.ContainsFunc(c.rules.External[key], listed) && !(c.test && slices.ContainsFunc(c.rules.TestExternal[key],
				listed)) {
				c.report(spec.Pos(), "imports: %s may not import the third-party package %s (%s)", displayName(c.dir), p, RulesPath)
			}
		}
	}
}

// fences: for each fenced import this file has, every selector on it names an allowed identifier.
func (c *checker) fences() {
	for target, allowed := range c.rules.Fences[c.dir] {
		if c.test {
			allowed = append(slices.Clone(allowed), c.rules.TestFences[c.dir][target]...)
		}
		locals := c.localNames(c.rules.Module + "/" + target)
		if slices.Contains(locals, ".") {
			c.report(c.file.Package, "fence: %s may not dot-import %s: a dot-import hides which identifiers it uses (%s)",
				displayName(c.dir), target, RulesPath)
		}
		ast.Inspect(c.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || x.Name == "." || !slices.Contains(locals, x.Name) {
				return true
			}
			if !slices.ContainsFunc(allowed, func(prefix string) bool { return strings.HasPrefix(sel.Sel.Name, prefix) }) {
				short := target[strings.LastIndex(target, "/")+1:]
				c.report(sel.Pos(), "fence: %s may use %s.%s* only (%s), not %s.%s", displayName(c.dir), short,
					strings.Join(allowed, "*, "+short+"."), RulesPath, short, sel.Sel.Name)
			}
			return true
		})
	}
}

// localNames are every name a file imports a package under ("." for a dot-import), blank imports left out: Go
// accepts one path imported twice under two names, and each name must be checked, or a use through the second name
// would go unchecked.
func (c *checker) localNames(p string) []string {
	var names []string
	for _, spec := range c.file.Imports {
		if importPath(spec) != p {
			continue
		}
		switch {
		case spec.Name == nil:
			names = append(names, p[strings.LastIndex(p, "/")+1:])
		case spec.Name.Name != "_":
			names = append(names, spec.Name.Name)
		}
	}
	return names
}

func (c *checker) clock() {
	callsAllowed := under(c.dir, "internal/runtime") || under(c.dir, "io") || under(c.dir, "internal/playback") ||
		under(c.dir, "cmd")
	operator := slices.ContainsFunc(operators, func(op string) bool { return under(c.dir, op) })
	for _, spec := range c.file.Imports {
		if importPath(spec) == "time" && operator && !c.lists.Clock[c.path] {
			c.report(spec.Pos(),
				"clock: %s may not import time: an operator package reads time through internal/clock, and a file's exception is "+
					"an entry in %s/clock.json (ADR-0015 §2.2)", c.dir, AllowlistsDir)
		}
	}
	timeNames := c.localNames("time")
	if len(timeNames) == 0 || callsAllowed {
		return
	}
	if slices.Contains(timeNames, ".") {
		c.report(c.file.Package, "clock: %s may not dot-import time: a dot-import hides the wall-clock calls (ADR-0015 §2.2)",
			displayName(c.dir))
	}
	ast.Inspect(c.file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name != "." && slices.Contains(timeNames, x.Name) && slices.Contains(
				clockCalls, sel.Sel.Name) {
				c.report(sel.Pos(),
					"clock: time.%s reads the wall clock: only internal/runtime, io, internal/playback and cmd may (ADR-0015 §2.2)",
					sel.Sel.Name)
			}
		}
		return true
	})
}

func (c *checker) purity() {
	goAllowed := under(c.dir, "internal/runtime") || strings.HasPrefix(c.dir, "io/") || under(c.dir, "cmd")
	syncOK := goAllowed || c.dir == "io"
	named := c.lists.Purity[c.dir]
	boundary := under(c.dir, "io") || under(c.dir, "internal/playback") || under(c.dir, "cmd")
	for _, spec := range c.file.Imports {
		p := importPath(spec)
		switch {
		case p == "unsafe":
			c.report(spec.Pos(), "purity: unsafe is banned in first-party code (ADR-0015 §2.2)")
		case (p == "sync" || p == "sync/atomic") && !syncOK && named[p] == nil:
			c.report(spec.Pos(), "purity: %s may not import %s (ADR-0015 §2.2)", displayName(c.dir), p)
		case named[p] != nil && spec.Name != nil && spec.Name.Name == ".":
			c.report(spec.Pos(), "purity: %s may not dot-import %s: its named exception is %s only (ADR-0015 §2.2)",
				displayName(c.dir), p, exceptionList(named))
		case !boundary && (under(p, "os") || under(p, "net") || under(p, "io")):
			c.report(spec.Pos(),
				"purity: %s may not import %s: only io, internal/playback and cmd touch the outside (ADR-0015 §2.2)",
				displayName(c.dir), p)
		}
	}
	for _, group := range c.file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:linkname") {
				c.report(comment.Pos(), "purity: //go:linkname is banned in first-party code (ADR-0015 §2.2)")
			}
		}
	}
	c.namedSync(named)
	if goAllowed {
		return
	}
	ast.Inspect(c.file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			c.report(n.Pos(), "purity: go statement: only internal/runtime, io/* and cmd start goroutines (ADR-0015 §2.2)")
		case *ast.ChanType:
			c.report(n.Pos(), "purity: channel type: only internal/runtime, io/* and cmd use channels (ADR-0015 §2.2)")
		case *ast.SendStmt:
			c.report(n.Pos(), "purity: channel send: only internal/runtime, io/* and cmd use channels (ADR-0015 §2.2)")
		case *ast.UnaryExpr:
			if n.Op == token.ARROW {
				c.report(n.Pos(), "purity: channel receive: only internal/runtime, io/* and cmd use channels (ADR-0015 §2.2)")
			}
		}
		return true
	})
}

// namedSync holds a named exception's package to its listed identifiers: every selector on sync or sync/atomic names
// one of them.
func (c *checker) namedSync(named map[string][]string) {
	for p, allowed := range named {
		locals := c.localNames(p)
		if len(locals) == 0 {
			continue
		}
		ast.Inspect(c.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name != "." && slices.Contains(locals, x.Name) && !slices.Contains(allowed,
				sel.Sel.Name) {
				c.report(sel.Pos(), "purity: %s may use only %s, not %s.%s (ADR-0015 §2.2)", displayName(c.dir),
					exceptionList(named), p[strings.LastIndex(p, "/")+1:], sel.Sel.Name)
			}
			return true
		})
	}
}

// exceptionList names a package's whole named exception, in import-path order: "sync.Mutex, atomic.Pointer".
func exceptionList(named map[string][]string) string {
	var out []string
	for _, p := range slices.Sorted(maps.Keys(named)) {
		for _, id := range named[p] {
			out = append(out, p[strings.LastIndex(p, "/")+1:]+"."+id)
		}
	}
	return strings.Join(out, ", ")
}

// isGenerated reports a file marked generated by Go's own rule (go/ast.IsGenerated): a `// Code generated … DO NOT
// EDIT.` line in a comment before the package clause; a line after it marks nothing. The file must be parsed
// with its comments. Whether the mark exempts anything is generated.json's to say (CheckSources).
func isGenerated(file *ast.File) bool {
	return ast.IsGenerated(file)
}

// writtenVar is the variable an assignment target writes through: x, x[i], x.f, *x.
func writtenVar(e ast.Expr) string {
	for {
		switch v := e.(type) {
		case *ast.Ident:
			return v.Name
		case *ast.IndexExpr:
			e = v.X
		case *ast.SelectorExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		case *ast.ParenExpr:
			e = v.X
		default:
			return ""
		}
	}
}

// written collects every name the package's non-test files assign to, increment, or delete from.
func (c *checker) written(files map[string]string) (map[string]bool, error) {
	out := map[string]bool{}
	for path, src := range files {
		if filepath.ToSlash(filepath.Dir(path)) != filepath.ToSlash(filepath.Dir(c.path)) || strings.HasSuffix(path,
			"_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return nil, err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n.Tok != token.DEFINE {
					for _, lhs := range n.Lhs {
						out[writtenVar(lhs)] = true
					}
				}
			case *ast.IncDecStmt:
				out[writtenVar(n.X)] = true
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.Ident); ok && (f.Name == "delete" || f.Name == "clear") && len(n.Args) > 0 {
					out[writtenVar(n.Args[0])] = true
				}
			}
			return true
		})
	}
	return out, nil
}

// callee is the package and function a call names, through a generic instantiation if there is one.
func callee(e ast.Expr) (pkg, fn string, ok bool) {
	ce, ok := e.(*ast.CallExpr)
	if !ok {
		return "", "", false
	}
	fun := ce.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	return x.Name, sel.Sel.Name, true
}

func isCallTo(e ast.Expr, pkg string, funcs ...string) bool {
	p, fn, ok := callee(e)
	return ok && p == pkg && slices.Contains(funcs, fn)
}

// mustConstructor reports a call like regexp.MustCompile or participle.MustBuild[T]: a value built once from its
// arguments at declaration, which panics rather than yields a wrong value.
func mustConstructor(e ast.Expr) bool {
	_, fn, ok := callee(e)
	return ok && strings.HasPrefix(fn, "Must")
}

func isCompositeLiteral(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	_, ok := e.(*ast.CompositeLit)
	return ok
}

func (c *checker) globals(files map[string]string) error {
	written, err := c.written(files)
	if err != nil {
		return err
	}
	for _, decl := range c.file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, id := range vs.Names {
				if id.Name == "_" {
					continue
				}
				var value ast.Expr
				if i < len(vs.Values) {
					value = vs.Values[i]
				}
				switch {
				case value != nil && (isCallTo(value, "errors", "New") || isCallTo(value, "fmt", "Errorf")) && !written[id.Name]:
				case value != nil && mustConstructor(value) && !written[id.Name]:
				case value != nil && isCompositeLiteral(value) && !written[id.Name]:
				default:
					c.report(id.Pos(),
						"globals: %s is a mutable package-level var: only error sentinels, Must-constructed values and lookup "+
							"tables never written outside their declaration are allowed (ADR-0015 §2.2)", id.Name)
				}
			}
		}
	}
	return nil
}

// CheckTest is the sleep fence over one _test.go file (the testhygiene row; testing.md rule 1): a selector on any
// local name the file gives time naming one of testWaits, and a dot-import of time, which hides them. A file listed
// in testhygiene.json is skipped; one that does not parse is a finding, never a pass.
func CheckTest(lists *Lists, path, src string) []string {
	if lists.Tests[path] {
		return nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return []string{fmt.Sprintf("%s: testhygiene: the fence cannot read it: %v", path, err)}
	}
	c := &checker{fset: fset, path: path, file: file, test: true}
	names := c.localNames("time")
	for _, spec := range file.Imports {
		if importPath(spec) == "time" && spec.Name != nil && spec.Name.Name == "." {
			c.report(spec.Pos(), "testhygiene: a dot-import of time hides the calls the fence reads")
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name != "." && slices.Contains(names, x.Name) && slices.Contains(testWaits,
				sel.Sel.Name) {
				c.report(sel.Pos(),
					"testhygiene: time.%s in a test: wait for a state, cap it with a context, yield on every pass of a poll "+
						"(testing.md rule 1)", sel.Sel.Name)
			}
		}
		return true
	})
	return c.findings
}

// The fault texts of Cases.
const (
	noVerdict   = "calls no Fatal, Fatalf, Error, Errorf or FailNow"
	cannotCount = "t.Run over a table -cases cannot count"
	notCompiled = "a build-constrained proof file is not always compiled"
)

// verdicts are the *testing.T methods that fail a test.
var verdicts = []string{"Fatal", "Fatalf", "Error", "Errorf", "FailNow"}

// stops are the *testing.T methods after which nothing in the same statement list runs.
var stops = []string{"Fatal", "Fatalf", "FailNow", "Skip", "Skipf", "SkipNow"}

// caseReader is Cases' reading of one _test.go file.
type caseReader struct {
	file    *ast.File
	parents map[ast.Node]ast.Node    // each node's parent in the file
	dead    map[ast.Node]bool        // the roots of the file's dead code (markDead)
	funcs   map[string]*ast.FuncDecl // the file's top-level functions (no receiver), by name
	testing []string                 // the local names the file gives "testing"
	tnames  map[string]bool          // every parameter name the file gives a *testing.T or testing.TB
	helpers map[string][]int         // a function's parameters it calls a verdict on, by function name (memo)
	cases   []string
	faults  []string
}

// Cases counts the planted cases of one _test.go file for the teeth: a case per top-level
// func Test<X>(t *testing.T); a case <parent>/<literal> per t.Run("<literal>", …), nested names joined with "/"; and
// for a for … range <x> whose body calls t.Run with a non-literal name, a case <parent>/<ident>[<i>] per element of
// <x> when <x> is an inline slice, array or map literal or an identifier bound to one earlier in the same function by
// := or var (a [:n] slice of either counts n when n is an integer literal). <ident> is the table's identifier, or for
// an
// inline literal the loop's first named variable. Any other t.Run with a non-literal name — over a range Cases cannot
// count, a three-clause for, two ranges, or no loop — is the fault "<parent>: t.Run over a table -cases cannot count".
// A case whose body (its t.Run closures included) calls none of Fatal, Fatalf, Error, Errorf or FailNow on a
// *testing.T, directly or through one same-file function that calls one on the T it is passed, is listed and is the
// fault "<case>: calls no Fatal, Fatalf, Error, Errorf or FailNow". Only a call in live code counts (as in the Python
// strength rule's live-code clause): markDead names what is dead; a t.Run in dead code is listed and is that fault.
// A file that does not parse is the one fault
// ": <parse error>"; a file go test may not compile — a //go:build or // +build line in any comment, or a name go/build
// ignores or limits to a GOOS or GOARCH (x_linux_test.go, _x_test.go) — lists no case and is the one fault
// ": a build-constrained proof file is not always compiled". Cases and faults are in source order.
func Cases(path, src string) (cases, faults []string) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, []string{": " + err.Error()}
	}
	if hasConstraint(file) || !alwaysBuilt(path) {
		return nil, []string{": " + notCompiled}
	}
	r := &caseReader{
		file:    file,
		parents: map[ast.Node]ast.Node{},
		dead:    map[ast.Node]bool{},
		funcs:   map[string]*ast.FuncDecl{},
		testing: (&checker{file: file}).localNames("testing"),
		tnames:  map[string]bool{},
		helpers: map[string][]int{},
	}
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			r.parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		if ft, ok := n.(*ast.FuncType); ok {
			for name := range r.tParams(ft) {
				r.tnames[name] = true
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil {
			r.funcs[fd.Name.Name] = fd
		}
	}
	r.markDead()
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && r.isTest(fd) {
			r.testCase(fd.Name.Name, fd.Body, false)
		}
	}
	return r.cases, r.faults
}

// markDead marks the roots of the code no run reaches: the body of an if or a for whose condition folds to
// false, the else of an if whose condition folds to true, the body of a range over an empty literal; in a statement
// list, every statement after a terminating one up to the next label; and then a closure bound by :=, = or var to _ or
// to a name that no call outside the dead code calls or passes on.
func (r *caseReader) markDead() {
	ast.Inspect(r.file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt:
			if v, ok := constBool(n.Cond); ok && !v {
				r.dead[n.Body] = true
			} else if ok && n.Else != nil {
				r.dead[n.Else] = true
			}
		case *ast.ForStmt:
			if v, ok := constBool(n.Cond); ok && !v {
				r.dead[n.Body] = true
			}
		case *ast.RangeStmt:
			if lit, ok := n.X.(*ast.CompositeLit); ok {
				if size, ok := elements(lit); ok && size == 0 {
					r.dead[n.Body] = true
				}
			}
		}
		list := stmts(n)
		for i, stmt := range list {
			if !r.terminates(stmt) {
				continue
			}
			for _, rest := range list[i+1:] {
				if _, label := rest.(*ast.LabeledStmt); label {
					break
				}
				r.dead[rest] = true
			}
			break
		}
		return true
	})
	ast.Inspect(r.file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, rhs := range n.Rhs {
					r.markDeadClosure(n.Lhs[i], rhs)
				}
			}
		case *ast.ValueSpec:
			for i, value := range n.Values {
				if i < len(n.Names) {
					r.markDeadClosure(n.Names[i], value)
				}
			}
		}
		return !r.dead[n]
	})
}

// markDeadClosure marks rhs dead when it is a function literal bound to _ or to a name no live call calls or passes on.
func (r *caseReader) markDeadClosure(lhs, rhs ast.Expr) {
	lit, isLit := ast.Unparen(rhs).(*ast.FuncLit)
	id, isID := lhs.(*ast.Ident)
	if isLit && isID && (id.Name == "_" || !r.called(lit, id.Name)) {
		r.dead[lit] = true
	}
}

// called reports whether a call outside dead code, in the top-level function enclosing from (the file, for a
// package-level var), names name as its function or as one of its arguments.
func (r *caseReader) called(from ast.Node, name string) bool {
	scope := ast.Node(r.file)
	for p := r.parents[from]; p != nil; p = r.parents[p] {
		if fd, ok := p.(*ast.FuncDecl); ok {
			scope = fd
			break
		}
	}
	found := false
	ast.Inspect(scope, func(n ast.Node) bool {
		if found || r.dead[n] {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			for _, e := range append([]ast.Expr{call.Fun}, call.Args...) {
				if id, ok := ast.Unparen(e).(*ast.Ident); ok && id.Name == name {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// terminates reports a statement after which nothing in its list runs: a return, a branch (break, continue, goto,
// fallthrough), a call of panic or of one of stops on a *testing.T, a block ending in one, an if whose two branches
// both end in one, or a labelled one.
func (r *caseReader) terminates(stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		if f, ok := call.Fun.(*ast.Ident); ok {
			return f.Name == "panic"
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		x, ok := sel.X.(*ast.Ident)
		return ok && r.tnames[x.Name] && slices.Contains(stops, sel.Sel.Name)
	case *ast.BlockStmt:
		return len(s.List) > 0 && r.terminates(s.List[len(s.List)-1])
	case *ast.IfStmt:
		return s.Else != nil && r.terminates(s.Body) && r.terminates(s.Else)
	case *ast.LabeledStmt:
		return r.terminates(s.Stmt)
	}
	return false
}

// constBool folds a condition written with literals only: true, false, basic literals, parentheses, !, unary - and +,
// comparisons, && and || (false && x and x && false are false, true || x and x || true are true). ok is false for
// anything else, so an if on a variable is live whatever it holds.
func constBool(e ast.Expr) (value, ok bool) {
	if e == nil {
		return false, false
	}
	v := fold(e)
	if v.Kind() != constant.Bool {
		return false, false
	}
	return constant.BoolVal(v), true
}

// fold is e's constant value as constBool reads it; constant.Unknown when it is not one.
func fold(e ast.Expr) constant.Value {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return fold(e.X)
	case *ast.Ident:
		if e.Name == "true" || e.Name == "false" {
			return constant.MakeBool(e.Name == "true")
		}
	case *ast.BasicLit:
		return constant.MakeFromLiteral(e.Value, e.Kind, 0)
	case *ast.UnaryExpr:
		x := fold(e.X)
		if (e.Op == token.NOT && x.Kind() == constant.Bool) || ((e.Op == token.SUB || e.Op == token.ADD) && numeric(x)) {
			return constant.UnaryOp(e.Op, x, 0)
		}
	case *ast.BinaryExpr:
		x, y := fold(e.X), fold(e.Y)
		switch e.Op {
		case token.LAND, token.LOR:
			decides := e.Op == token.LOR // the operand value that decides the result alone
			for _, v := range []constant.Value{x, y} {
				if v.Kind() == constant.Bool && constant.BoolVal(v) == decides {
					return v
				}
			}
			if x.Kind() == constant.Bool && y.Kind() == constant.Bool {
				return y
			}
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			if canCompare(x, y, e.Op) {
				return constant.MakeBool(constant.Compare(x, e.Op, y))
			}
		}
	}
	return constant.MakeUnknown()
}

// numeric reports an integer, float or complex constant.
func numeric(v constant.Value) bool {
	k := v.Kind()
	return k == constant.Int || k == constant.Float || k == constant.Complex
}

// canCompare reports whether constant.Compare takes x op y: two strings, two booleans with == or !=, two numbers
// (a complex one with == or != only).
func canCompare(x, y constant.Value, op token.Token) bool {
	equality := op == token.EQL || op == token.NEQ
	switch kx, ky := x.Kind(), y.Kind(); {
	case kx == constant.String || ky == constant.String:
		return kx == ky
	case kx == constant.Bool || ky == constant.Bool:
		return kx == ky && equality
	case kx == constant.Complex || ky == constant.Complex:
		return numeric(x) && numeric(y) && equality
	}
	return numeric(x) && numeric(y)
}

// hasConstraint reports a build-constraint line (//go:build or // +build, by go/build/constraint's reading) in any of
// file's comments: one before the package clause limits the file; one elsewhere is vet's misplaced constraint.
func hasConstraint(file *ast.File) bool {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if constraint.IsGoBuild(comment.Text) || constraint.IsPlusBuild(comment.Text) {
				return true
			}
		}
	}
	return false
}

// alwaysBuilt reports whether go/build's file-name rules leave path's file in every build: judged in a context whose
// GOOS and GOARCH are no real platform, a name with a GOOS or GOARCH suffix, or one starting with _ or ., is left
// out. The file's content is not read here (hasConstraint reads its lines).
func alwaysBuilt(path string) bool {
	ctx := build.Context{GOOS: "none", GOARCH: "none", Compiler: "gc", OpenFile: func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package x\n")), nil
	}}
	ok, err := ctx.MatchFile(".", filepath.Base(filepath.FromSlash(path)))
	return err == nil && ok
}

// isTOrTB reports whether e is *testing.T or testing.TB under one of the file's names for testing.
func (r *caseReader) isTOrTB(e ast.Expr) bool {
	return r.testingType(e, "TB") || r.isTestT(e)
}

// isTestT reports whether e is *testing.T, the one parameter of a test.
func (r *caseReader) isTestT(e ast.Expr) bool {
	star, ok := e.(*ast.StarExpr)
	return ok && r.testingType(star.X, "T")
}

// testingType reports whether e is testing.<name> under one of the file's names for testing.
func (r *caseReader) testingType(e ast.Expr, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && slices.Contains(r.testing, x.Name)
}

// tParams gives each named *testing.T or testing.TB parameter of ft with its position among the parameters.
func (r *caseReader) tParams(ft *ast.FuncType) map[string]int {
	out := map[string]int{}
	if ft.Params == nil {
		return out
	}
	i := 0
	for _, field := range ft.Params.List {
		if len(field.Names) == 0 {
			i++
			continue
		}
		for _, id := range field.Names {
			if r.isTOrTB(field.Type) && id.Name != "_" {
				out[id.Name] = i
			}
			i++
		}
	}
	return out
}

// isTest reports a top-level func Test<X>(t *testing.T), <X> empty or not starting with a lower-case letter (go test's
// rule); benchmarks, examples, fuzz targets, TestMain and methods are not cases.
func (r *caseReader) isTest(fd *ast.FuncDecl) bool {
	rest, ok := strings.CutPrefix(fd.Name.Name, "Test")
	if !ok || fd.Recv != nil || fd.Type.TypeParams != nil || fd.Type.Results != nil {
		return false
	}
	if rest != "" && unicode.IsLower([]rune(rest)[0]) {
		return false
	}
	params := fd.Type.Params.List
	return len(params) == 1 && len(params[0].Names) <= 1 && r.isTestT(params[0].Type)
}

// testCase lists name, faults it if it is in dead code or body never reaches a verdict, and reads body for its
// subtests.
func (r *caseReader) testCase(name string, body *ast.BlockStmt, dead bool) {
	r.cases = append(r.cases, name)
	if dead || body == nil || !r.reaches(body) {
		r.faults = append(r.faults, name+": "+noVerdict)
	}
	if body != nil {
		r.walk(name, body, nil, dead)
	}
}

// verdict reports a call x.<verdict>(…) with x one of names.
func verdict(call *ast.CallExpr, names map[string]bool) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && names[x.Name] && slices.Contains(verdicts, sel.Sel.Name)
}

// helper gives the positions of the *testing.T parameters on which the same-file function name itself calls a
// verdict (one level: what it calls is not read).
func (r *caseReader) helper(name string) []int {
	if got, ok := r.helpers[name]; ok {
		return got
	}
	var out []int
	if fd := r.funcs[name]; fd != nil && fd.Body != nil {
		params := r.tParams(fd.Type)
		names := map[string]bool{}
		for p := range params {
			names[p] = true
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if r.dead[n] {
				return false
			}
			if call, ok := n.(*ast.CallExpr); ok && verdict(call, names) {
				p := call.Fun.(*ast.SelectorExpr).X.(*ast.Ident).Name
				if !slices.Contains(out, params[p]) {
					out = append(out, params[p])
				}
			}
			return true
		})
	}
	r.helpers[name] = out
	return out
}

// reaches reports whether node calls a verdict on a *testing.T in live code, directly or through one same-file helper
// it passes a *testing.T to in the position the helper fails.
func (r *caseReader) reaches(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if r.dead[n] {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if found || !ok {
			return !found
		}
		if verdict(call, r.tnames) {
			found = true
			return false
		}
		if f, ok := call.Fun.(*ast.Ident); ok {
			for _, i := range r.helper(f.Name) {
				if i < len(call.Args) {
					if a, ok := call.Args[i].(*ast.Ident); ok && r.tnames[a.Name] {
						found = true
					}
				}
			}
		}
		return !found
	})
	return found
}

// isRun reports a call t.Run(name, f) on a *testing.T.
func (r *caseReader) isRun(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Run" || len(call.Args) != 2 {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && r.tnames[x.Name]
}

// literal is a t.Run name given as a string literal.
func literal(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// runsTable reports whether body calls t.Run with a non-literal name (not counting t.Run calls inside a t.Run).
func (r *caseReader) runsTable(body ast.Node) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && r.isRun(call) {
			if _, lit := literal(call.Args[0]); !lit {
				found = true
			}
			return false
		}
		return !found
	})
	return found
}

// walk reads node, part of case prefix's body, for its subtests; labels are the element names of the one counted
// range node sits in (nil outside one); dead is whether node is in dead code (markDead), which faults every subtest
// in it.
func (r *caseReader) walk(prefix string, node ast.Node, labels []string, dead bool) {
	dead = dead || r.dead[node]
	ast.Inspect(node, func(n ast.Node) bool {
		if n != node && r.dead[n] && !dead {
			r.walk(prefix, n, labels, true)
			return false
		}
		switch n := n.(type) {
		case *ast.ForStmt:
			r.walk(prefix, n.Body, nil, dead)
			return false
		case *ast.RangeStmt:
			if !r.runsTable(n.Body) {
				return true
			}
			inner, ok := r.rangeLabels(n)
			if !ok || labels != nil {
				r.faults = append(r.faults, prefix+": "+cannotCount)
				return false
			}
			r.walk(prefix, n.Body, inner, dead)
			return false
		case *ast.CallExpr:
			if !r.isRun(n) {
				return true
			}
			var names []string
			if lit, ok := literal(n.Args[0]); ok {
				names = []string{prefix + "/" + lit}
			} else if labels != nil {
				for _, l := range labels {
					names = append(names, prefix+"/"+l)
				}
			} else {
				r.faults = append(r.faults, prefix+": "+cannotCount)
				return false
			}
			for _, name := range names {
				r.testCase(name, r.body(n.Args[1]), dead)
			}
			return false
		}
		return true
	})
}

// body is a subtest's function: a literal, or a same-file function named; nil when Cases cannot read it.
func (r *caseReader) body(f ast.Expr) *ast.BlockStmt {
	switch f := f.(type) {
	case *ast.FuncLit:
		return f.Body
	case *ast.Ident:
		if fd := r.funcs[f.Name]; fd != nil {
			return fd.Body
		}
	}
	return nil
}

// rangeLabels gives the element names of a range Cases can count: <ident>[0] … <ident>[n-1].
func (r *caseReader) rangeLabels(rs *ast.RangeStmt) ([]string, bool) {
	x, bound := rs.X, -1
	if s, ok := x.(*ast.SliceExpr); ok {
		n, isInt := intLit(s.High)
		if s.Low != nil || s.Max != nil || !isInt {
			return nil, false
		}
		x, bound = s.X, n
	}
	var lit *ast.CompositeLit
	var ident string
	switch x := x.(type) {
	case *ast.CompositeLit:
		lit, ident = x, loopVar(rs)
	case *ast.Ident:
		lit, ident = r.bound(rs, x.Name), x.Name
	}
	if lit == nil {
		return nil, false
	}
	size, ok := elements(lit)
	if !ok || bound > size {
		return nil, false
	}
	if bound >= 0 {
		size = bound
	}
	labels := make([]string, size)
	for i := range size {
		labels[i] = fmt.Sprintf("%s[%d]", ident, i)
	}
	return labels, true
}

// intLit is an integer literal's value.
func intLit(e ast.Expr) (int, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0, false
	}
	n, err := strconv.ParseInt(lit.Value, 0, 0)
	return int(n), err == nil && n >= 0
}

// loopVar is the first of a range's key and value that is named, "range" if neither is.
func loopVar(rs *ast.RangeStmt) string {
	for _, e := range []ast.Expr{rs.Key, rs.Value} {
		if id, ok := e.(*ast.Ident); ok && id.Name != "_" {
			return id.Name
		}
	}
	return "range"
}

// elements is how many times a range over lit runs: a map's or slice's elements, an array's length; a slice or array
// literal with index keys, or of a named type, is not counted.
func elements(lit *ast.CompositeLit) (int, bool) {
	switch t := lit.Type.(type) {
	case *ast.MapType:
		return len(lit.Elts), true
	case *ast.ArrayType:
		if slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool { _, keyed := e.(*ast.KeyValueExpr); return keyed }) {
			return 0, false
		}
		if _, dots := t.Len.(*ast.Ellipsis); t.Len == nil || dots {
			return len(lit.Elts), true
		}
		return intLit(t.Len)
	}
	return 0, false
}

// bound is the composite literal name is bound to, by := or var, in a statement before from in a block enclosing it
// within the same top-level function; nil if the nearest binding is to anything else, a statement between writes
// name, or name is a parameter or not bound in the function.
func (r *caseReader) bound(from ast.Node, name string) *ast.CompositeLit {
	for child, p := from, r.parents[from]; p != nil; child, p = p, r.parents[p] {
		switch p := p.(type) {
		case *ast.FuncDecl:
			return nil
		case *ast.FuncLit:
			if paramNames(p.Type)[name] {
				return nil
			}
		}
		list := stmts(p)
		at := slices.IndexFunc(list, func(s ast.Stmt) bool { return s == child })
		for j := at - 1; j >= 0; j-- {
			if lit, found := binding(list[j], name); found {
				return lit
			}
		}
	}
	return nil
}

// paramNames are every parameter name of ft.
func paramNames(ft *ast.FuncType) map[string]bool {
	out := map[string]bool{}
	if ft.Params != nil {
		for _, field := range ft.Params.List {
			for _, id := range field.Names {
				out[id.Name] = true
			}
		}
	}
	return out
}

// stmts is the statement list a block-like node holds.
func stmts(n ast.Node) []ast.Stmt {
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

// binding reads one statement for name: found when it binds name (lit is the composite literal it binds, if any) or
// writes it (lit nil: the table is not the literal any more).
func binding(stmt ast.Stmt, name string) (lit *ast.CompositeLit, found bool) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			for i, lhs := range s.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && id.Name == name {
					if len(s.Rhs) == len(s.Lhs) {
						lit, _ = s.Rhs[i].(*ast.CompositeLit)
					}
					return lit, true
				}
			}
		}
	case *ast.DeclStmt:
		if gen, ok := s.Decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, id := range vs.Names {
					if id.Name == name {
						if i < len(vs.Values) {
							lit, _ = vs.Values[i].(*ast.CompositeLit)
						}
						return lit, true
					}
				}
			}
		}
	}
	return nil, writes(stmt, name)
}

// writes reports whether stmt assigns to name (or through it), increments it, or deletes from or clears it.
func writes(stmt ast.Stmt, name string) bool {
	found := false
	ast.Inspect(stmt, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				found = found || slices.ContainsFunc(n.Lhs, func(e ast.Expr) bool { return writtenVar(e) == name })
			}
		case *ast.IncDecStmt:
			found = found || writtenVar(n.X) == name
		case *ast.CallExpr:
			if f, ok := n.Fun.(*ast.Ident); ok && (f.Name == "delete" || f.Name == "clear") && len(n.Args) > 0 {
				found = found || writtenVar(n.Args[0]) == name
			}
		}
		return !found
	})
	return found
}

// pkgFiles reads the other non-test Go files beside path (relative to root), so the globals check sees the whole
// package; they are keyed by their root-relative slash paths.
func pkgFiles(root, path string) (map[string]string, error) {
	files := map[string]string{}
	dir := filepath.ToSlash(filepath.Dir(path))
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			rel := filepath.ToSlash(filepath.Join(dir, n))
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			files[rel] = string(data)
		}
	}
	return files, nil
}

// readFileList reads a NUL-separated list of root-relative files.
func readFileList(listPath string) ([]string, error) {
	list, err := os.ReadFile(listPath)
	if err != nil {
		return nil, err
	}
	var out []string
	for raw := range bytes.SplitSeq(list, []byte{0}) {
		if len(raw) > 0 {
			out = append(out, filepath.ToSlash(string(raw)))
		}
	}
	return out, nil
}

// run checks every file the list names with CheckSources; it gives the findings and the number of files read.
func run(root string, lists *Lists, listPath string) ([]string, int, error) {
	rules, err := LoadRules(filepath.Join(root, filepath.FromSlash(RulesPath)))
	if err != nil {
		return nil, 0, err
	}
	list, err := readFileList(listPath)
	if err != nil {
		return nil, 0, err
	}
	var findings []string
	for _, path := range list {
		files, err := pkgFiles(root, path)
		if err != nil {
			return nil, 0, err
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return nil, 0, err
		}
		files[path] = string(src)
		got, err := CheckSources(rules, lists, path, files)
		if err != nil {
			return nil, 0, err
		}
		findings = append(findings, got...)
	}
	startup, err := startupfx.Check(root)
	if err != nil {
		return nil, 0, err
	}
	for _, f := range startup {
		findings = append(findings, fmt.Sprintf("%s:%d: startup-effects: %s", f.File, f.Line, f.Message))
	}
	return findings, len(list), nil
}

// runTests is -tests: CheckTest over every file the list names, each of which must be a _test.go file; it gives the
// findings and the number of test files read.
func runTests(root string, lists *Lists, listPath string) ([]string, int, error) {
	list, err := readFileList(listPath)
	if err != nil {
		return nil, 0, err
	}
	var findings []string
	for _, path := range list {
		if !strings.HasSuffix(path, "_test.go") {
			return nil, 0, fmt.Errorf("%s: -tests reads _test.go files only", path)
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return nil, 0, err
		}
		findings = append(findings, CheckTest(lists, path, string(src))...)
	}
	return findings, len(list), nil
}

// staleOrUnusedTargetLines keeps the StaleTargetLines and UnusedTargetLines findings of the named lists, sorted: each
// mode reports the lists it reads (the normal mode purity, clock and generated, -tests testhygiene), so no stale or
// unused target is reported by two rows.
func staleOrUnusedTargetLines(lists *Lists, root string, names ...string) ([]string, error) {
	unused, err := UnusedTargetLines(lists, root)
	if err != nil {
		return nil, err
	}
	all := append(StaleTargetLines(lists, root), unused...)
	slices.Sort(all)
	return slices.DeleteFunc(all, func(f string) bool {
		return !slices.ContainsFunc(names, func(name string) bool {
			return strings.HasPrefix(f, AllowlistsDir+"/"+name+".json: ")
		})
	}), nil
}

// listCases is -cases: per file in argument order, Cases' cases then its faults, one line each as
// "<path>: case <name>" and "<path>: fault <name>: <why>"; a file that cannot be read is one "<path>: fault : <error>"
// line, as one that does not parse is. It judges nothing: the teeth pin reads the listing.
func listCases(root string, files []string, out *report) {
	for _, path := range files {
		var cases, faults []string
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			faults = []string{": " + err.Error()}
		} else {
			cases, faults = Cases(path, string(src))
		}
		for _, c := range cases {
			out.printf("%s: case %s\n", path, c)
		}
		for _, f := range faults {
			out.printf("%s: fault %s\n", path, f)
		}
	}
}

// cli is archcheck run at root with args (the files list, after "-tests" for the sleep fence; or "-cases" and the
// _test.go files to list); it writes the report to out and gives the exit code: 0 clean (always, for -cases), 1 a
// finding, 2 a usage or internal error.
func cli(root string, args []string, w io.Writer) int {
	out := &report{w: w}
	if len(args) > 1 && args[0] == "-cases" {
		listCases(root, args[1:], out)
		return out.exit(0)
	}
	tests := len(args) == 2 && args[0] == "-tests"
	if !tests && (len(args) != 1 || strings.HasPrefix(args[0], "-")) {
		out.printf("usage: go run ./tools/archcheck [-tests] <files.nul> | -cases <file>...\n")
		return 2
	}
	lists, err := LoadLists(root)
	var findings, targets []string
	var count int
	switch {
	case err != nil:
	case tests:
		findings, count, err = runTests(root, lists, args[1])
		if err == nil {
			targets, err = staleOrUnusedTargetLines(lists, root, "testhygiene")
		}
	default:
		findings, count, err = run(root, lists, args[0])
		if err == nil {
			targets, err = staleOrUnusedTargetLines(lists, root, "purity", "clock", "generated")
		}
	}
	if err != nil {
		out.printf("internal error: %v\n", err)
		return 2
	}
	findings = append(findings, targets...)
	for _, f := range findings {
		out.printf("failed: %s\n", f)
	}
	out.printf("GATE_COVERED %d\n", count)
	if len(findings) > 0 {
		return out.exit(1)
	}
	return out.exit(0)
}

// report is cli's output; it keeps the first write error, so a report the runner cannot read is exit 2, never a
// verdict.
type report struct {
	w   io.Writer
	err error
}

// printf writes one line of the report unless an earlier line failed to write.
func (r *report) printf(format string, args ...any) {
	if r.err == nil {
		_, r.err = fmt.Fprintf(r.w, format, args...)
	}
}

// exit is code, or 2 when a line of the report failed to write.
func (r *report) exit(code int) int {
	if r.err != nil {
		return 2
	}
	return code
}

// main runs at the repository root: the gate's runner starts archcheck there.
func main() {
	os.Exit(cli(".", os.Args[1:], os.Stdout))
}
