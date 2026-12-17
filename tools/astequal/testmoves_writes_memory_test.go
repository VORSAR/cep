package main

import "testing"

// A time, a context or an expression is handed on beside any variable and only read, but what has its address, or one
// of the few methods that change it, puts another in its place.
func TestMoveOfATestChangingASharedTimeOrContextIsRefused(t *testing.T) {
	t.Parallel()
	const now, later, unix = "var now time.Time\n", "*p = p.Add(time.Second)", "_ = now.Unix()"
	const re = "var re = regexp.MustCompile(\"a|ab\")\n"
	const own = "type own struct{ context.Context; n int }\nvar ctx context.Context = &own{n: 1}\n"
	wantSharedCases(t, []sharedCase{
		{"a helper's", now + "func tick(p *time.Time) { " + later + " }\n", "tick(&now)", "tick(new(time.Time)); " + unix, "p.now",
			"writes through p"},
		{"a local pointer", now, "p := &now; " + later, unix, "p.now", "writes through p"},
		{"a fake clock's", now + "type clock struct{ p *time.Time }\nfunc (c clock) tick() { p := c.p; " + later + " }\n",
			"clock{&now}.tick()", "_ = clock{}; " + unix, "p.now", "writes through p"},
		{"a field", "type env struct{ now time.Time }\nvar e env\n", "p := &e.now; " + later, "_ = e.now.Unix()", "p.e",
			"writes through p"},
		{"a library's", now, "_ = json.Unmarshal([]byte(`\"1970-01-01T00:00:02Z\"`), &now)", unix, "p.now",
			"calls encoding/json.Unmarshal on &now"},
		{"its own method", now, "_ = now.UnmarshalText([]byte(\"1970-01-01T00:00:02Z\"))", unix, "p.now",
			"calls (*time.Time).UnmarshalText on now"},
		{"a context", "var ctx context.Context\nfunc set(c *context.Context) { *c = context.TODO() }\n", "set(&ctx)",
			"set(new(context.Context)); _ = ctx == nil", "p.ctx", "writes through c"},
		{"a context of the test's own type", own, "c := ctx; c.(*own).n = 2", "_ = ctx.(*own).n", "p.ctx",
			"writes through c.(*own)"},
		{"what a context's value refers to", "var box = &prod.Box{N: 1}\nvar ctx = context.WithValue(context.Background(), 1, box)\n",
			"ctx.Value(1).(*prod.Box).N = 2", "_ = box.N; _ = ctx", "p.box", "writes through ctx.Value(1).(*prod.Box)"},
		{"an expression's own method", re, "re.Longest()", `_ = re.FindString("ab")`, "p.re",
			"calls (*regexp.Regexp).Longest on re"},
		{"an expression put in its place", re, "r := re; *r = *regexp.MustCompile(\"b\")", `_ = re.FindString("ab")`, "p.re",
			"writes through r"},
		{"a place", "var loc = time.FixedZone(\"x\", 1)\n", "l := loc; *l = *time.UTC", "_ = loc.String()", "p.loc",
			"writes through l"},
	})
}

// The same variables used as every test uses one.
func TestMoveOfATestReadingASharedTimeOrContextIsEqual(t *testing.T) {
	t.Parallel()
	wantSharedCases(t, []sharedCase{
		{"a time", "var now time.Time\nfunc unix(p *time.Time) int64 { return p.Unix() }\n",
			"next := now; next = next.Add(time.Second); p := &now; _ = p.Add(1).Before(next); _ = unix(&now)", "_ = unix(&now)", "", ""},
		{"a context", "var ctx = context.Background()\n",
			"c, cancel := context.WithCancel(ctx); defer cancel(); _, _ = c.Err(), ctx.Value(1)\n\tselect { case <-ctx.Done(): default: }",
			"_ = ctx.Err()", "", ""},
		{"an expression", "var re = regexp.MustCompile(\"a\")\nfunc has(re *regexp.Regexp) bool { return re.MatchString(\"a\") }\n",
			"r := re; _ = r.FindString(\"a\"); _ = r.SubexpNames()[0]; _ = has(re)", "_ = has(re)", "", ""},
		{"a place", "var loc = time.FixedZone(\"x\", 1)\n", "l := loc; _ = time.Date(2026, 1, 1, 0, 0, 0, 0, l).In(loc)",
			"_ = loc.String()", "", ""},
	})
}
