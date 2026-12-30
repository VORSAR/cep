package cep

import (
	"reflect"
	"testing"

	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/runtime"
)

// TestStatsFromCopiesEachRuleCounterByName: each counter of the engine's RuleStats is the public counter of its name.
func TestStatsFromCopiesEachRuleCounterByName(t *testing.T) {
	t.Parallel()
	a := &AppHandle{plan: &plan.App{Rules: []plan.Rule{{Name: "R"}}}}
	var in runtime.RuleStats
	from := reflect.ValueOf(&in).Elem()
	for i := range from.NumField() {
		from.Field(i).SetInt(int64(i + 1))
	}
	got := reflect.ValueOf(a.statsFrom(runtime.Stats{Rules: [][]runtime.RuleStats{{in}}}).Rules["R"])
	if got.NumField() != from.NumField() {
		t.Fatalf("the public RuleStats has %d fields; want the engine's %d", got.NumField(), from.NumField())
	}
	for f := range from.Type().Fields() {
		if g, want := got.FieldByName(f.Name).Int(), from.FieldByIndex(f.Index).Int(); g != want {
			t.Errorf("%s = %d; want %d", f.Name, g, want)
		}
	}
}
