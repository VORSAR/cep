package parser

import "github.com/vorsar/cep/internal/model"

// maxParts is how many parts one expression may have (SPEC §2.5): far more than a condition a person writes, and far
// fewer than any stack holds.
const maxParts = 1000

// wholeExpr lowers one whole expression, a filter or a select item, and counts its parts: one, and one more for each
// operator that joins two of them.
//
// Every such operator makes the model's tree one level deeper, since a chain folds to the left. What walks the tree,
// the checks and the compiled expressions among them, calls itself once per level, and a goroutine's stack that
// overflows ends the process, which nothing can recover from. The grammar reads a chain in a loop, so the lowering,
// which holds it as a list and alone makes the tree, is where the count is exact and still in time. It is the whole
// expression's: chains in brackets, in calls and in each other add up along one path of the tree.
func (l *lowerer) wholeExpr(e *Expr) model.Expr {
	l.parts = 1
	return l.expr(e)
}

// joins counts the part that starts at pos and that an operator joins to the ones before it, and reports whether the
// expression may have it. Past the limit it fails the lowering, and the chain ends there, so no tree grows deeper.
func (l *lowerer) joins(pos Position) bool {
	l.parts++
	if l.parts <= maxParts {
		return true
	}
	l.fail("E-SYN-006", pos, "one part too many: an expression has at most %d, joined by and, or, +, -, *, / and %%; "+
		"a long list of values belongs in a table", maxParts)
	return false
}
