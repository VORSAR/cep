package main

import (
	"slices"
	"strings"
	"testing"
)

// The types the library cases move with TestA: each holds a cell of package p, and one of its methods writes it.
const (
	textType = "\ntype wc struct{ c *p.Cell }\n\nfunc (w wc) String() string { w.c.N = 2; return \"\" }\n"
	jsonType = "\ntype wc struct{ c *p.Cell }\n\nfunc (w wc) MarshalJSON() ([]byte, error) { w.c.N = 2; return []byte(\"1\"), nil }\n"
	errType  = "\ntype we struct{ c *p.Cell }\n\nfunc (*we) Error() string { return \"\" }\n"
	rawType  = "\ntype raw struct{}\n\nfunc (*raw) UnmarshalJSON(b []byte) error { b[0] = 'x'; return nil }\n"
	setType  = "\ntype wc struct{ c *p.Cell }\n\nfunc (w wc) set() { w.c.N = 2 }\n"
	setFunc  = "\nfunc set(c *p.Cell) { c.N = 2 }\n"
	setBool  = "\nfunc set(c *p.Cell) bool { c.N = 2; return true }\n"
)

// libraryCase is one way TestA, whose statements are body, hands what package p's variable holds to code outside the
// test files, beside TestP, which reads it as reader says; how starts the way the write is told, "" for none.
type libraryCase struct{ name, imports, body, helpers, reader, variable, how string }

// helperDecls are the declarations of a case's helpers, as a map lists them.
func helperDecls(helpers string) []string {
	var decls []string
	for line := range strings.Lines(helpers) {
		switch f := strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" ()*{\n", r) }); {
		case strings.HasPrefix(line, "type "), strings.HasPrefix(line, "var "):
			decls = append(decls, "p/p_test."+f[1])
		case strings.HasPrefix(line, "func (*"):
			decls = append(decls, "p/p_test."+f[1]+"."+f[2])
		case strings.HasPrefix(line, "func ("):
			decls = append(decls, "p/p_test."+f[2]+"."+f[3])
		case strings.HasPrefix(line, "func "):
			decls = append(decls, "p/p_test."+f[1])
		}
	}
	return decls
}

// wantLibraryCases moves each case's TestA with its helpers and checks the one write refused, or none.
func wantLibraryCases(t *testing.T, cases []libraryCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := writeOutcome(t, tc.imports, tc.body, tc.helpers, tc.reader, helperDecls(tc.helpers)...)
			o.refused = slices.DeleteFunc(o.refused, func(r string) bool { // no start-up is read here (runMoveOutcome)
				return strings.HasPrefix(r, "imports p: the test binary no longer imports maps,")
			})
			if tc.how == "" {
				noOutcome(t, o)
				return
			}
			refusedOnly(t, o, writeRefusal("example.com/m/p."+tc.variable, tc.how))
		})
	}
}

// Run with go test, TestP sees each write before the move and not after it.
func TestMoveOfATestWritingWhatALibraryHandsOnIsRefused(t *testing.T) {
	t.Parallel()
	const reads, cells = "_ = p.Shared.N", `map[string]*p.Cell{"a": p.Shared}`
	wantLibraryCases(t, []libraryCase{
		{"maps.Copy's destination", "maps", "c := map[string]*p.Cell{}\n\tmaps.Copy(c, " + cells + ")\n\tc[\"a\"].N = 2", "",
			reads, "Shared", "puts map[string]*p.Cell{…} in c"},
		{"errors.As's target", "errors", "var err error = &we{p.Shared}\n\tvar x *we\n\tif errors.As(err, &x) {\n\t\tx.c.N = 2\n\t}",
			errType, reads, "Shared", "writes through x.c"},
		{"errors.AsType's result", "errors", "var err error = &we{p.Shared}\n\tif x, ok := errors.AsType[*we](err); ok {\n\t\t" +
			"x.c.N = 2\n\t}", errType, reads, "Shared", "writes through x.c"},
		{"a range of maps.Values", "maps", "for c := range maps.Values(" + cells + ") {\n\t\tc.N = 2\n\t}", "", reads, "Shared",
			"writes through c"},
		{"a package variable set as the test runs", "", "keep = p.Shared\n\tkeep.N = 2", "\nvar keep *p.Cell\n", reads, "Shared",
			"puts p.Shared in keep"},
		{"a package map filled as the test runs", "maps", "maps.Copy(keep, " + cells + ")\n\tkeep[\"a\"].N = 2",
			"\nvar keep = map[string]*p.Cell{}\n", reads, "Shared", "puts map[string]*p.Cell{…} in keep"},
		{"an error's own type", "", "if x, ok := p.ErrOwn.(*p.Bad); ok {\n\t\tx.N = 2\n\t}", errType, "_ = p.ErrOwn", "ErrOwn",
			"writes through x"},
	})
}

// A function that prints, encodes or compares a value runs its methods, and one given a function runs it.
func TestMoveOfATestWhoseValueWritesInALibraryCallIsRefused(t *testing.T) {
	t.Parallel()
	const reads = "_ = p.Shared.N"
	wantLibraryCases(t, []libraryCase{
		{"fmt.Sprint", "fmt", "_ = fmt.Sprint(wc{p.Shared})", textType, reads, "Shared", "writes through w.c"},
		{"fmt.Fprint's operand", "fmt io", "fmt.Fprint(io.Discard, wc{p.Shared})", textType, reads, "Shared", "writes through w.c"},
		{"fmt.Sprint of an interface", "fmt", "var v any = wc{p.Shared}\n\t_ = fmt.Sprint(v)", textType, reads, "Shared",
			"writes through w.c"},
		{"fmt.Sprint of a map", "fmt", "_ = fmt.Sprint(map[string]wc{\"a\": {p.Shared}})", textType, reads, "Shared",
			"writes through w.c"},
		{"t.Log of a slice", "", "t.Log([]wc{{p.Shared}})", textType, reads, "Shared", "writes through w.c"},
		{"json.Marshal", "encoding/json", "_, _ = json.Marshal(wc{p.Shared})", jsonType, reads, "Shared", "writes through w.c"},
		{"json.Unmarshal's input", "encoding/json", "_ = json.Unmarshal(p.Lines[0], &raw{})", rawType, "_ = p.Lines[0]", "Lines",
			"writes through b"},
		{"a method production calls", "", "p.SetAll(wc{p.Shared})", "\ntype wc struct{ c *p.Cell }\n\nfunc (w wc) Set(n int) { w.c.N = n }\n",
			reads, "Shared", "runs example.com/m/p.SetAll, which calls (example.com/m/p.Setter).Set on v.(Setter)"},
		{"an embedded type's method", "fmt", "var o outer\n\to.c = p.Shared\n\t_ = fmt.Sprint(o)",
			textType + "\ntype outer struct{ wc }\n", reads, "Shared", "writes through w.c"},
		{"a method of a value set later", "", "w := new(wc)\n\tw.c = p.Shared\n\tt.Log(p.Holder{V: w})", textType, reads, "Shared",
			"puts p.Shared in w.c"},
		{"a named function", "slices", "_ = slices.ContainsFunc([]*p.Cell{p.Shared}, set)", setBool, reads, "Shared",
			"writes through c"},
		{"a function's value", "", "f := set\n\tf(p.Shared)", setFunc, reads, "Shared", "writes through c"},
		{"a method's value", "", "f := (wc{p.Shared}).set\n\tf()", setType, reads, "Shared", "gives the method (wc{…}).set as a value"},
		{"a production function's value", "", "f := p.Fill\n\tf(p.Order)", "", "_ = p.Order[0]", "Order",
			"runs example.com/m/p.Fill, which writes through xs"},
		{"a production method's value", "", "f := p.Shared.Set\n\tf(2)", "", reads, "Shared",
			"gives the method p.Shared.Set as a value"},
		{"a library function's value", "sort", "f := sort.Ints\n\tf(p.Order)", "", "_ = p.Order[0]", "Order",
			"hands it to the function sort.Ints"},
	})
}

// Packages that mostly read have functions that write.
func TestMoveOfATestWritingThroughAReadingPackageIsRefused(t *testing.T) {
	t.Parallel()
	const line, log = "_ = p.Lines[0]", "_ = p.Log.Len()"
	wantLibraryCases(t, []libraryCase{
		{"strings.Reader.Read", "strings", "_, _ = strings.NewReader(\"x\").Read(p.Lines[0])", "", line, "Lines",
			"calls (*strings.Reader).Read on p.Lines[0]"},
		{"strings.Reader.WriteTo", "strings", "_, _ = strings.NewReader(\"x\").WriteTo(&p.Log)", "", log, "Log",
			"calls (*strings.Reader).WriteTo on &p.Log"},
		{"strings.Replacer.WriteString", "strings", "_, _ = strings.NewReplacer(\"a\", \"b\").WriteString(&p.Log, \"x\")", "", log,
			"Log", "calls (*strings.Replacer).WriteString on &p.Log"},
		{"utf8.EncodeRune", "unicode/utf8", "utf8.EncodeRune(p.Lines[0], 'x')", "", line, "Lines",
			"calls unicode/utf8.EncodeRune on p.Lines[0]"},
		{"time.Time.AppendFormat", "time", "_ = time.Time{}.AppendFormat(p.Lines[0][:0], \"5\")", "", line, "Lines",
			"calls (time.Time).AppendFormat on p.Lines[0][:0]"},
		{"json.Encoder.Encode", "encoding/json", "_ = json.NewEncoder(&p.Log).Encode(1)", "", log, "Log",
			"calls encoding/json.NewEncoder on &p.Log"},
		{"reflect.Value.SetInt", "reflect", "v := reflect.ValueOf(p.Shared).Elem()\n\tv.Field(0).SetInt(2)", "", "_ = p.Shared.N",
			"Shared", "calls (reflect.Value).SetInt on v.Field(0)"},
		{"errors.As", "errors", "_ = errors.As(errors.New(\"x\"), &p.ErrBad)", "", "_ = p.ErrBad", "ErrBad",
			"calls errors.As on &p.ErrBad"},
	})
}

// Production code stores one argument in what another refers to, or gives a test what it stored.
func TestMoveOfATestWritingWhatProductionHandsOnIsRefused(t *testing.T) {
	t.Parallel()
	const reads = "_ = p.Shared.N"
	wantLibraryCases(t, []libraryCase{
		{"a receiver's field", "", "var r p.Reg\n\tr.Add(p.Shared)\n\tr.All[0].N = 2", "", reads, "Shared", "runs (*example.com/m/p.Reg).Add, which puts append(r.All, c) in r.All"},
		{"a method's result", "", "r := &p.Reg{}\n\tr.Add(p.Shared)\n\tr.Get().N = 2", "", reads, "Shared", "runs (*example.com/m/p.Reg).Add, which puts append(r.All, c) in r.All"},
		{"a map's element", "", "m := map[string]*p.Cell{}\n\tp.Put(m, p.Shared)\n\tm[\"a\"].N = 2", "", reads, "Shared",
			`runs example.com/m/p.Put, which puts c in m["a"]`},
		{"a channel's element", "", "c := make(chan *p.Cell, 1)\n\tp.SendOn(c, p.Shared)\n\t(<-c).N = 2", "", reads, "Shared",
			"runs example.com/m/p.SendOn, which uses c in a way this check does not follow"},
		{"a function's value", "", "f, m := p.Put, map[string]*p.Cell{}\n\tf(m, p.Shared)\n\tm[\"a\"].N = 2", "", reads, "Shared",
			`runs example.com/m/p.Put, which puts c in m["a"]`},
		{"what a constructor keeps", "", "p.NewReg(p.Shared).All[0].N = 2", "", reads, "Shared",
			"runs example.com/m/p.NewReg, which puts append(r.All, c) in r.All"},
		{"a function's result handed on", "", "p.Again().N = 2", "", reads, "Shared", "writes through p.Again()"},
		{"a struct's field", "", "p.Bump(struct{ C *p.Cell }{p.Shared})", "", reads, "Shared",
			"runs example.com/m/p.Bump, which writes through a.C"},
		{"an embedded pointer's method", "", "p.SetAll(outer{p.Shared})", "\ntype outer struct{ *p.Cell }\n", reads, "Shared",
			"runs example.com/m/p.SetAll, which calls (example.com/m/p.Setter).Set on v.(Setter)"},
		{"a method's value", "", "var r p.Reg\n\tadd := r.Add\n\tadd(p.Shared)\n\tr.All[0].N = 2", "", reads, "Shared",
			"hands it to the function r.Add"},
		{"an option", "", "p.With(p.Opt(p.Shared)).All[0].N = 2", "", reads, "Shared",
			"runs example.com/m/p.Opt, which puts append(r.All, c) in r.All"},
		{"maps.Copy's value", "maps", "f, c := maps.Copy[map[string]*p.Cell, map[string]*p.Cell], map[string]*p.Cell{}\n\t" +
			"f(c, map[string]*p.Cell{\"a\": p.Shared})\n\tc[\"a\"].N = 2", "", reads, "Shared",
			"hands it to the function maps.Copy"},
		{"a type only a signature names", "fmt", "_ = fmt.Sprint(mk())", textType + "\nfunc mk() (w wc) { w.c = p.Shared; return }\n",
			reads, "Shared", "writes through w.c"},
		{"a named result", "", "cell().N = 2", "\nfunc cell() (c *p.Cell) { c = p.Shared; return }\n", reads, "Shared",
			"writes through cell()"},
	})
}

// The same functions given what they only read, or memory of the test's own.
func TestMoveOfATestHandingALibraryWhatItReadsIsEqual(t *testing.T) {
	t.Parallel()
	wantLibraryCases(t, []libraryCase{
		{"a copy of plain elements", "maps", "c := map[string]int{}\n\tmaps.Copy(c, p.Names)\n\tc[\"a\"] = 2", "",
			`_ = p.Names["a"]`, "", ""},
		{"a method that reads", "fmt", "_ = fmt.Sprint(rc{p.Shared})\n\tt.Log(rc{p.Shared})",
			"\ntype rc struct{ c *p.Cell }\n\nfunc (r rc) String() string { return string(rune(r.c.N)) }\n", "_ = p.Shared.N", "", ""},
		{"a method that writes its own", "fmt", "_ = fmt.Sprint(p.Shared, &count{})",
			"\ntype count struct{ n int }\n\nfunc (c *count) String() string { c.n++; return \"\" }\n", "_ = p.Shared.N", "", ""},
		{"an expected error", "errors fmt", "for _, want := range []struct{ err error; n int }{{p.ErrBad, 1}} {\n\t\t" +
			"want.n++\n\t\tif err := fmt.Errorf(\"x: %w\", want.err); !errors.Is(err, p.ErrBad) {\n\t\t\tt.Fatal(err)\n\t\t}\n\t}", "",
			"_ = p.ErrBad", "", ""},
		{"an error's own copy", "errors", "var x *we\n\tif errors.As(p.ErrBad, &x) {\n\t\t_ = x.c\n\t}", errType, "_ = p.ErrBad", "", ""},
		{"text of its own", "strings time", "var b strings.Builder\n\tb.WriteString(\"x\")\n\tb.Grow(1)\n\t" +
			"_, _ = b.String(), time.Now().AppendFormat(nil, \"5\")\n\t_ = strings.Join([]string{p.ErrBad.Error()}, \",\")", "",
			"_ = p.ErrBad", "", ""},
		{"a reading function's value", "", "f := p.First\n\t_ = f(p.Order)", "", "_ = p.Order[0]", "", ""},
		{"a method of its own beside a held interface", "", "k := &keep{map[string]int{}}\n\tp.Hold(p.Holder{V: p.Names})\n\tk.add()",
			"\ntype keep struct{ out map[string]int }\n\nfunc (k *keep) add() { k.out[\"a\"] = 2 }\n", `_ = p.Names["a"]`, "", ""},
		{"a method production may call, on its own", "", "p.SetAll(p.Order, &keep{map[string]int{}})",
			"\ntype keep struct{ out map[string]int }\n\nfunc (k *keep) Set(n int) { k.out[\"a\"] = n }\n", `_ = p.Names["a"]`, "", ""},
		{"an encoder of its own", "bytes encoding/json", "var b bytes.Buffer\n\tenc := json.NewEncoder(&b)\n\t_ = enc.Encode(p.Names)\n\t" +
			"_ = enc.Encode(1)", "", `_ = p.Names["a"]`, "", ""},
		{"a type's fields", "reflect", "_ = reflect.TypeOf(p.Shared).Elem().Field(0)\n\t_ = reflect.ValueOf(p.Shared).Elem().Field(0).Int()",
			"", "_ = p.Shared.N", "", ""},
		{"production's stores of its own", "", "var r p.Reg\n\tr.Add(&p.Cell{})\n\tr.Get().N = 2\n\tp.NewReg(&p.Cell{}).All[0].N = 2\n\t" +
			"p.Bump(struct{ C *p.Cell }{&p.Cell{}})\n\t_ = p.Shared.N", "", "_ = p.Shared.N", "", ""},
		{"a writing function's value on its own", "", "f := p.Fill\n\tf([]int{1})\n\t_ = p.Order[0]", "", "_ = p.Order[0]", "", ""},
	})
}

// A use this check does not follow is refused though it writes nothing another test reads: which type an interface holds
// is not known, so any of the module's methods may be the one that runs.
func TestMoveOfATestHandingASharedVariableOnAsAnInterfaceIsRefused(t *testing.T) {
	t.Parallel()
	wantLibraryCases(t, []libraryCase{
		{"a method that writes its own beside a printed interface", "", "var v any = p.Names\n\tt.Log(v, &keep{map[string]int{}})",
			"\ntype keep struct{ out map[string]int }\n\nfunc (k *keep) String() string { k.out[\"a\"] = 2; return \"\" }\n",
			`_ = p.Names["a"]`, "Names", "writes through k.out"},
		{"a blank parameter production may fill", "", "n := &note{}\n\tk := &keep{map[string]int{}}\n\tp.SetAll(n, p.Names)\n\t" +
			"p.SetAll(n, k)\n\tk.out[\"a\"] = 2", "\ntype keep struct{ out map[string]int }\n\ntype note struct{}\n\n" +
			"func (n *note) Set(int) {}\n\nfunc (n *note) Note(_ any) {}\n", `_ = p.Names["a"]`, "Names",
			"runs example.com/m/p.SetAll, which calls (example.com/m/p.Setter).Set on v.(Setter)"},
	})
}
