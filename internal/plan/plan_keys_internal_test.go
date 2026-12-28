package plan

// A rule's inputs and their partition key: one entry per distinct stream its body reads, each key attribute at its
// place in that stream's own schema. Expected indexes are counted by hand in the stream declarations.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/validate"
)

// ruleKey is what key sets of a rule.
type ruleKey struct {
	inputs []int
	attrs  [][]int
	types  []event.Type
	ttl    int64
}

func ruleKeyOf(r Rule) ruleKey { return ruleKey{r.Inputs, r.KeyAttrs, r.KeyTypes, r.TTL} }

// The ids of keyStreams' streams: their declaration order.
const (
	requests = iota
	audits
	responses
)

// keyStreams declares, in this order,
//
//	Requests  (ts, src string, dst string, agentId string, attempt int)
//	Audits    (agent string, n int)
//	Responses (n int, dst string, agent string, src string)
func keyStreams(t *testing.T) []Stream {
	t.Helper()
	str := func(name string) event.Attr { return event.Attr{Name: name, Type: event.TString} }
	num := func(name string) event.Attr { return event.Attr{Name: name, Type: event.TInt} }
	var out []Stream
	for _, d := range []struct {
		name     string
		attrs    []event.Attr
		timeAttr int
	}{
		{"Requests", []event.Attr{{Name: "ts", Type: event.TTimestamp}, str("src"), str("dst"), str("agentId"), num("attempt")}, 0},
		{"Audits", []event.Attr{str("agent"), num("n")}, event.ArrivalTime},
		{"Responses", []event.Attr{num("n"), str("dst"), str("agent"), str("src")}, event.ArrivalTime},
	} {
		sch, err := event.NewSchema(d.name, d.attrs, d.timeAttr)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, Stream{Schema: sch})
	}
	return out
}

const keyTTL int64 = 900_000 // 15 min

// TestKeyGivesEachInputItsOwnKeyColumns: a rule that reads several streams has one input per distinct stream, in the
// order the app declares them, whatever order its body and its partition clause use; each input's key columns are
// found in that stream's schema and keep the order of the key's parts (SPEC §4.4); the types and the ttl stand once.
func TestKeyGivesEachInputItsOwnKeyColumns(t *testing.T) {
	t.Parallel()
	str, num := event.TString, event.TInt
	for _, c := range []struct {
		name    string
		sources []int
		keys    []model.PartitionKey
		want    ruleKey
	}{
		{"key columns at different places", []int{requests, responses},
			[]model.PartitionKey{ukKey("Requests", "agentId"), ukKey("Responses", "agent")},
			ruleKey{[]int{requests, responses}, [][]int{{3}, {2}}, []event.Type{str}, keyTTL}},
		{"two parts, swapped on the second stream", []int{requests, responses},
			[]model.PartitionKey{ukKey("Requests", "src", "dst"), ukKey("Responses", "dst", "src")},
			ruleKey{[]int{requests, responses}, [][]int{{1, 2}, {1, 3}}, []event.Type{str, str}, keyTTL}},
		{"two parts of two types", []int{requests, responses},
			[]model.PartitionKey{ukKey("Requests", "agentId", "attempt"), ukKey("Responses", "agent", "n")},
			ruleKey{[]int{requests, responses}, [][]int{{3, 4}, {2, 0}}, []event.Type{str, num}, keyTTL}},
		{"a stream two elements read", []int{requests, responses, requests},
			[]model.PartitionKey{ukKey("Requests", "agentId"), ukKey("Responses", "agent")},
			ruleKey{[]int{requests, responses}, [][]int{{3}, {2}}, []event.Type{str}, keyTTL}},
		{"one stream only, read by two elements", []int{responses, responses},
			[]model.PartitionKey{ukKey("Responses", "agent")},
			ruleKey{[]int{responses}, [][]int{{2}}, []event.Type{str}, keyTTL}},
		{"the partition clause in another order than declared", []int{requests, responses},
			[]model.PartitionKey{ukKey("Responses", "agent"), ukKey("Requests", "agentId")},
			ruleKey{[]int{requests, responses}, [][]int{{3}, {2}}, []event.Type{str}, keyTTL}},
		{"the body in another order than declared", []int{responses, audits, requests},
			[]model.PartitionKey{ukKey("Requests", "agentId"), ukKey("Audits", "agent"), ukKey("Responses", "agent")},
			ruleKey{[]int{requests, audits, responses}, [][]int{{3}, {0}, {2}}, []event.Type{str}, keyTTL}},
		{"a key of a stream the body does not read", []int{requests, responses},
			[]model.PartitionKey{ukKey("Audits", "agent"), ukKey("Requests", "agentId"), ukKey("Responses", "agent")},
			ruleKey{[]int{requests, responses}, [][]int{{3}, {2}}, []event.Type{str}, keyTTL}},
		{"no partition clause", []int{responses, requests}, nil,
			ruleKey{[]int{requests, responses}, nil, []event.Type{str}, 0}},
	} {
		written := append([]int(nil), c.sources...)
		part := model.Partition{Keys: c.keys}
		if c.keys != nil {
			part.TTL.Ms = keyTTL
		}
		var r Rule
		if err := r.key(keyStreams(t), c.sources, &part); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := ruleKeyOf(r); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: inputs, attributes, types, ttl = %v; want %v", c.name, got, c.want)
		}
		if !reflect.DeepEqual(c.sources, written) {
			t.Errorf("%s: the caller's list became %v, was %v", c.name, c.sources, written)
		}
	}
}

// TestKeyRefusesInputsWhoseKeysDoNotMatch: a rule's streams share one key, so an input without a key (E-PART-002), with
// parts of other types (E-PART-003) or with another number of parts (E-PART-007) is an error, never a rule that would
// route its streams' events to different instances: only an unchecked model has one.
func TestKeyRefusesInputsWhoseKeysDoNotMatch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		keys []model.PartitionKey
		want string
	}{
		{"the second stream has no key", []model.PartitionKey{ukKey("Requests", "agentId")}, "1 of the rule's 2 streams have a partition key (E-PART-002"},
		{"the first stream has no key", []model.PartitionKey{ukKey("Responses", "agent")}, "1 of the rule's 2 streams have a partition key (E-PART-002"},
		{"another type", []model.PartitionKey{ukKey("Requests", "agentId"), ukKey("Responses", "n")}, "stream Responses: key parts of types [int], but [string]"},
		{"the same types in another order", []model.PartitionKey{ukKey("Requests", "agentId", "attempt"), ukKey("Responses", "n", "agent")},
			"stream Responses: key parts of types [int string], but [string int]"},
		{"another number of parts", []model.PartitionKey{ukKey("Requests", "src", "dst"), ukKey("Responses", "src")},
			"stream Responses: key parts of types [string], but [string string]"},
		{"the second stream keyed twice", []model.PartitionKey{ukKey("Requests", "src"), ukKey("Responses", "src"), ukKey("Responses", "dst")},
			"stream Responses is keyed twice (E-PART-004"},
		{"an attribute only the first stream has", []model.PartitionKey{ukKey("Requests", "agentId"), ukKey("Responses", "agentId")},
			"stream Responses: key attribute agentId is unknown"},
	} {
		var r Rule
		if err := r.key(keyStreams(t), []int{requests, responses}, &model.Partition{Keys: c.keys}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v; want one saying %q", c.name, err, c.want)
		}
	}
}

// TestKeyOfEveryPlainRuleOfTheCorpus: each plain rule of the example programs has its one source stream as its one
// input and its partition clause's attributes as key columns, read off the program text; a new plain rule needs its
// row here.
func TestKeyOfEveryPlainRuleOfTheCorpus(t *testing.T) {
	t.Parallel()
	str := event.TString
	want := map[string]ruleKey{
		"05-text-operators.cep SuspiciousPromptText": {[]int{0}, nil, []event.Type{str}, 0},                        // no partition clause
		"07-consent-gate.cep UnknownAppConsent":      {[]int{0}, [][]int{{0}}, []event.Type{str}, 600_000},         // tenantId ttl 10 min
		"09-params-and-quoting.cep HighRisk":         {[]int{0}, nil, []event.Type{str}, 0},                        // no partition clause
		"10-grouped-keys.cep AdminScopeGrant":        {[]int{0}, [][]int{{0, 1}}, []event.Type{str, str}, 600_000}, // (tenantId, userId) ttl 10 min
	}
	got := map[string]ruleKey{}
	for _, dir := range []string{"", "torture"} {
		files, err := filepath.Glob(filepath.Join("../../docs/language/examples", dir, "*.cep"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no program in %q (%v)", dir, err)
		}
		for _, file := range files {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			res, err := parser.Parse(file, string(src))
			if err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			app, diags := validate.Check(res.App, validate.Options{})
			if app == nil {
				t.Fatalf("%s: %v", file, diags)
			}
			keysOfPlainRules(t, filepath.Base(file), app, got)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("inputs, attributes, types, ttl of the corpus's plain rules:\n%v\nwant\n%v", got, want)
	}
}

// keysOfPlainRules adds to got the key of each plain rule of app, by "<file> <rule>", whether or not this release can
// run the rule's expressions.
func keysOfPlainRules(t *testing.T, file string, app *model.App, got map[string]ruleKey) {
	t.Helper()
	ids := map[string]int{}
	var streams []Stream
	for i, s := range app.Streams {
		st, err := stream(s)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		streams, ids[s.Name] = append(streams, st), i
	}
	for i := range app.Rules {
		if app.Rules[i].Body.Kind != model.BodyPlain {
			continue
		}
		var r Rule
		if err := r.key(streams, []int{ids[app.Rules[i].Body.Source.Stream]}, &app.Rules[i].Partition); err != nil {
			t.Errorf("%s: %v", file, err)
		}
		got[file+" "+app.Rules[i].Name] = ruleKeyOf(r)
	}
}
