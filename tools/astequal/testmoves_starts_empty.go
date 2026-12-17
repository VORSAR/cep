package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
)

// Production code often takes a default when it is given no text: if name == "" { name = "cep.yaml" }. A test that
// gives it a text never runs that branch, so what the branch gives or opens is no part of the test.

// mayBeEmpty reports whether the text s may be empty. What is found to be is kept; what is not is asked again until a
// whole pass finds nothing new, as a pass takes each value it is in the middle of judging for one that is not.
func (r *placeReader) mayBeEmpty(s textSource) bool {
	if r.judging != nil {
		return r.judgeEmpty(s)
	}
	defer func() { r.judging = nil }()
	for {
		known := len(r.empties)
		r.judging = map[startKey]bool{}
		if r.judgeEmpty(s) || len(r.empties) == known {
			return r.empties[emptyKey(s)]
		}
	}
}

// emptyKey is the source s in r.empties: whether more follows it does not matter.
func emptyKey(s textSource) startKey {
	return startKey{nil, s.expr, s.at, s.result, s.keys, false, s.yields, s.first}
}

// judgeEmpty is one pass of mayBeEmpty.
func (r *placeReader) judgeEmpty(s textSource) bool {
	key := emptyKey(s)
	if r.empties[key] || r.judging[key] {
		return r.empties[key]
	}
	r.judging[key] = true
	if r.isEmpty(s) {
		r.empties[key] = true
	}
	return r.empties[key]
}

// isEmpty judges the text of s by what it is made of.
func (r *placeReader) isEmpty(s textSource) bool {
	if s.expr == nil {
		return true
	}
	if text, isConst := constantText(s.code.info, s.expr); isConst {
		return text == ""
	}
	switch x := ast.Unparen(s.expr).(type) {
	case *ast.BinaryExpr:
		return r.areEmpty(s, x.X, x.Y)
	case *ast.CallExpr:
		if empty, judged := r.isEmptyResult(s, x); judged {
			return empty
		}
	case *ast.IndexExpr, *ast.SliceExpr, *ast.TypeAssertExpr, *ast.UnaryExpr: // what is not there is empty
		return true
	}
	next, known := r.sources(s)
	return !known || slices.ContainsFunc(next, r.mayBeEmpty)
}

// isEmptyResult is isEmpty for the functions of libraries that make a text of others; judged is false for another
// function, whose sources say it.
func (r *placeReader) isEmptyResult(s textSource, call *ast.CallExpr) (empty, judged bool) {
	name := fullName(callee(s.code.info, call))
	switch {
	case slices.Contains(settled, name), slices.Contains(neverEmpty, name), isFilledFormat(s, call, name):
		return false, true
	case name == "path.Join", name == "path/filepath.Join", name == "cmp.Or":
		return r.areEmpty(s, call.Args...), true
	case strings.HasPrefix(name, "strings."), isBuiltinCall(s.code.info, call, "make"): // trimmed, or a new list's
		return true, true
	}
	return false, false
}

// areEmpty reports whether the parts of s may all be empty.
func (r *placeReader) areEmpty(s textSource, parts ...ast.Expr) bool {
	return !slices.ContainsFunc(parts, func(e ast.Expr) bool { return !r.mayBeEmpty(s.as(e)[0]) })
}

// neverEmpty are the functions of libraries, beside the settled ones, that make a dot of an empty path.
var neverEmpty = []string{"path.Base", "path.Clean", "path.Dir", "path/filepath.Base", "path/filepath.Clean",
	"path/filepath.Dir"}

// formatVerb is a verb of a format.
var formatVerb = regexp.MustCompile(`%[-+# 0]*[\d.]*[a-zA-Z]`)

// isFilledFormat reports a call of fmt.Sprintf whose format holds text beside its verbs.
func isFilledFormat(s textSource, call *ast.CallExpr, name string) bool {
	if name != "fmt.Sprintf" {
		return false
	}
	format, isConst := constantText(s.code.info, call.Args[0])
	return isConst && formatVerb.ReplaceAllString(format, "") != ""
}

// firstOf are the sources of the first of the values that is not empty.
func (r *placeReader) firstOf(s textSource, values []ast.Expr) []textSource {
	var next []textSource
	for i, e := range values {
		one := s.as(e)
		one[0].joined = s.joined && i == len(values)-1
		next = append(next, one...)
		if !r.mayBeEmpty(one[0]) {
			break
		}
	}
	return next
}

// firstOfList are the sources of the first text of the list that the append makes: the list it adds to, and what it
// adds when that may hold none.
func (r *placeReader) firstOfList(s textSource, call *ast.CallExpr) []textSource {
	next := s.as(call.Args[0])
	if len(call.Args) > 1 && r.mayHoldNone(next[0], map[startKey]bool{}) {
		next = append(next, s.as(call.Args[1])...)
	}
	return next
}

// mayHoldNone reports whether the list s may have no element; seen are the lists asked about before.
func (r *placeReader) mayHoldNone(s textSource, seen map[startKey]bool) bool {
	if s.expr == nil || seen[emptyKey(s)] {
		return s.expr == nil
	}
	seen[emptyKey(s)] = true
	switch x := ast.Unparen(s.expr).(type) {
	case *ast.CompositeLit:
		return len(x.Elts) == 0
	case *ast.CallExpr:
		if isBuiltinCall(s.code.info, x, "append") && (len(x.Args) == 1 || x.Ellipsis.IsValid()) {
			return r.mayHoldNone(s.as(x.Args[0])[0], seen)
		}
		return !isBuiltinCall(s.code.info, x, "append")
	}
	if namedVar(s.code.info, s.expr) == nil {
		return true
	}
	next, known := r.variableSources(s)
	return !known || slices.ContainsFunc(next, func(n textSource) bool { return r.mayHoldNone(n, seen) })
}

// leavesEmpty reports whether one of the values given to a variable, but for a text joined to it, may be empty.
func (r *placeReader) leavesEmpty(gives []givenSource) bool {
	return slices.ContainsFunc(gives, func(g givenSource) bool {
		return !g.added && r.mayRunAt(g.code, g.at) && r.mayBeEmpty(g.textSource)
	})
}

// mayRunAt reports whether the code may run the node n: no condition around or before it asks for an empty text where
// the text never is.
func (r *placeReader) mayRunAt(rc reachedCode, n ast.Node) bool {
	for at := n; rc.parents[at] != nil; at = rc.parents[at] {
		skipped := false
		switch around := rc.parents[at].(type) {
		case *ast.IfStmt:
			skipped = at == around.Body && r.never(rc, around.Cond, true) ||
				at == around.Else && r.never(rc, around.Cond, false)
		case *ast.CaseClause:
			skipped = r.neverChosen(rc, around, at) || r.isLeftBefore(rc, around.Body, at)
		case *ast.BlockStmt:
			skipped = r.isLeftBefore(rc, around.List, at)
		}
		if skipped {
			return false
		}
	}
	return true
}

// neverChosen reports a statement of a switch's case that asks for an empty text where the text never is.
func (r *placeReader) neverChosen(rc reachedCode, clause *ast.CaseClause, at ast.Node) bool {
	if e, isExpr := at.(ast.Expr); len(clause.List) == 0 || isExpr && slices.Contains(clause.List, e) {
		return false
	}
	sw, isSwitch := rc.parents[rc.parents[clause]].(*ast.SwitchStmt)
	return isSwitch && !slices.ContainsFunc(clause.List, func(e ast.Expr) bool {
		if sw.Tag == nil {
			return !r.never(rc, e, true)
		}
		text, isConst := constantText(rc.info, e)
		return !isConst || text != "" || r.emptyAt(rc, sw.Tag)
	})
}

// isLeftBefore reports whether the statements return, or leave their loop, before the one that is at: an if among
// those before it does when its text is not empty, and it never is.
func (r *placeReader) isLeftBefore(rc reachedCode, stmts []ast.Stmt, at ast.Node) bool {
	for _, stmt := range stmts {
		if stmt == at {
			return false
		}
		if cond, isIf := stmt.(*ast.IfStmt); isIf && cond.Else == nil && leaves(cond.Body) && r.never(rc, cond.Cond, false) {
			return true
		}
	}
	return false
}

// leaves reports a block that ends in a return, or in a jump out of the statements around it.
func leaves(block *ast.BlockStmt) bool {
	if len(block.List) == 0 {
		return false
	}
	switch last := block.List[len(block.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return last.Tok == token.BREAK || last.Tok == token.CONTINUE
	}
	return false
}

// never reports a condition that never has the value is, as it compares with the empty text one that never is empty.
func (r *placeReader) never(rc reachedCode, cond ast.Expr, is bool) bool {
	switch x := ast.Unparen(cond).(type) {
	case *ast.UnaryExpr:
		return x.Op == token.NOT && r.never(rc, x.X, !is)
	case *ast.BinaryExpr:
		if text := comparedWithEmpty(rc.info, x); text != nil {
			return (x.Op == token.EQL) == is && !r.emptyAt(rc, text)
		}
		return r.neverBoth(rc, x, is)
	}
	return false
}

// neverBoth is never for a condition of two, which && makes true only when both are, and || false only when neither is.
func (r *placeReader) neverBoth(rc reachedCode, x *ast.BinaryExpr, is bool) bool {
	left, right := r.never(rc, x.X, is), r.never(rc, x.Y, is)
	if x.Op == token.LAND && is || x.Op == token.LOR && !is {
		return left || right
	}
	return left && right
}

// emptyAt reports whether the text e of the code may be empty.
func (r *placeReader) emptyAt(rc reachedCode, e ast.Expr) bool {
	return r.mayBeEmpty(textSource{code: rc, expr: e, result: anyResult})
}

// comparedWithEmpty is the text that the comparison compares with the empty text, with == or !=, or whose length it
// compares with 0, with > too; nil for another comparison.
func comparedWithEmpty(info *types.Info, x *ast.BinaryExpr) ast.Expr {
	switch x.Op {
	case token.EQL, token.NEQ:
		for _, pair := range [][2]ast.Expr{{x.X, x.Y}, {x.Y, x.X}} {
			if text, isConst := constantText(info, pair[1]); isConst && text == "" {
				return pair[0]
			}
		}
	case token.GTR:
	default:
		return nil
	}
	return textOfLength(info, x.X, x.Y)
}

// textOfLength is the text whose length e is, when it is compared with 0; nil for another value.
func textOfLength(info *types.Info, e, with ast.Expr) ast.Expr {
	call, isCall := ast.Unparen(e).(*ast.CallExpr)
	if !isCall || !isBuiltinCall(info, call, "len") || !isTextType(info.TypeOf(call.Args[0])) || !isZero(info, with) {
		return nil
	}
	return call.Args[0]
}
