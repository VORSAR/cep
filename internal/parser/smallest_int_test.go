package parser_test

// The smallest int, -9223372036854775808, is an in-range int64 and a writable literal: a minus sign written directly
// before an integer literal belongs to it where the number fits only with its sign, so the lowering does not read
// 9223372036854775808 alone, which is outside int64 (E-TYPE-001 "integer 9223372036854775808 is out of range"). A
// param default takes a signed literal and no expression, so it has no other way to write the value. The sign binds
// so in a param default and in an expression alike; the grammar is unchanged. The guards around the writable literal:
// nothing else the lowering refused becomes writable, and a negated literal that fits on its own keeps its form.

import (
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/parser"
)

// TestTheSmallestIntIsAWritableLiteral: a param default of -9223372036854775808 lowers to math.MinInt64, and
// the same literal in a select lowers without error.
func TestTheSmallestIntIsAWritableLiteral(t *testing.T) {
	t.Run("param default", func(t *testing.T) {
		res, err := parser.Parse("ox-param.cep", "language cep/0.1;\nparam N int = -9223372036854775808;\n")
		if err != nil {
			t.Fatalf("Parse: %v; want the smallest int64, which is in range, accepted", err)
		}
		if got := res.App.Params[0].Default.Int; got != math.MinInt64 {
			t.Fatalf("default %d; want %d", got, int64(math.MinInt64))
		}
	})
	t.Run("select literal", func(t *testing.T) {
		src := "language cep/0.1;\n" +
			"stream S (n int, ts timestamp) time ts watermark bounded 1 min;\n" +
			"stream O (n int, ts timestamp);\n" +
			"rule R intent 'The smallest int.' from S select -9223372036854775808 as n insert into O;\n"
		if _, err := parser.Parse("ox-select.cep", src); err != nil {
			t.Fatalf("Parse: %v; want the smallest int64, which is in range, accepted", err)
		}
	})
}

func ruleSelecting(sel string) string {
	return "language cep/0.1;\n" +
		"stream S (n int, ts timestamp) time ts watermark bounded 1 min;\n" +
		"stream O (n int, ts timestamp);\n" +
		"rule R intent 'A literal.' from S select " + sel + " as n insert into O;\n"
}

// TestTheSmallestIntIsWrittenWithItsSignOnly: one past the smallest int, the smallest int's digits in brackets or
// after a binary minus, are still E-TYPE-001; the smallest int lowers to one literal; `-5` keeps its form.
func TestTheSmallestIntIsWrittenWithItsSignOnly(t *testing.T) {
	refused := map[string]string{
		"param one past":         "language cep/0.1;\nparam N int = -9223372036854775809;\n",
		"select one past":        ruleSelecting("-9223372036854775809"),
		"select in brackets":     ruleSelecting("-(9223372036854775808)"),
		"select binary minus":    ruleSelecting("0 - 9223372036854775808"),
		"select the bare digits": ruleSelecting("9223372036854775808"),
	}
	for name, src := range refused {
		t.Run(name, func(t *testing.T) {
			if _, err := parser.Parse("mi.cep", src); err == nil || !strings.Contains(err.Error(), "E-TYPE-001") {
				t.Fatalf("Parse: %v; want E-TYPE-001 (out of range)", err)
			}
		})
	}
	t.Run("the smallest int is one literal", func(t *testing.T) {
		res, err := parser.Parse("mi.cep", ruleSelecting("-9223372036854775808"))
		if err != nil {
			t.Fatal(err)
		}
		got := res.App.Rules[0].Select[0].Expr
		if got.Kind != model.ExprLiteral || got.Lit.Kind != model.LitInt || got.Lit.Int != math.MinInt64 {
			t.Fatalf("select item %+v; want the int literal %d", got, int64(math.MinInt64))
		}
	})
	t.Run("a negated literal that fits keeps its form", func(t *testing.T) {
		res, err := parser.Parse("mi.cep", ruleSelecting("-5"))
		if err != nil {
			t.Fatal(err)
		}
		if got := res.App.Rules[0].Select[0].Expr; got.Kind != model.ExprNeg {
			t.Fatalf("select item %+v; want unary minus over 5, as before", got)
		}
	})
}
