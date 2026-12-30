package plan

// The plain body's pieces seen from inside the package: its scope, its row, its state's walk, the emission stage and
// the saturating add.

import (
	"math"
	"reflect"
	"strconv"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/partition"
	"github.com/vorsar/cep/internal/table"
)

// TestScopeKnowsOnlyTheSourceAndOneColumnTables: a plain body's scope — slot 0 is the
// source event, no qualifier and no capture resolves, and a table resolves only with a one-column key.
func TestScopeKnowsOnlyTheSourceAndOneColumnTables(t *testing.T) {
	t.Parallel()
	sch, err := event.NewSchema("S", []event.Attr{{Name: "k", Type: event.TString}}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	sc := &scope{schema: sch, app: &model.App{Tables: []model.Table{
		{Name: "Pair", Attrs: []model.Attr{{Name: "a", Type: event.TString}, {Name: "b", Type: event.TInt}}, PrimaryKey: []string{"a", "b"}},
		{Name: "T", Attrs: []model.Attr{{Name: "v", Type: event.TInt}, {Name: "k", Type: event.TString}}, PrimaryKey: []string{"k"}},
	}}}
	if slot, i, typ, ok := sc.Attr("", "k"); !ok || slot != 0 || i != 0 || typ != event.TString {
		t.Errorf("Attr(k) = %d, %d, %v, %v; want 0, 0, string, true", slot, i, typ, ok)
	}
	if _, _, _, ok := sc.Attr("a", "k"); ok {
		t.Error("a qualified name resolved in a plain body")
	}
	if _, _, _, ok := sc.Attr("", "nope"); ok {
		t.Error("an unknown attribute resolved")
	}
	if _, ok := sc.Capture("a"); ok {
		t.Error("a capture resolved in a plain body")
	}
	if id, typ, ok := sc.Table("T"); !ok || id != 1 || typ != event.TString {
		t.Errorf("Table(T) = %d, %v, %v; want 1, string, true", id, typ, ok)
	}
	for _, name := range []string{"Pair", "Nope"} {
		if _, _, ok := sc.Table(name); ok {
			t.Errorf("Table(%s) resolved; a composite key or an unknown table must not", name)
		}
	}
}

// TestScopeGivesTheSourceStreamsSchemaAndItsSlotToABareName: an expression that writes a whole event out reads its
// schema from the scope; a plain body has the source event only, in slot 0, which a bare name reads too.
func TestScopeGivesTheSourceStreamsSchemaAndItsSlotToABareName(t *testing.T) {
	t.Parallel()
	sch, err := event.NewSchema("S", []event.Attr{{Name: "k", Type: event.TString}, {Name: "ts", Type: event.TTimestamp}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	sc := &scope{schema: sch, app: &model.App{}}
	if got := sc.Schema(0); !reflect.DeepEqual(got, sch) {
		t.Errorf("Schema(0) = %+v; want the source stream's %+v", got, sch)
	}
	if slot, ok := sc.Bare(); slot != 0 || !ok {
		t.Errorf("Bare() = %d, %v; want 0, true (the source event)", slot, ok)
	}
}

// TestRowGivesTheWholeSourceEvent: the row's Event is the event the body was handed, every field of it, not only its
// values: an expression that writes the event out needs its stream, time, batch and flag too.
func TestRowGivesTheWholeSourceEvent(t *testing.T) {
	t.Parallel()
	e := event.Event{StreamID: 3, Ts: 42, Seq: 9, Values: []event.Value{{Kind: event.TString, Str: "a"}, {Kind: event.TTimestamp, T: 42}},
		Invisibles: true, BatchID: "b1", Tables: table.NewSet(nil).Snapshot()}
	r := &row{ev: e}
	if got := r.Event(0); !reflect.DeepEqual(got, e) {
		t.Errorf("Event(0) = %+v; want the source event %+v", got, e)
	}
}

// TestStateWalksItsAnchor: the anchor is per-key state, so the body's OpState yields it when set (ADR-0006
// §2's snapshot seam) and nothing before.
func TestStateWalksItsAnchor(t *testing.T) {
	t.Parallel()
	s := &state{}
	var got []string
	walk := func(component, key string, v any) {
		got = append(got, component+"/"+key+"="+strconv.FormatInt(v.(int64), 10))
	}
	s.Walk(walk)
	if len(got) != 0 || len(s.Timers(nil)) != 0 {
		t.Fatalf("a fresh state walks %v and implies %d timers; want nothing", got, len(s.Timers(nil)))
	}
	s.anchor = Anchor{At: 42, Set: true}
	s.Walk(walk)
	if len(got) != 1 || got[0] != "anchor/=42" {
		t.Errorf("walk %v, want [anchor/=42]", got)
	}
}

// TestAddSatSaturates: anchor + D never wraps: a huge interval suppresses to the end of time.
func TestAddSatSaturates(t *testing.T) {
	t.Parallel()
	if got := addSat(math.MaxInt64-5, 10); got != math.MaxInt64 {
		t.Errorf("addSat near the top = %d, want MaxInt64", got)
	}
	if got := addSat(-3, 10); got != 7 {
		t.Errorf("addSat(-3, 10) = %d, want 7", got)
	}
}

// TestASuppressedOutputAllocatesNothing: the rate limit decides before the output gets its own copy of the values, so
// an event it holds back costs no allocation; each is counted. Not parallel: AllocsPerRun measures the whole process.
func TestASuppressedOutputAllocatesNothing(t *testing.T) {
	app := boApp()
	app.Rules[2].OutputFirstEvery.Ms = 1000 // Projected
	p, err := Build(app)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	n := 0
	b := p.Rules[2].NewBody(func(event.Event) { n++ })
	in := &partition.Instance{Key: partition.Single(event.Value{Kind: event.TString})}
	in.Op = b.NewState(in)
	e := boEvent(boNullInt(), boNullBool())
	in.Reached = e.Ts
	b.OnEvent(in, e)                                                 // emitted: the key's mark is boT0
	allocs := testing.AllocsPerRun(200, func() { b.OnEvent(in, e) }) // the same time again: a tie, suppressed
	if allocs != 0 || n != 1 {
		t.Errorf("%v allocations per suppressed output (want 0), %d emissions (want 1)", allocs, n)
	}
	if st := b.(Counted).Stats(); st != (Stats{Suppressed: 201}) {
		t.Errorf("stats %+v; want 201 suppressed (AllocsPerRun's 200 runs and its warm-up)", st)
	}
}

// TestEachBodyCountsItsOwnSuppressedOutputs: two bodies of one rule (one per shard) share no counter, and Stats is a
// copy: a count read before a suppressed output does not move with it.
func TestEachBodyCountsItsOwnSuppressedOutputs(t *testing.T) {
	t.Parallel()
	app := boApp()
	app.Rules[2].OutputFirstEvery.Ms = 1000 // Projected
	p, err := Build(app)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	start := func() func() Stats { // a body with its own instance; each call hands it the event and reads its counters
		b := p.Rules[2].NewBody(func(event.Event) {})
		in := &partition.Instance{Key: partition.Single(event.Value{Kind: event.TString})}
		in.Op = b.NewState(in)
		return func() Stats {
			b.OnEvent(in, boEvent(boNullInt(), boNullBool()))
			return b.(Counted).Stats()
		}
	}
	one, other := start(), start()
	first, second, third := one(), one(), one()
	if first.Suppressed != 0 || second.Suppressed != 1 || third.Suppressed != 2 {
		t.Errorf("suppressed after each event %d, %d, %d; want 0, 1, 2", first.Suppressed, second.Suppressed, third.Suppressed)
	}
	if st := other(); st != (Stats{}) {
		t.Errorf("the second body's stats %+v after its own first event; want zero (nothing of the first body's)", st)
	}
}

// TestTheRateLimitCountsWithTheTimeItIsGivenNotTheOutputsDate: emission.out compares the time it is given with the end of
// the interval, that instant included, and starts the next interval at it; an emitted output keeps its own date and
// gets its own copy of its values, and a suppressed one moves nothing.
func TestTheRateLimitCountsWithTheTimeItIsGivenNotTheOutputsDate(t *testing.T) {
	t.Parallel()
	const top = math.MaxInt64
	for _, c := range []struct {
		name     string
		every    int64
		anchor   Anchor
		at, date int64
		emitted  bool
		after    Anchor
	}{
		{"the first output, dated ahead", 100, Anchor{}, 10, 9_000, true, Anchor{At: 10, Set: true}},
		{"the first output at the time 0", 100, Anchor{}, 0, 0, true, Anchor{At: 0, Set: true}},
		{"inside the interval, dated past it", 100, Anchor{At: 10, Set: true}, 50, 9_000, false, Anchor{At: 10, Set: true}},
		{"the interval's end", 100, Anchor{At: 10, Set: true}, 110, 111, false, Anchor{At: 10, Set: true}},
		{"past the interval, dated inside it", 100, Anchor{At: 10, Set: true}, 111, 50, true, Anchor{At: 111, Set: true}},
		{"past the interval, dated before the anchor", 100, Anchor{At: 10, Set: true}, 111, 5, true, Anchor{At: 111, Set: true}},
		{"before the anchor, dated past the interval", 100, Anchor{At: 10, Set: true}, 5, 9_000, false, Anchor{At: 10, Set: true}},
		{"an interval past the largest instant", 100, Anchor{At: top - 50, Set: true}, top, top, false, Anchor{At: top - 50, Set: true}},
		{"no limit", 0, Anchor{}, 10, 9_000, true, Anchor{}},
	} {
		var out []event.Event
		var stats Stats
		s := emission{every: c.every, emit: func(e event.Event) { out = append(out, e) }, stats: &stats}
		a := c.anchor
		vals := []event.Value{{Kind: event.TInt, I: 7}}
		s.out(&a, c.at, event.Event{StreamID: 3, Ts: c.date, Values: vals})
		vals[0].I = 8 // the body reuses its buffer
		if a != c.after {
			t.Errorf("%s: the anchor is %+v; want %+v", c.name, a, c.after)
		}
		if !c.emitted {
			if len(out) != 0 || stats != (Stats{Suppressed: 1}) {
				t.Errorf("%s: outputs %+v, stats %+v; want none, 1 suppressed", c.name, out, stats)
			}
			continue
		}
		want := event.Event{StreamID: 3, Ts: c.date, Values: []event.Value{{Kind: event.TInt, I: 7}}}
		if len(out) != 1 || !reflect.DeepEqual(out[0], want) || stats != (Stats{}) {
			t.Errorf("%s: outputs %+v, stats %+v; want %+v and no suppression", c.name, out, stats, want)
		}
	}
}
