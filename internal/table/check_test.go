package table_test

import (
	"math"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/table"
)

// TestCheckRefusesWhatUpsertRefusesAndChangesNothing: for each kind of row Upsert and Load refuse, Check returns
// their error word for word, naming the first refused row; and no Check, refusing or accepting, publishes a Version.
func TestCheckRefusesWhatUpsertRefusesAndChangesNothing(t *testing.T) {
	t.Parallel()
	// Checks(id optional string, n int, x optional float, meta optional object) primary key (id): New accepts an
	// optional key column, and a write refuses its null; n is a column that is not optional.
	attrs := []event.Attr{
		{Name: "id", Type: event.TString, Optional: true},
		{Name: "n", Type: event.TInt},
		{Name: "x", Type: event.TFloat, Optional: true},
		{Name: "meta", Type: event.TObject, Optional: true},
	}
	clean := func(id string) []event.Value { return row(strv(id), intv(1), null(event.TFloat), obj(`{"a":1}`)) }
	newChecks := func(t *testing.T) *table.Table {
		t.Helper()
		tb := newTable(t, "Checks", attrs, "id")
		mustOK(t, tb.Upsert(rows(clean("seed"))))
		return tb
	}
	writes := []struct {
		name  string
		write func(*table.Table, [][]event.Value) error
	}{
		{"Upsert", (*table.Table).Upsert},
		{"Load", (*table.Table).Load},
	}

	// Each refused row sits at index 1, after a clean row and before a row with no values, which is refused in other
	// words: the error must name the first refused row. Each wanted text is Upsert's wording, written out by hand from
	// its format strings.
	cases := []struct {
		name string
		bad  []event.Value
		want string
	}{
		{
			"a wrong value count",
			row(strv("b"), intv(1)),
			"table Checks: row 1: 2 values for 4 attributes",
		},
		{
			"a wrong kind",
			row(strv("b"), strv("1"), null(event.TFloat), null(event.TObject)),
			`table Checks: row 1: attribute 1 "n": want int, got string`,
		},
		{
			"a null key",
			row(null(event.TString), intv(1), null(event.TFloat), null(event.TObject)),
			`table Checks: row 1: attribute 0 "id": a key value cannot be null`,
		},
		{
			"a null in a column that is not optional",
			row(strv("b"), null(event.TInt), null(event.TFloat), null(event.TObject)),
			`table Checks: row 1: attribute 1 "n": null for an attribute that is not optional`,
		},
		{
			"a float that is not finite",
			row(strv("b"), intv(1), floatv(math.Inf(1)), null(event.TObject)),
			`table Checks: row 1: attribute 2 "x": the float +Inf is not finite`,
		},
		{
			"an object held as an int",
			row(strv("b"), intv(1), null(event.TFloat), event.Value{Kind: event.TObject, Obj: 42}),
			`table Checks: row 1: attribute 3 "meta": an object value is its JSON text, a string or []byte; got int`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tb := newChecks(t)
			in := rows(clean("a"), c.bad, row())
			for _, w := range writes {
				if err := w.write(tb, in); err == nil || err.Error() != c.want {
					t.Fatalf("%s: got %v, want %q", w.name, err, c.want)
				}
			}
			before := tb.CurrentVersion()
			err := tb.Check(in)
			if after := tb.CurrentVersion(); after != before {
				t.Errorf("Check published a new Version")
			}
			if err == nil || err.Error() != c.want {
				t.Errorf("Check: got %v, want Upsert's %q", err, c.want)
			}
		})
	}

	t.Run("a clean batch", func(t *testing.T) {
		t.Parallel()
		tb := newChecks(t)
		in := rows(
			clean("a"),
			row(strv("b"), intv(2), floatv(1.5), event.Value{Kind: event.TObject, Obj: []byte(`[1]`)}),
			row(strv("c"), intv(3), null(event.TFloat), null(event.TObject)),
		)
		before := tb.CurrentVersion()
		if err := tb.Check(in); err != nil {
			t.Fatalf("Check refused a clean batch: %v", err)
		}
		if after := tb.CurrentVersion(); after != before {
			t.Fatalf("Check of a clean batch published a new Version")
		}
		// The witness that the batch could change the table: Upsert of the same rows publishes them.
		mustOK(t, tb.Upsert(in))
		if v := tb.CurrentVersion(); v == before || v.Len() != 4 {
			t.Fatalf("Upsert of the clean batch: same Version %v, %d rows; want a new Version with 4 rows",
				v == before, v.Len())
		}
	})
}
