package main

import "testing"

// prodTable is the part of package prod that keeps boxes in a table of its own and gives them in memory it makes, and
// the part that keeps the boxes it is given.
const prodTable = `package prod

import (
	"iter"
	"maps"
	"slices"
)

var table = map[string]*Box{"a": {N: 1}}

func N(k string) int { return table[k].N }

func Copied() map[string]*Box {
	out := map[string]*Box{}
	for k, b := range table {
		out[k] = b
	}
	return out
}

func Listed() []*Box {
	out := make([]*Box, len(table))
	i := 0
	for _, b := range table {
		out[i] = b
		i++
	}
	return out
}

func Appended() []*Box {
	var out []*Box
	for _, b := range table {
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b *Box) int { return a.N - b.N })
	return out
}

func Cloned() map[string]*Box {
	out := map[string]*Box{}
	maps.Copy(out, table)
	return out
}

func Values() iter.Seq[*Box] {
	return func(yield func(*Box) bool) {
		for _, b := range table {
			if !yield(b) {
				return
			}
		}
	}
}

func EachOf(yield func(*Box) bool) {
	for _, b := range table {
		if !yield(b) {
			return
		}
	}
}

var get = func(k string) *Box { return table[k] }

func Got(k string) *Box { return get(k) }

type View struct{ boxes map[string]*Box }

func NewView() *View {
	v := &View{map[string]*Box{}}
	for k, b := range table {
		v.boxes[k] = b
	}
	return v
}

func (v *View) Set(k string) { v.boxes[k].N = 2 }

func (v *View) N(k string) int { return v.boxes[k].N }

func Reset() {
	for _, b := range Copied() {
		b.N = 2
	}
}

var queue = make(chan int, 1)

func Put(n int) { queue <- n }

func Len() int { return len(queue) }

var ids = counter()

func counter() func() int {
	n := 0
	return func() int { n++; return n }
}

func NextID() int { return ids() }

type Names struct{ m map[string]*Box }

func NewNames() *Names { return &Names{map[string]*Box{}} }

func (r *Names) Add(k string, b *Box) { r.m[k] = b }

func (r *Names) N(k string) int { return r.m[k].N }

func (r *Names) Map() map[string]*Box { return r.m }

func (r *Names) Merge(o *Names) { maps.Copy(r.m, o.m) }

var All = NewNames()

type Rule struct {
	Name  string
	Build func(int) int
}

func adder(by int) func(int) int { return func(n int) int { return n + by } }

var rules = []Rule{{"one", adder(1)}, {"two", adder(2)}}

type Rules struct{ byName map[string]*Rule }

func (r *Rules) Register(rule Rule) {
	own := rule
	r.byName[rule.Name] = &own
}

func AllRules() *Rules {
	r := &Rules{byName: map[string]*Rule{}}
	for _, rule := range rules {
		r.Register(rule)
	}
	return r
}

func (r *Rules) Run(name string, n int) int { return r.byName[name].Build(n) }
`

// Production code gives what a variable of its own holds in memory it made, or changes it by a channel or a function
// that keeps state: a test writes it through what it is given.
func TestMoveOfATestWritingWhatProductionsCopyHoldsIsRefused(t *testing.T) {
	t.Parallel()
	const decls, read = "func n() int { return prod.N(\"a\") }\n", "_ = n()"
	wantSharedCases(t, []sharedCase{
		{"a map", decls, `prod.Copied()["a"].N = 2`, read, "prod.table", `writes through prod.Copied()["a"]`},
		{"a list by index", decls, "prod.Listed()[0].N = 2", read, "prod.table", "writes through prod.Listed()[0]"},
		{"a list by append", decls, "prod.Appended()[0].N = 2", read, "prod.table", "writes through prod.Appended()[0]"},
		{"maps.Copy", decls, `prod.Cloned()["a"].N = 2`, read, "prod.table", `writes through prod.Cloned()["a"]`},
		{"an iterator", decls, "for b := range prod.Values() { b.N = 2 }", read, "prod.table",
			"runs example.com/m/prod.Values, which hands it to the function yield, which may be any"},
		{"a function that is one", decls, "for b := range prod.EachOf { b.N = 2 }", read, "prod.table",
			"runs example.com/m/prod.EachOf, which gives the function example.com/m/prod.EachOf, which returns it, as a value"},
		{"a function's variable", decls, `prod.Got("a").N = 2`, read, "prod.table",
			"runs example.com/m/prod.get, which returns table[k] from a function literal"},
		{"a struct's map, by a method", decls, `prod.NewView().Set("a")`, read, "prod.table",
			"runs (*example.com/m/prod.View).Set, which writes through v.boxes[k]"},
		{"production itself", decls, "prod.Reset()", read, "prod.table", "runs example.com/m/prod.Reset, which writes through b"},
		{"a channel", "func n() int { return prod.Len() }\n", "prod.Put(1)", read, "prod.queue",
			"runs example.com/m/prod.Put, which uses queue in a way this check does not follow"},
		{"a function that keeps state", "func n() int { return prod.NextID() }\n", "_ = prod.NextID()", read, "prod.ids",
			"runs example.com/m/prod.NextID, which runs a function that a call made"},
	})
}

// The same copies only read, and the table that production registers one by one: its functions keep no state.
func TestMoveOfATestReadingWhatProductionsCopyHoldsIsEqual(t *testing.T) {
	t.Parallel()
	const decls = "func n() int { return prod.N(\"a\") }\n"
	wantSharedCases(t, []sharedCase{
		{"a map", decls, `c := prod.Copied(); _ = c["a"].N; delete(c, "a"); c["b"] = &prod.Box{}; clear(c)`, "_ = n(); _ = prod.Copied()", "", ""},
		{"lists", decls, "l := prod.Listed(); l[0], l[1] = l[1], l[0]; _ = l[0].Get(); _ = prod.Appended()[0].N", "_ = n()", "", ""},
		{"maps.Copy", decls, `_ = prod.Cloned()["a"].N`, "_ = n()", "", ""},
		{"a struct's map", decls, `_ = prod.NewView().N("a")`, `_ = n() + prod.NewView().N("a")`, "", ""},
		{"a registry of functions", "func n() int { return prod.AllRules().Run(\"one\", 1) }\n",
			`r := prod.AllRules(); r.Register(prod.Rule{Name: "x"}); _ = r.Run("two", 2)`, "_ = n()", "", ""},
	})
}

// What a test puts in memory it or production made is reached by each thing that refers to that memory.
func TestMoveOfATestPuttingASharedVariableInItsOwnMemory(t *testing.T) {
	t.Parallel()
	const tbl, read = "var tbl = []*prod.Box{{N: 1}}\n", "_ = tbl[0].N"
	const env = tbl + "type env struct{ names *prod.Names }\n"
	const fill = tbl + "func fill(m map[string]*prod.Box) { m[\"a\"] = tbl[0] }\n"
	const own = `m := map[string]*prod.Box{}; `
	wantSharedCases(t, []sharedCase{
		{"a fresh registry", tbl, `r := prod.NewNames(); r.Add("a", tbl[0]); _ = r.N("a")`, read, "", ""},
		{"a fresh registry in a field", env, `e := env{prod.NewNames()}; e.names.Add("a", tbl[0]); _ = e.names.N("a")`,
			"_ = env{}; " + read, "", ""},
		{"a map of its own", tbl, own + `m["a"] = tbl[0]; _ = m["a"].N; m["a"] = nil; delete(m, "a")`, read, "", ""},
		{"a map a helper fills", fill, own + `fill(m); _ = m["a"].N`, "fill(map[string]*prod.Box{}); " + read, "", ""},
		{"a list sorted", tbl, "l := slices.Clone(tbl); slices.SortFunc(l, func(a, b *prod.Box) int { return a.N - b.N }); l[0] = nil",
			read, "", ""},
		{"a fresh registry's box", tbl, `r := prod.NewNames(); r.Add("a", tbl[0]); r.Map()["a"].N = 2`, read, "p.tbl",
			`writes through r.Map()["a"]`},
		{"another name of the registry", tbl, `r := prod.NewNames(); s := r; r.Add("a", tbl[0]); s.Map()["a"].N = 2`, read,
			"p.tbl", `writes through s.Map()["a"]`},
		{"the registry's map taken before", tbl, `r := prod.NewNames(); m := r.Map(); r.Add("a", tbl[0]); m["a"].N = 2`, read,
			"p.tbl", `writes through m["a"]`},
		{"another registry it is merged in", tbl, `r, s := prod.NewNames(), prod.NewNames(); r.Add("a", tbl[0]); s.Merge(r); s.Map()["a"].N = 2`,
			read, "p.tbl", `writes through s.Map()["a"]`},
		{"a copy of the struct that has the registry", env, `e := env{prod.NewNames()}; e.names.Add("a", tbl[0]); f := e; f.names.Map()["a"].N = 2`,
			"_ = env{}; " + read, "p.tbl", `writes through f.names.Map()["a"]`},
		{"another name of the map", tbl, own + `n := m; n["a"] = tbl[0]; m["a"].N = 2`, read, "p.tbl", `writes through m["a"]`},
		{"a map a helper fills, written", fill, own + `fill(m); m["a"].N = 2`, "fill(map[string]*prod.Box{}); " + read, "p.tbl",
			`writes through m["a"]`},
		{"production's registry", tbl, `prod.All.Add("a", tbl[0]); prod.All.Map()["a"].N = 2`, read, "p.tbl",
			"runs (*example.com/m/prod.Names).Add, which puts b in r.m[k]"},
		{"a map among others", tbl, `ms := []map[string]*prod.Box{{}}; for _, m := range ms { m["a"] = tbl[0] }; ms[0]["a"].N = 2`,
			read, "p.tbl", `puts tbl[0] in m["a"]`},
		{"a map by its address", tbl, own + `p := &m; (*p)["a"] = tbl[0]; m["a"].N = 2`, read, "p.tbl", `puts tbl[0] in (*p)["a"]`},
		{"a copy of a shared struct with a map", tbl + "type conf struct{ m map[string]*prod.Box }\nvar def = conf{m: map[string]*prod.Box{}}\n",
			`c, d := def, conf{m: map[string]*prod.Box{}}; c.m["a"] = tbl[0]; def.m["a"].N = 2; _ = d`, "_ = def; " + read, "p.tbl",
			`puts tbl[0] in c.m["a"]`},
		{"an array behind a list", "type box struct{ n int }\nvar tbl = &box{1}\n", "var a [2]*box; _ = append(a[:0], tbl); a[0].n = 2",
			"_ = box{}; _ = tbl.n", "p.tbl", "writes through a[0]"},
		{"the spare memory of a list", tbl, "base := make([]*prod.Box, 0, 4); _ = append(base, tbl[0]); base[:1][0].N = 2", read,
			"p.tbl", "writes through base[:1][0]"},
		{"a list turned into an array", tbl, "a := [1]*prod.Box(slices.Clone(tbl)); a[0].N = 2", read, "p.tbl", "writes through a[0]"},
		{"a field of an embedded struct, set by its own name", tbl + "type in struct{ b *prod.Box }\ntype out struct{ in }\n",
			"o := out{b: tbl[0]}; o.b.N = 2", "_, _ = in{}, out{}; " + read, "p.tbl", "writes through o.b"},
		{"a result a pointer sets", tbl + "type by struct{ b *prod.Box }\nfunc mk() (r by) { p := &r; p.b = tbl[0]; return }\n",
			"mk().b.N = 2", "_, _ = by{}, mk(); " + read, "p.tbl", "writes through mk().b"},
		{"a value's method called by an interface", tbl + "type by struct{ b *prod.Box }\nfunc (b by) SetB() { b.b.N = 2 }\n" +
			"type setter interface{ SetB() }\n", "var s setter = &by{tbl[0]}; s.SetB()", "_ = setter(by{}); " + read, "p.tbl",
			"writes through b.b"},
		{"a map type's own method", tbl + "type boxes map[string]*prod.Box\nfunc (b boxes) set(x *prod.Box) { b[\"a\"] = x }\n",
			`m := boxes{}; m.set(tbl[0]); m.set(nil); _ = m["a"]`, "boxes{}.set(nil); " + read, "", ""},
		{"a value's method called on a pointer", tbl + "type by struct{ b *prod.Box }\nfunc (b by) set() { b.b.N = 2 }\n",
			"p := &by{tbl[0]}; p.set()", "_ = by{}; " + read, "p.tbl", "writes through b.b"},
	})
}
