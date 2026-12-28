package validate

import (
	"reflect"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
)

// ruleScope is the scope the checker gives the first rule of app, with bare names reading slot 0.
func ruleScope(app *model.App) *scope {
	c := &checker{app: app, streams: map[string]*model.Stream{}, tables: map[string]*model.Table{}, params: map[string]*model.Param{}}
	c.index()
	return c.scopeOf(&app.Rules[0])
}

// TestScopeGivesEachSlotsSchema: a slot's schema is its element's stream as declared: the name, every attribute in
// order with its type and optionality, and the time attribute. Bare is the filter's own slot, and none in a pattern's
// select.
func TestScopeGivesEachSlotsSchema(t *testing.T) {
	t.Parallel()
	app := parse(t, base+"stream Heard (k string, o object optional) time arrival;\n"+
		"rule P intent 'x' partition by k of S, k of Heard ttl 1 hour from every a = S and not Heard for 1 min -> b = R"+
		patternTail+"a.k insert into Out;\n")
	sc := ruleScope(app)
	for slot, want := range []struct {
		stream   string
		attrs    []event.Attr
		timeAttr int
	}{
		{"S", []event.Attr{{Name: "k", Type: event.TString}, {Name: "n", Type: event.TInt},
			{Name: "note", Type: event.TString, Optional: true}, {Name: "ts", Type: event.TTimestamp}}, 3},
		{"Heard", []event.Attr{{Name: "k", Type: event.TString}, {Name: "o", Type: event.TObject, Optional: true}},
			event.ArrivalTime},
		{"R", []event.Attr{{Name: "k", Type: event.TString}, {Name: "m", Type: event.TInt}, {Name: "ts", Type: event.TTimestamp}}, 2},
	} {
		wantSchema, err := event.NewSchema(want.stream, want.attrs, want.timeAttr)
		if err != nil {
			t.Fatal(err)
		}
		if got := sc.Schema(slot); !reflect.DeepEqual(got, wantSchema) {
			t.Errorf("Schema(%d) = %+v; want %+v", slot, got, wantSchema)
		}
		if bare, ok := sc.at(slot).Bare(); bare != slot || !ok {
			t.Errorf("Bare in slot %d's filter = %d, %v; want %d, true", slot, bare, ok, slot)
		}
	}
	if _, ok := sc.at(-1).Bare(); ok {
		t.Error("a bare name resolves in a pattern's select")
	}
}

// TestScopeSchemaOfAFaultyDeclaration: a time attribute that is unknown or no timestamp leaves the attributes typed,
// with no time attribute; an attribute declared twice gives the zero Schema.
func TestScopeSchemaOfAFaultyDeclaration(t *testing.T) {
	t.Parallel()
	const rule = "rule P intent 'x' from S select k insert into Out;\n"
	for _, c := range []struct{ name, stream, want string }{
		{"an unknown time attribute", "stream S (k string, n int) time nope watermark ascending;\n", "S"},
		{"a time attribute that is no timestamp", "stream S (k string, n int) time n watermark ascending;\n", "S"},
		{"an attribute declared twice", "stream S (k string, k int) time arrival;\n", ""},
	} {
		app := parse(t, "language cep/0.1;\n"+c.stream+"stream Out (k string);\n"+rule)
		got := ruleScope(app).Schema(0)
		attrs := 0
		if c.want != "" {
			attrs = 2
		}
		if got.Stream() != c.want || got.NumAttrs() != attrs || (attrs > 0 && got.TimeAttr() != event.ArrivalTime) {
			t.Errorf("%s: %+v; want stream %q with %d attributes and no time attribute", c.name, got, c.want, attrs)
		}
	}
}
