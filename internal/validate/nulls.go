package validate

import (
	"slices"
	"strings"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// nulls: a comparison, a membership test or a text operator with a null operand is false (SEMANTICS §1.1). Inside an
// absence that inverts the detection, so every operand that can be null there is E-NULL-001, and so is a yes/no value
// that can be; elsewhere an optional attribute that is the direct operand of `!=`, `in` or `not in` is the lint
// E-NULL-002. An element's attribute the filter tests with `is [not] null` is handled, and counts as never null.
func (c *checker) nulls(root *model.Expr, sc *scope, inAbsence bool) {
	handled := nullTested(root, sc)
	unhandled := func(n *model.Expr) bool {
		a, ok := elementAttrOf(n, sc)
		return ok && a.decl.Optional && !handled[a] && !isInvisiblesFlag(n)
	}
	if inAbsence {
		c.absenceNulls(root, unhandled)
		return
	}
	walk(root, func(n *model.Expr) {
		if n.Kind == model.ExprIn || (n.Kind == model.ExprCompare && n.Op == "!=") {
			c.nullBlindFinding(n, directOperands(n, unhandled))
		}
	})
}

// absenceNulls reports each place of an absence's filter where a null changes what the filter says of an event: an
// operator over an operand that can be null, and a value that can be null where a yes/no is expected, which is the
// whole filter, an operand of and, or and not, and the condition of a call that chooses between branches. One place
// gives one finding: a comparison is never null itself, so `flag == true` is reported as the comparison alone.
func (c *checker) absenceNulls(root *model.Expr, nullable attrNullability) {
	c.yesNoNull(root, nullable)
	walk(root, func(n *model.Expr) {
		switch n.Kind {
		case model.ExprCompare, model.ExprIn, model.ExprText:
			c.operandNull(n, nullable)
		case model.ExprAnd, model.ExprOr, model.ExprNot:
			for i := range n.Args {
				c.yesNoNull(&n.Args[i], nullable)
			}
		case model.ExprCall:
			if c.callNullRule(n) == expr.NullIfBranch {
				c.conditionNull(callName(n), &n.Args[0], nullable)
			}
		}
	})
}

// elementAttr is one attribute of one element: two elements that read one stream share the attribute's declaration, and
// a null in one's event says nothing about the other's.
type elementAttr struct {
	slot int
	decl *model.Attr
}

// elementAttrOf resolves an attribute reference to its element and declaration; false when it names none.
func elementAttrOf(n *model.Expr, sc *scope) (elementAttr, bool) {
	slot, _, _, ok := sc.Attr(n.Qualifier, n.Name)
	return elementAttr{slot: slot, decl: sc.attr(n)}, ok
}

// nullTested is the attributes root tests with `is [not] null`, complete before any comparison is judged.
func nullTested(root *model.Expr, sc *scope) map[elementAttr]bool {
	handled := map[elementAttr]bool{}
	walk(root, func(n *model.Expr) {
		if n.Kind == model.ExprIsNull && isAttr(n.Args[0]) {
			if a, ok := elementAttrOf(&n.Args[0], sc); ok {
				handled[a] = true
			}
		}
	})
	return handled
}

// directOperands names, in argument order, the attributes that are n's operands themselves and can be null.
func directOperands(n *model.Expr, nullable attrNullability) []string {
	var names []string
	for i := range n.Args {
		if isAttr(n.Args[i]) && nullable(&n.Args[i]) {
			names = append(names, dotted(n.Args[i]))
		}
	}
	return names
}

// nullBlindFinding is the lint E-NULL-002 over n's offenders, if any.
func (c *checker) nullBlindFinding(n *model.Expr, offenders []string) {
	switch {
	case len(offenders) == 0:
	default:
		c.report("E-NULL-002", n.Pos, "%s is optional, and `%s` is false when it is null; wrap it in coalesce(...) "+
			"or test `is null` explicitly", strings.Join(offenders, ", "), opName(n))
	}
}

// operandNull is E-NULL-001 for a comparison, a membership test or a text operator with an operand that can be null.
func (c *checker) operandNull(n *model.Expr, nullable attrNullability) {
	attrs := c.nullableFrom(n.Args, nullable)
	switch {
	case attrs == "":
	case n.Kind == model.ExprText:
		c.report("E-NULL-001", n.Pos, "text operator %s over the optional attribute %s inside an absence: a null makes it "+
			"false, so the absence would fire; wrap it in coalesce(...) or test `is null` explicitly", n.Op, attrs)
	default:
		c.report("E-NULL-001", n.Pos, "comparison over the optional attribute %s inside an absence: a null makes it "+
			"false, so the absence would fire; wrap it in coalesce(...) or test `is null` explicitly", attrs)
	}
}

// yesNoNull is E-NULL-001 for a value that can be null where and, or, not or the filter itself reads a yes/no: they
// take a null as no.
func (c *checker) yesNoNull(n *model.Expr, nullable attrNullability) {
	if attrs := c.nullableFrom([]model.Expr{*n}, nullable); attrs != "" {
		c.report("E-NULL-001", n.Pos, "yes/no value over the optional attribute %s inside an absence: a missing value "+
			"counts as no, which can change the detection either way (under `not` it defeats the absence and hides the "+
			"alert); wrap it in coalesce(x, false) or coalesce(x, true), or test `is null` explicitly", attrs)
	}
}

// conditionNull is E-NULL-001 for cond, the condition of the function call, when it can be null. A null condition is
// not read as no: it is an expression error, which drops the event for the rule.
func (c *checker) conditionNull(call string, cond *model.Expr, nullable attrNullability) {
	if attrs := c.nullableFrom([]model.Expr{*cond}, nullable); attrs != "" {
		c.report("E-NULL-001", cond.Pos, "condition of %s over the optional attribute %s inside an absence: a null there "+
			"is an expression error, so the event does not count and the absence would fire; wrap it in coalesce(x, false) "+
			"or coalesce(x, true), or test `is null` explicitly", call, attrs)
	}
}

// nullableFrom names the attributes that make any of args able to be null, in argument order and each once, joined
// for a message; empty when none can be.
func (c *checker) nullableFrom(args []model.Expr, nullable attrNullability) string {
	sources, _ := c.argNullSources(args, nullable)
	var names []string
	for _, n := range sources {
		if name := dotted(*n); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func opName(n *model.Expr) string {
	switch {
	case n.Kind == model.ExprIn && n.Negated:
		return "not in"
	case n.Kind == model.ExprIn:
		return "in"
	}
	return n.Op
}

// mayBeNull says whether n can evaluate to null where the rule r runs.
func (c *checker) mayBeNull(n *model.Expr, sc *scope, r *model.Rule) bool {
	_, null := c.nullSources(n, func(a *model.Expr) bool { return attrMayBeNull(a, sc, r) })
	return null
}

// attrNullability says whether an attribute reference can be null.
type attrNullability func(*model.Expr) bool

// nullSources says whether n can evaluate to null (SEMANTICS §1.1), conservatively, and gives the attribute references
// that make it so, in argument order: an attribute nullable says can be null (a capture's too); arithmetic, negation
// and a function call follow the function's own null rule in expr's registry (null in, null out by default); a
// literal, a param, a comparison, membership, a text operator, the boolean operators and `is [not] null` never can,
// being two-valued.
func (c *checker) nullSources(n *model.Expr, nullable attrNullability) (sources []*model.Expr, null bool) {
	switch n.Kind {
	case model.ExprLiteral:
		return nil, n.Lit.Kind == model.LitNull
	case model.ExprAttr, model.ExprRaw:
		if !nullable(n) {
			return nil, false
		}
		return []*model.Expr{n}, true
	case model.ExprNeg, model.ExprArith:
		sources, count := c.argNullSources(n.Args, nullable)
		return sources, count > 0
	case model.ExprNot, model.ExprAnd, model.ExprOr, model.ExprCompare, model.ExprIsNull, model.ExprIn, model.ExprText:
		return nil, false
	case model.ExprCall:
		return c.callNullSources(n, nullable)
	}
	return nil, true
}

// argNullSources gives the null sources of each of args that can be null, in argument order, and how many can.
func (c *checker) argNullSources(args []model.Expr, nullable attrNullability) (sources []*model.Expr, count int) {
	for i := range args {
		if of, null := c.nullSources(&args[i], nullable); null {
			sources = append(sources, of...)
			count++
		}
	}
	return sources, count
}

// callNullSources follows the function's own null rule in expr's registry: never null, null only when every argument
// is, the branches' arguments only (the first, the condition, left out), or null when any argument is.
func (c *checker) callNullSources(n *model.Expr, nullable attrNullability) (sources []*model.Expr, null bool) {
	args, atLeast := n.Args, 1
	switch c.callNullRule(n) {
	case expr.NullNever:
		return nil, false
	case expr.NullIfAll:
		atLeast = len(args)
	case expr.NullIfBranch:
		args = args[1:]
	}
	sources, count := c.argNullSources(args, nullable)
	if count < atLeast {
		return nil, false
	}
	return sources, true
}

// callNullRule is the null rule of the function n calls; null in, null out for one the registry does not hold.
func (c *checker) callNullRule(n *model.Expr) expr.NullRule {
	d, _ := c.reg.Lookup(callName(n))
	return d.Null
}

// isInvisiblesFlag: n reads the engine's text_invisibles, which is never null, whatever the stream declares; raw() of
// that name reads the declared attribute.
func isInvisiblesFlag(n *model.Expr) bool {
	return n.Kind == model.ExprAttr && n.Name == event.InvisiblesAttr
}

// attrMayBeNull: an attribute can be null when it is optional and not the rule's own partition key; the engine's
// text_invisibles never is, and one that does not resolve is taken to be.
func attrMayBeNull(n *model.Expr, sc *scope, r *model.Rule) bool {
	if isInvisiblesFlag(n) {
		return false
	}
	slot, i, _, ok := sc.Attr(n.Qualifier, n.Name)
	if !ok {
		return true
	}
	st := sc.slots[slot]
	if !st.Attrs[i].Optional {
		return false
	}
	// A rule's own partition key is never null where the rule runs: a null key never reaches it (SEMANTICS §1.1,
	// §9).
	return !slices.ContainsFunc(r.Partition.Keys, func(k model.PartitionKey) bool {
		return k.Stream == st.Name && k.Has(
			n.Name)
	})
}

// selectItemText names a select item in a message: its dotted name when it is an attribute, else "the select item".
func selectItemText(n model.Expr) string {
	if isAttr(n) {
		return dotted(n)
	}
	return "the select item"
}
