package plan

// Build's refusals of a model the validator never checked, seen from inside the package.

import (
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
)

// TestBuildRefusesAnUncheckedModel: Build is given only validate.Check's result; given anything else it returns an
// error naming the defect, never a half-built plan or a panic.
func TestBuildRefusesAnUncheckedModel(t *testing.T) {
	t.Parallel()
	src := model.Stream{Name: "S", Attrs: []model.Attr{{Name: "k", Type: event.TString}, {Name: "ts", Type: event.TTimestamp}},
		Time: model.TimeClause{Kind: model.TimeAscending, Attr: "ts"}}
	out := model.Stream{Name: "O", Attrs: []model.Attr{{Name: "k", Type: event.TString}}}
	plain := func(from, into string, sel ...model.SelectItem) model.Rule {
		return model.Rule{Name: "R", Body: model.Body{Kind: model.BodyPlain, Source: model.Source{Stream: from}}, Select: sel, InsertInto: into}
	}
	k := model.SelectItem{Expr: model.Expr{Kind: model.ExprAttr, Name: "k"}}
	cases := []struct {
		name string
		app  model.App
		want string
	}{
		{"an unknown source", model.App{Streams: []model.Stream{src, out}, Rules: []model.Rule{plain("Nope", "O", k)}}, "unknown stream Nope"},
		{"an unknown target", model.App{Streams: []model.Stream{src, out}, Rules: []model.Rule{plain("S", "Nope", k)}}, "unknown stream Nope"},
		{"an unbound target attribute", model.App{Streams: []model.Stream{src, out}, Rules: []model.Rule{plain("S", "O")}}, "O.k is bound by no select item"},
		{"a stream declared without attributes", model.App{Streams: []model.Stream{{Name: "E"}}}, "stream E"},
	}
	for _, c := range cases {
		if _, err := Build(&c.app); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Build error %v; want one naming %q", c.name, err, c.want)
		}
	}
}
