package table_test

// The helpers the package's tests share: value and row builders, the tables they build and a write that must succeed.

import (
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/table"
)

func s(v string) event.Value                   { return event.Value{Kind: event.TString, Str: v} }
func intv(v int64) event.Value                 { return event.Value{Kind: event.TInt, I: v} }
func floatv(v float64) event.Value             { return event.Value{Kind: event.TFloat, F: v} }
func boolv(v bool) event.Value                 { return event.Value{Kind: event.TBool, B: v} }
func ts(v int64) event.Value                   { return event.Value{Kind: event.TTimestamp, T: v} }
func dur(v int64) event.Value                  { return event.Value{Kind: event.TDuration, D: v} }
func obj(v string) event.Value                 { return event.Value{Kind: event.TObject, Obj: v} }
func null(t event.Type) event.Value            { return event.Value{Kind: t, Null: true} }
func row(vs ...event.Value) []event.Value      { return vs }
func rows(rs ...[]event.Value) [][]event.Value { return rs }

func newTable(t *testing.T, name string, attrs []event.Attr, key ...string) *table.Table {
	t.Helper()
	tb, err := table.New(name, attrs, key)
	if err != nil {
		t.Fatalf("New(%q): %v", name, err)
	}
	return tb
}

func hosts(t *testing.T) *table.Table { return newTable(t, "Hosts", hostsAttrs, "host") }

// keyed is a one-column-key table of type typ: Keyed(k typ, note optional string) primary key (k).
func keyed(t *testing.T, typ event.Type) *table.Table {
	return newTable(t, "Keyed", []event.Attr{{Name: "k", Type: typ}, {Name: "note", Type: event.TString, Optional: true}}, "k")
}

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
