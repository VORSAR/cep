package expr_test

import (
	"errors"
	"testing"

	"github.com/vorsar/cep/internal/expr"
	"github.com/vorsar/cep/internal/model"
)

// The slots of the pattern `a -> b and not N`, one per step and per absence, in element order.
const (
	slotA = iota
	slotB
	slotN
	noBareName = -1 // a pattern's select: only capture.name resolves
)

// patternScope is that pattern's scope where a bare name reads slot bare.
func patternScope(bare int) scope {
	return scope{captures: map[string]int{"a": slotA, "b": slotB}, bare: bare}
}

// TestTextInvisiblesReadsTheEventItsNameBelongsTo: a bare text_invisibles is the flag of the event its filter tests,
// the plain event or that step's or absence's own, whatever the pattern's other events hold; capture.text_invisibles
// is that capture's flag from anywhere in the rule. In each row exactly one event is flagged.
func TestTextInvisiblesReadsTheEventItsNameBelongsTo(t *testing.T) {
	t.Parallel()
	bare, ofA, ofB := attrRef("text_invisibles"), qualifiedAttrRef("a", "text_invisibles"), qualifiedAttrRef("b", "text_invisibles")
	for _, c := range []struct {
		name    string
		scope   scope
		node    model.Expr
		flagged int
		want    bool
	}{
		{"a plain rule, its event flagged", testScope, bare, 0, true},
		{"a plain rule, another event flagged", testScope, bare, 1, false},
		{"the first step, its event flagged", patternScope(slotA), bare, slotA, true},
		{"the first step, the second's flagged", patternScope(slotA), bare, slotB, false},
		{"the second step, its event flagged", patternScope(slotB), bare, slotB, true},
		{"the second step, the first's flagged", patternScope(slotB), bare, slotA, false},
		{"an absence, its event flagged", patternScope(slotN), bare, slotN, true},
		{"an absence, the first step's flagged", patternScope(slotN), bare, slotA, false},
		{"an absence, the step before it flagged", patternScope(slotN), bare, slotB, false},
		{"a.text_invisibles in the second step, a flagged", patternScope(slotB), ofA, slotA, true},
		{"a.text_invisibles in the second step, b flagged", patternScope(slotB), ofA, slotB, false},
		{"b.text_invisibles in an absence, b flagged", patternScope(slotN), ofB, slotB, true},
		{"b.text_invisibles in an absence, its own flagged", patternScope(slotN), ofB, slotN, false},
		{"b.text_invisibles in a select, b flagged", patternScope(noBareName), ofB, slotB, true},
		{"b.text_invisibles in a select, a flagged", patternScope(noBareName), ofB, slotA, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, err := expr.Build(c.node, c.scope)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			wantBool(t, e, &row{flagged: map[int]bool{c.flagged: true}}, c.want, "text_invisibles")
		})
	}
}

// TestBareTextInvisiblesIsUnknownWhereNoBareNameResolves: in a pattern's select a bare text_invisibles names no event,
// so it is E-NAME-001 at the name, like any other bare name there.
func TestBareTextInvisiblesIsUnknownWhereNoBareNameResolves(t *testing.T) {
	t.Parallel()
	flag := attrRef("text_invisibles")
	flag.Pos.Line, flag.Pos.Col = 4, 12
	negated := not(flag)
	negated.Pos.Line, negated.Pos.Col = 4, 8
	for name, node := range map[string]model.Expr{"alone": flag, "inside not": negated} {
		_, err := expr.Build(node, patternScope(noBareName))
		e, ok := errors.AsType[*expr.Error](err)
		if !ok {
			t.Errorf("%s: Build gave %v; want an *expr.Error", name, err)
			continue
		}
		want := expr.Error{Code: "E-NAME-001", Msg: "unknown attribute text_invisibles", Line: 4, Col: 12,
			Name: "text_invisibles", What: "attribute"}
		if *e != want {
			t.Errorf("%s: got %+v; want %+v", name, *e, want)
		}
	}
}
