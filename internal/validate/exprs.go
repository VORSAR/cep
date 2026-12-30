package validate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// checkExpressions is phase 6: every filter and select item is typed by expr (E-TYPE-001, E-FN-001, E-NAME-001) after
// the checks that must come first (E-TBL-001, a callable's placement, the steps a condition or a chain names); then the
// null lints, the regex pre-scan and the select binding.
func (c *checker) checkExpressions() {
	for _, r := range c.rules() {
		if c.poisoned[r] {
			continue
		}
		sc := c.scopeOf(r)
		slot := 0
		switch r.Body.Kind {
		case model.BodyPattern:
			for i := range r.Body.Pattern.Elements {
				el := &r.Body.Pattern.Elements[i]
				for j := range el.Steps {
					c.filter(&el.Steps[j].Source.Filter, sc.at(slot), false)
					slot++
				}
				if el.Kind == model.ElemAbsence {
					c.filter(&el.Absence.Filter, sc.at(slot), true)
					slot++
				}
			}
			c.selects(r, sc.at(-1))
		default:
			c.filter(&sources(r)[0].Filter, sc, false)
			c.selects(r, sc)
		}
	}
}

func (c *checker) filter(root *model.Expr, sc *scope, inAbsence bool) {
	if root.Kind == "" || c.skipExpr[root] || c.foundPreTypingFinding(root, false, false) ||
		c.readsAheadOfTime(root, sc, inAbsence) {
		return
	}
	e, ok := c.build(root, sc)
	if !ok {
		return
	}
	if e.Type() != event.TBool {
		c.report("E-TYPE-001", root.Pos, "a filter is a boolean expression; this one is %s", e.Type())
		return
	}
	c.nulls(root, sc, inAbsence)
	c.regex(root)
}

// readsAheadOfTime is E-PAT-007 for the first name in a pattern's condition that reads a step which may not have
// happened when the condition is judged; true when it reported. A step's condition is judged on the step's own event,
// so a later step has none yet. An absence's is judged on every event of its stream from the first step on, wherever
// the rule writes the absence, so only the first step is certain to have one. Steps are compared by slot, which an
// absence between two of them does not change. A name no step has is left to build.
func (c *checker) readsAheadOfTime(root *model.Expr, sc *scope, inAbsence bool) bool {
	if len(sc.order) == 0 {
		return false // no step to name
	}
	last := sc.bare // the last slot the condition may read
	if inAbsence {
		last = sc.captures[sc.order[0]]
	}
	var ahead *model.Expr
	walk(root, func(n *model.Expr) {
		if slot, ok := sc.captures[n.Qualifier]; ok && slot > last && ahead == nil {
			ahead = n
		}
	})
	if ahead == nil {
		return false
	}
	c.report("E-PAT-007", ahead.Pos, "%s", aheadText(sc, ahead.Qualifier, inAbsence))
	return true
}

// aheadText is E-PAT-007's message for the condition judged at sc's bare slot, which reads the step named: what may
// not have happened yet, and what the condition may read instead. The first step has none before it, so its text names
// no earlier ones.
func aheadText(sc *scope, named string, inAbsence bool) string {
	first := sc.order[0]
	if inAbsence {
		return fmt.Sprintf(`this "and not" condition uses %s, but an event of %s can arrive before %s happens: use only `+
			"that event and step %s, or keep the values in a table and check them in step %s", named, sc.slots[sc.bare].Name,
			named, first, named)
	}
	own := sc.steps[sc.bare]
	text := fmt.Sprintf("step %s's condition uses %s, which may not have happened yet: use only step %s", own, named, own)
	if sc.bare != sc.captures[first] {
		text += " and the steps before it"
	}
	return text
}

// foundPreTypingFinding reports the findings that must precede typing; true when it found one, so Build is skipped. The
// node is checked before its arguments, the arguments in order, and the first finding stops the walk.
func (c *checker) foundPreTypingFinding(n *model.Expr, aggregatesAllowed, patternOnlyAllowed bool) bool {
	if c.placement(n, aggregatesAllowed, patternOnlyAllowed) {
		return true
	}
	for i := range n.Args {
		if c.foundPreTypingFinding(&n.Args[i], aggregatesAllowed, patternOnlyAllowed) {
			return true
		}
	}
	return false
}

// placement checks the node itself: an `in` against a single-column key, a text operator against a one-column
// table, a callable where it may be called; true when it reported.
func (c *checker) placement(n *model.Expr, aggregatesAllowed, patternOnlyAllowed bool) bool {
	switch n.Kind {
	case model.ExprIn:
		return c.singleColumnKey(n)
	case model.ExprText:
		return c.oneColumnTable(n)
	case model.ExprCall:
		return c.callPlacement(n, aggregatesAllowed, patternOnlyAllowed)
	default:
		return false
	}
}

// singleColumnKey is E-TBL-001 for an `in` against a table whose primary key has more than one column.
func (c *checker) singleColumnKey(n *model.Expr) bool {
	if t := c.tables[n.Table]; t != nil && len(t.PrimaryKey) > 1 {
		c.report("E-TBL-001", n.TablePos, "%s has a %d-column primary key; `in` compares against a single-column key",
			t.Name, len(t.PrimaryKey))
		return true
	}
	return false
}

// oneColumnTable is E-TBL-001 for a text operator whose set operand names a table of more than one column.
func (c *checker) oneColumnTable(n *model.Expr) bool {
	if t := c.tables[n.Operand.Table]; t != nil && len(t.Attrs) > 1 {
		c.report("E-TBL-001", n.Operand.Pos, "%s has %d columns; %s takes a one-column table", t.Name, len(t.Attrs), n.Op)
		return true
	}
	return false
}

// callPlacement is E-FN-001 for an aggregate outside a window rule's select (count false) or a pattern-only
// function outside a pattern rule's select (chain false).
func (c *checker) callPlacement(n *model.Expr, aggregatesAllowed, patternOnlyAllowed bool) bool {
	full := callName(n)
	if d, ok := c.reg.Lookup(full); ok {
		if d.Kind == expr.Aggregate && !aggregatesAllowed {
			c.report("E-FN-001", n.Pos, "%s() is an aggregate: it belongs in a window rule's select", full)
			return true
		}
		if d.Kind == expr.PatternOnly && !patternOnlyAllowed {
			c.report("E-FN-001", n.Pos, "%s() belongs in a pattern rule's select", full)
			return true
		}
	}
	return false
}

// callName is a call's registry name: "namespace:name", or the bare name when it has no namespace.
func callName(n *model.Expr) string {
	full := n.Name
	if n.Namespace != "" {
		full = n.Namespace + ":" + n.Name
	}
	return full
}

// build types one root through expr, reporting its one error.
func (c *checker) build(root *model.Expr, sc *scope) (expr.Expr, bool) {
	e, err := c.reg.Build(*root, sc)
	if err == nil {
		return e, true
	}
	c.buildError(root, sc, err)
	return nil, false
}

// buildError reports Build's error: one without a code as E-TYPE-001 at the root, a code other than E-NAME-001 as
// it is, else the capture hint if it applies, else the unknown name with its candidates.
func (c *checker) buildError(root *model.Expr, sc *scope, err error) {
	var xe *expr.Error
	if !errors.As(err, &xe) {
		c.report("E-TYPE-001", root.Pos, "%v", err)
		return
	}
	at := model.Pos{Line: xe.Line, Col: xe.Col}
	if xe.Code != "E-NAME-001" {
		c.report(xe.Code, at, "%s", xe.Msg)
		return
	}
	if c.captureHint(xe, sc, at) {
		return
	}
	c.unknown(at, xe.What, xe.Name, c.nameCandidates(xe, sc))
}

// captureHint is E-NAME-001 for an unknown bare attribute in a pattern select that a capture has, naming that
// capture; true when it reported.
func (c *checker) captureHint(xe *expr.Error, sc *scope, at model.Pos) bool {
	if xe.What != "attribute" {
		return false
	}
	if _, _, found := strings.Cut(xe.Name, "."); !found && sc.bare < 0 {
		// A bare name in a pattern select: the capture that has it, if one does; every capture has the engine's flag.
		for _, cname := range sc.order {
			if xe.Name == event.InvisiblesAttr || attrOf(sc.slots[sc.captures[cname]], xe.Name) != nil {
				c.report("E-NAME-001", at, "unknown attribute %s; a pattern select names a capture's: did you mean %s.%s?",
					xe.Name, cname, xe.Name)
				return true
			}
		}
	}
	return false
}

// nameCandidates is the names an unknown name of xe's kind is matched against: the attributes in scope (a
// qualified name's own qualifier's), the functions, the tables or the captures.
func (c *checker) nameCandidates(xe *expr.Error, sc *scope) []string {
	switch xe.What {
	case "attribute":
		qualifier, _, found := strings.Cut(xe.Name, ".")
		if !found {
			qualifier = ""
		}
		return sc.candidates(qualifier)
	case "function":
		return c.reg.Names()
	case "table":
		return tableNames(c.app.Tables)
	case "capture":
		return sc.order
	default:
		return nil
	}
}

func isAttr(n model.Expr) bool { return n.Kind == model.ExprAttr || n.Kind == model.ExprRaw }

func dotted(n model.Expr) string {
	if n.Qualifier != "" {
		return n.Qualifier + "." + n.Name
	}
	return n.Name
}

func walk(n *model.Expr, f func(*model.Expr)) {
	f(n)
	for i := range n.Args {
		walk(&n.Args[i], f)
	}
}
