package validate

import (
	"slices"
	"strings"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// nulls: a comparison over a schema-optional attribute is false when it is null (SEMANTICS §1.1). Inside an
// absence that inverts the detection, so every comparison is E-NULL-001; elsewhere `!=`, `in` and `not in` are
// the lint E-NULL-002. An element's attribute the filter tests with `is [not] null` is handled; one wrapped in
// coalesce is no direct operand.
func (c *checker) nulls(root *model.Expr, sc *scope, inAbsence bool) {
	handled := nullTested(root, sc)
	walk(root, func(n *model.Expr) {
		if !nullBlind(n, inAbsence) {
			return
		}
		c.nullFinding(n, optionalOperands(n, sc, handled), inAbsence)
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

// nullBlind says whether a null operand makes n false unseen: membership always; a comparison inside an absence, or
// `!=` anywhere.
func nullBlind(n *model.Expr, inAbsence bool) bool {
	return n.Kind == model.ExprIn || (n.Kind == model.ExprCompare && (inAbsence || n.Op == "!="))
}

// optionalOperands names, in argument order, n's direct attribute operands that are optional and not handled.
func optionalOperands(n *model.Expr, sc *scope, handled map[elementAttr]bool) []string {
	var offenders []string
	for i := range n.Args {
		if !isAttr(n.Args[i]) {
			continue
		}
		if a, ok := elementAttrOf(&n.Args[i], sc); ok && a.decl.Optional && !handled[a] {
			offenders = append(offenders, dotted(n.Args[i]))
		}
	}
	return offenders
}

// nullFinding reports n's offenders, if any: E-NULL-001 inside an absence, else the lint E-NULL-002.
func (c *checker) nullFinding(n *model.Expr, offenders []string, inAbsence bool) {
	switch {
	case len(offenders) == 0:
	case inAbsence:
		c.report("E-NULL-001", n.Pos, "comparison over the optional attribute %s inside an absence: a null makes it "+
			"false, so the absence would fire; wrap it in coalesce(...) or test `is null` explicitly", strings.Join(offenders,
			", "))
	default:
		c.report("E-NULL-002", n.Pos, "%s is optional, and `%s` is false when it is null; wrap it in coalesce(...) "+
			"or test `is null` explicitly", strings.Join(offenders, ", "), opName(n))
	}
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

// mayBeNull says whether n can evaluate to null (SEMANTICS §1.1), conservatively: an optional
// attribute (a capture's too) can; arithmetic, negation and a function call follow the function's own null rule in
// expr's registry (null in, null out by default); a literal, a param, a comparison, membership, a text operator, the
// boolean operators and `is [not] null` never can, being two-valued.
func (c *checker) mayBeNull(n *model.Expr, sc *scope, r *model.Rule) bool {
	switch n.Kind {
	case model.ExprLiteral:
		return n.Lit.Kind == model.LitNull
	case model.ExprAttr, model.ExprRaw:
		return attrMayBeNull(n, sc, r)
	case model.ExprNeg, model.ExprArith:
		return c.anyMayBeNull(n.Args, sc, r)
	case model.ExprNot, model.ExprAnd, model.ExprOr, model.ExprCompare, model.ExprIsNull, model.ExprIn, model.ExprText:
		return false
	case model.ExprCall:
		return c.callMayBeNull(n, sc, r)
	}
	return true
}

// attrMayBeNull: an attribute can be null when it is optional and not the rule's own partition key; the engine's
// text_invisibles never is, and one that does not resolve is taken to be.
func attrMayBeNull(n *model.Expr, sc *scope, r *model.Rule) bool {
	if n.Kind == model.ExprAttr && n.Name == event.InvisiblesAttr {
		return false // the engine's flag: a non-optional bool, declared or not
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

// anyMayBeNull says whether any of args can be null.
func (c *checker) anyMayBeNull(args []model.Expr, sc *scope, r *model.Rule) bool {
	return slices.ContainsFunc(args, func(x model.Expr) bool { return c.mayBeNull(&x, sc, r) })
}

// callMayBeNull follows the function's own null rule in expr's registry: never null, null only when every argument
// is, the branches' arguments only (the first, the condition, left out), or null when any argument is.
func (c *checker) callMayBeNull(n *model.Expr, sc *scope, r *model.Rule) bool {
	name := callName(n)
	d, _ := c.reg.Lookup(name)
	args := n.Args
	switch d.Null {
	case expr.NullNever:
		return false
	case expr.NullIfAll:
		return !slices.ContainsFunc(args, func(x model.Expr) bool { return !c.mayBeNull(&x, sc, r) })
	case expr.NullIfBranch:
		args = args[1:]
	}
	return slices.ContainsFunc(args, func(x model.Expr) bool { return c.mayBeNull(&x, sc, r) })
}

// selectItemText names a select item in a message: its dotted name when it is an attribute, else "the select item".
func selectItemText(n model.Expr) string {
	if isAttr(n) {
		return dotted(n)
	}
	return "the select item"
}
