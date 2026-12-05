package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// seqElem is one element of a group's statement sequence: its path and canonical text, and what the cut reads.
type seqElem struct {
	path, text string
	bare       bool     // a bare check: in the cut's sequence, not in S
	uses       []string // the symbolic keys the element's own code names
	inLit      bool     // inside a function literal
	loops      []string // the paths of the loop bodies holding it
	cleanupFn  string   // inside a cleanup's literal: the path of the function that registered it
	deferFn    string   // a defer statement: the path of the function holding it
	deferArgs  string   // a defer statement: its arguments' texts
	root       int      // the body it belongs to, in group order
}

// unitSite is one assertion unit of a group's side: its place and spans, its test's id, its canonical text, its
// mark for a unit with no assertion call, and its statement's index in the sequence (-1 for a marked unit).
type unitSite struct {
	assertionUnit
	id, text, mark string
	elem           int
}

// groupSeq is one side of a group: the cut's sequence (S with the bare checks), the units, and the bodies holding a
// goto or a label.
type groupSeq struct {
	elems  []seqElem
	units  []*unitSite
	noCut  map[int]bool
	finder *assertionFinder
}

// fnEnd is one past the index of the last element of the function at fnPath (its own body and every nested one).
func (s *groupSeq) fnEnd(fnPath string) int {
	end := 0
	for i, e := range s.elems {
		if e.path == fnPath || strings.HasPrefix(e.path, fnPath+"/") {
			end = i + 1
		}
	}
	return end
}

// walkCtx is what an element inherits from the statements around it.
type walkCtx struct {
	inLit     bool
	loops     []string
	cleanupFn string
	fnPath    string
}

// seqWalker walks one body (a test's, a helper's) of a group into its groupSeq.
type seqWalker struct {
	seq     *groupSeq
	info    *types.Info
	fset    *token.FileSet
	declKey string
	pkgRel  *regexp.Regexp
	id      string
	root    int
	counts  map[string]int
	found   int // the units found in this body
}

// newSeqWalker walks the body of fd, its root the k-th of the group, declared at the rewritten side c.
func newSeqWalker(seq *groupSeq, c *typeCheckedSide, fd *ast.FuncDecl, id string, root int) *seqWalker {
	name := c.fset.Position(fd.Pos()).Filename
	pkgPath := strings.TrimSuffix(unitPathOf(c, name), "_test")
	return &seqWalker{seq: seq, info: c.typeInfoOfFile(name), fset: c.fset, declKey: fd.Name.Name, id: id, root: root,
		pkgRel: regexp.MustCompile(`(^|[^A-Za-z0-9_./~+-])` + regexp.QuoteMeta(pkgPath) + `(_test)?\.`),
		counts: map[string]int{}}
}

// rel is text with keys decl-relative (the body's declaration key before # or : read as §) and package-relative.
func (w *seqWalker) rel(text string) string {
	text = strings.ReplaceAll(text, w.declKey+"#", "§#")
	text = strings.ReplaceAll(text, w.declKey+":", "§:")
	text = localOrdinal.ReplaceAllString(text, "${1}")
	return w.pkgRel.ReplaceAllString(text, "${1}§.")
}

// localOrdinal is a decl-relative local key's ordinal among the declaration's locals of its spelling (§#err@2): left
// out, so one statement reads alike wherever its declaration holds it.
var localOrdinal = regexp.MustCompile(`(§#[A-Za-z0-9_]+)@[0-9]+`)

// text is the canonical text of nodes, each function literal's body replaced by an empty block.
func (w *seqWalker) text(kind string, nodes ...ast.Node) string {
	var b strings.Builder
	b.WriteString(kind)
	for _, n := range nodes {
		if n == nil || isNilNode(n) {
			continue
		}
		lits := outerFuncLits(n)
		bodies := make([]*ast.BlockStmt, len(lits))
		for i, l := range lits {
			bodies[i], l.Body = l.Body, &ast.BlockStmt{}
		}
		b.WriteString("\n" + nodeText(n))
		for i, l := range lits {
			l.Body = bodies[i]
		}
	}
	return w.rel(b.String())
}

// isNilNode reports a typed nil node (a nil statement or expression held in an interface).
func isNilNode(n ast.Node) bool {
	switch v := n.(type) {
	case ast.Stmt:
		return v == nil || fmt.Sprint(v) == "<nil>"
	case ast.Expr:
		return v == nil || fmt.Sprint(v) == "<nil>"
	}
	return false
}

// outerFuncLits are the function literals of n not inside another one, in source order.
func outerFuncLits(n ast.Node) []*ast.FuncLit {
	var lits []*ast.FuncLit
	ast.Inspect(n, func(c ast.Node) bool {
		if l, ok := c.(*ast.FuncLit); ok {
			lits = append(lits, l)
			return false
		}
		return true
	})
	return lits
}

// usesOf are the identifiers' names of nodes outside function literal bodies: after the rewrite, symbolic keys.
func usesOf(nodes ...ast.Node) []string {
	var keys []string
	for _, n := range nodes {
		if n == nil || isNilNode(n) {
			continue
		}
		ast.Inspect(n, func(c ast.Node) bool {
			switch v := c.(type) {
			case *ast.FuncLit:
				ast.Inspect(v.Type, func(t ast.Node) bool {
					if id, ok := t.(*ast.Ident); ok {
						keys = append(keys, id.Name)
					}
					return true
				})
				return false
			case *ast.Ident:
				keys = append(keys, v.Name)
			}
			return true
		})
	}
	return keys
}

// count is the next number of a header kind in this body.
func (w *seqWalker) count(kind string) int {
	w.counts[kind]++
	return w.counts[kind]
}

// add appends an element at path with text and the uses of nodes.
func (w *seqWalker) add(path, text string, c walkCtx, nodes ...ast.Node) *seqElem {
	w.seq.elems = append(w.seq.elems, seqElem{path: path, text: text, uses: usesOf(nodes...), inLit: c.inLit,
		loops: c.loops, cleanupFn: c.cleanupFn, root: w.root})
	return &w.seq.elems[len(w.seq.elems)-1]
}

// list walks a statement list.
func (w *seqWalker) list(list []ast.Stmt, path string, guards []string, c walkCtx) {
	for _, s := range list {
		w.stmt(s, path, guards, c)
	}
}

// stmt walks one statement: a header is an element with its full text and its body is walked under its path; a
// simple statement is an element, and a unit when it holds an assertion call.
func (w *seqWalker) stmt(s ast.Stmt, path string, guards []string, c walkCtx) {
	switch s := s.(type) {
	case *ast.BlockStmt:
		w.list(s.List, fmt.Sprintf("%s/block#%d:body", path, w.count("block")), guards, c)
	case *ast.IfStmt:
		w.ifStmt(s, path, guards, c)
	case *ast.ForStmt:
		w.loop("for", s.Body, stmtAt{path, guards, c}, s.Init, s.Cond, s.Post)
	case *ast.RangeStmt:
		w.loop("range "+s.Tok.String(), s.Body, stmtAt{path, guards, c}, s.Key, s.Value, s.X)
	case *ast.SwitchStmt:
		w.clauses("switch", s.Body, stmtAt{path, guards, c}, s.Init, s.Tag)
	case *ast.TypeSwitchStmt:
		w.clauses("switch", s.Body, stmtAt{path, guards, c}, s.Init, s.Assign)
	case *ast.SelectStmt:
		w.clauses("select", s.Body, stmtAt{path, guards, c})
	default:
		w.leaf(s, path, guards, c)
	}
}

// leaf walks a statement that is no header: a label (an element, then its statement), a branch, or a simple
// statement; a label or a goto keeps every unit of its body from the cut.
func (w *seqWalker) leaf(s ast.Stmt, path string, guards []string, c walkCtx) {
	switch s := s.(type) {
	case *ast.LabeledStmt:
		w.seq.noCut[w.root] = true
		w.add(path, w.text("label", s.Label), c)
		w.stmt(s.Stmt, path, guards, c)
	case *ast.BranchStmt:
		if s.Tok == token.GOTO {
			w.seq.noCut[w.root] = true
		}
		w.add(path, w.text("branch", s), c)
	default:
		w.simple(s, path, guards, c)
	}
}

// ifStmt walks an if: its header, its then branch and its else branch, each under the header's path.
func (w *seqWalker) ifStmt(s *ast.IfStmt, path string, guards []string, c walkCtx) {
	k := w.count("if")
	h := w.text("if", s.Init, s.Cond)
	w.add(path, h, c, s.Init, s.Cond)
	w.list(s.Body.List, fmt.Sprintf("%s/if#%d:then", path, k), slices.Concat(guards, []string{h + "\n:then"}), c)
	elsePath, elseGuards := fmt.Sprintf("%s/if#%d:else", path, k), slices.Concat(guards, []string{h + "\n:else"})
	switch e := s.Else.(type) {
	case *ast.BlockStmt:
		w.list(e.List, elsePath, elseGuards, c)
	case *ast.IfStmt:
		w.stmt(e, elsePath, elseGuards, c)
	}
}

// stmtAt is where a statement sits: its path, the guard headers around it and its context.
type stmtAt struct {
	path   string
	guards []string
	c      walkCtx
}

// loop walks a for or range header and its body, the body's path among the loops holding what it holds.
func (w *seqWalker) loop(kind string, body *ast.BlockStmt, at stmtAt, parts ...ast.Node) {
	path, guards, c := at.path, at.guards, at.c
	name := strings.Fields(kind)[0]
	k := w.count(name)
	h := w.text(kind, parts...)
	w.add(path, h, c, parts...)
	bodyPath := fmt.Sprintf("%s/%s#%d:body", path, name, k)
	inner := c
	inner.loops = slices.Concat(c.loops, []string{bodyPath})
	w.list(body.List, bodyPath, slices.Concat(guards, []string{h}), inner)
}

// clauses walks a switch, type switch or select header and each clause: the clause's list (or comm statement) an
// element of its own at the clause's path, then its statements.
func (w *seqWalker) clauses(kind string, body *ast.BlockStmt, at stmtAt, parts ...ast.Node) {
	path, guards, c := at.path, at.guards, at.c
	k := w.count(kind)
	h := w.text(kind, parts...)
	w.add(path, h, c, parts...)
	for j, clause := range body.List {
		cpath := fmt.Sprintf("%s/%s#%d:case#%d", path, kind, k, j+1)
		var ch string
		var stmts []ast.Stmt
		switch cc := clause.(type) {
		case *ast.CaseClause:
			nodes := make([]ast.Node, len(cc.List))
			for i, e := range cc.List {
				nodes[i] = e
			}
			ch = w.text("case"+strconv.FormatBool(cc.List == nil), nodes...)
			w.add(cpath, ch, c, nodes...)
			stmts = cc.Body
		case *ast.CommClause:
			ch = w.text("comm", cc.Comm)
			w.add(cpath, ch, c, cc.Comm)
			stmts = cc.Body
		}
		w.list(stmts, cpath, slices.Concat(guards, []string{h, ch}), c)
	}
}

// simple walks a simple statement: an element (a bare check marked), a unit when it holds an assertion call outside
// its function literals, then each function literal's statements in place under func#k:body.
func (w *seqWalker) simple(s ast.Stmt, path string, guards []string, c walkCtx) {
	e := w.add(path, w.text("stmt", s), c, s)
	e.bare = isBareCheck(s, w.info)
	if d, ok := s.(*ast.DeferStmt); ok {
		e.deferFn = c.fnPath
		args := make([]ast.Node, len(d.Call.Args))
		for i, a := range d.Call.Args {
			args[i] = a
		}
		e.deferArgs = w.text("args", args...)
	}
	elem := len(w.seq.elems) - 1
	if calls := w.seq.finder.ownAssertionCalls(s, w.info); len(calls) > 0 {
		p := w.fset.Position(s.Pos())
		w.seq.units = append(w.seq.units, &unitSite{
			assertionUnit: assertionUnit{file: p.Filename, line: p.Line, spans: w.seq.finder.spans(calls, w.info)},
			id:            w.id, text: strings.Join(slices.Concat(guards, []string{e.text}), "\n|\n"), elem: elem,
		})
		w.found++
	}
	for _, l := range outerFuncLits(s) {
		lpath := fmt.Sprintf("%s/func#%d:body", path, w.count("func"))
		inner := c
		inner.inLit, inner.fnPath = true, lpath
		if w.isCleanupLit(s, l) {
			inner.cleanupFn = c.fnPath
		}
		w.list(l.Body.List, lpath, guards, inner)
	}
}

// isCleanupLit reports a literal that runs when its function ends: a deferred literal, or an argument of the testing
// package's Cleanup.
func (w *seqWalker) isCleanupLit(s ast.Stmt, l *ast.FuncLit) bool {
	if d, ok := s.(*ast.DeferStmt); ok && d.Call.Fun == l {
		return true
	}
	found := false
	ast.Inspect(s, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		fn, isFunc := calleeOf(call, w.info).(*types.Func)
		if isFunc && fn.Name() == "Cleanup" && fn.Pkg() != nil && fn.Pkg().Path() == "testing" {
			for _, a := range call.Args {
				found = found || a == l
			}
		}
		return !found
	})
	return found
}

// isBareCheck reports an expression statement whose call is directly a fail method of the testing package and whose
// arguments hold no call (a builtin and a conversion count) and no receive.
func isBareCheck(s ast.Stmt, info *types.Info) bool {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok || !isFailCall(call, info) {
		return false
	}
	bare := true
	for _, a := range call.Args {
		ast.Inspect(a, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				bare = false
			case *ast.UnaryExpr:
				bare = bare && v.Op != token.ARROW
			}
			return bare
		})
	}
	return bare
}

// body walks a test or helper's body; a test with no unit is its own unit, an Example with an output comment that
// comment's unit.
func (w *seqWalker) body(fd *ast.FuncDecl, rootPath string, file *ast.File, isTest bool) {
	w.list(fd.Body.List, rootPath, nil, walkCtx{fnPath: rootPath})
	if !isTest {
		return
	}
	p := w.fset.Position(fd.Pos())
	if out := exampleOutputComment(fd, file); out != nil {
		op := w.fset.Position(out.Pos())
		w.seq.units = append(w.seq.units, &unitSite{assertionUnit: assertionUnit{file: op.Filename, line: op.Line},
			id: w.id, text: "output\n" + out.Text(), mark: "example output", elem: -1})
		return
	}
	if w.found == 0 {
		w.seq.units = append(w.seq.units, &unitSite{assertionUnit: assertionUnit{file: p.Filename, line: p.Line},
			id: w.id, text: "whole test", mark: "whole test", elem: -1})
	}
}

// exampleOutputComment is an Example's // Output: or // Unordered output: comment group; nil for any other function.
func exampleOutputComment(fd *ast.FuncDecl, file *ast.File) *ast.CommentGroup {
	if file == nil || !strings.HasPrefix(fd.Name.Name, "Example") && !strings.Contains(fd.Name.Name, ".Example") {
		return nil
	}
	var out *ast.CommentGroup
	for _, cg := range file.Comments {
		text := strings.TrimSpace(cg.Text())
		if cg.Pos() > fd.Body.Lbrace && cg.End() < fd.Body.Rbrace &&
			(strings.HasPrefix(text, "Output:") || strings.HasPrefix(text, "Unordered output:")) {
			out = cg
		}
	}
	return out
}
