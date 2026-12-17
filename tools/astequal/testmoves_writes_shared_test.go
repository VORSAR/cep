package main

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The shared cases move TestA from p to q with a copy of p/d_test.go's declarations, which TestB, staying in p, uses
// too. Run with go test, TestB sees what TestA does to them before the move and not after it.

// sharedCase is one use TestA makes of the declarations decls, which TestB reads as
// reader says. how is the way the write of variable is told, "" for a use that is accepted.
type sharedCase struct{ name, decls, body, reader, variable, how string }

// prodFile is package prod, which the cases' declarations use: a box behind a pointer, and what visits boxes.
const prodFile = `package prod

import (
	"errors"
	"iter"
)

type Box struct{ N int }

func (b *Box) Set() { b.N = 2 }

func (b *Box) Get() int { return b.N }

type Clock interface {
	Now() int
	Add(int)
}

type Reg struct{ boxes []*Box }

func NewReg() *Reg { return &Reg{boxes: []*Box{{N: 1}}} }

func (r *Reg) Each(f func(*Box)) {
	for _, b := range r.boxes {
		f(b)
	}
}

func (r *Reg) All() iter.Seq[*Box] {
	return func(yield func(*Box) bool) {
		for _, b := range r.boxes {
			if !yield(b) {
				return
			}
		}
	}
}

func (r *Reg) First() *Box { return r.boxes[0] }

func Walk(r *Reg, f func(*Box)) { r.Each(f) }

func Visit(boxes []*Box, f func(*Box)) {
	for _, b := range boxes {
		f(b)
	}
}

func Set(b *Box) { b.N = 2 }

func Look(b *Box) { _ = b.N }

type Eng struct {
	Box *Box
	Do  func(*Box)
}

func (e *Eng) Run() { e.Do(e.Box) }

var own = []*Box{{N: 1}}

func Own(f func(*Box)) { Visit(own, f) }

func OwnN() int { return own[0].N }

type Err struct{ N int }

func (e *Err) Error() string { return "e" }

func Mark(err error) {
	if e, ok := errors.AsType[*Err](err); ok {
		e.N = 2
	}
}
`

// sharedImports are the packages the cases name, as code names what they hold.
const sharedImports = "bytes. context. encoding/binary. encoding/json. errors. example.com/m/prod. flag. fmt. iter. log. maps. " +
	"net/http. os. os/exec. regexp. runtime. runtime/debug. slices. strings. " +
	onceName + ". " + onceName + "/atomic. testing. time."

// onceName is the name of the package that holds OnceValue, spelled in two parts: it is also a name that a planned move
// of files changes, which no test of this package may spell (TestOwnTestsHoldNoPlannedMoveNeedle).
const onceName = "syn" + "c"

// sharedNames are the declarations of a case's decls: a method's type, and the name.
var sharedNames = regexp.MustCompile(`(?m)^(?:type|var|const|func) (?:\(\w+ \*?(\w+)\) )?(\w+)`)

// sharedFile is a test file of package pkg holding decls, with the imports they name.
func sharedFile(pkg, decls string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n", pkg)
	for _, im := range strings.Fields(sharedImports) {
		if regexp.MustCompile(`\b` + regexp.QuoteMeta(path.Base(im))).MatchString(decls) {
			fmt.Fprintf(&b, "\nimport %q\n", strings.TrimSuffix(im, "."))
		}
	}
	return b.String() + "\n" + decls + "\n"
}

// sharedOutcome is the move of the case's TestA. What it does to the packages linked is no part of these cases, whose
// start-up is not loaded (runMoveOutcome).
func sharedOutcome(t *testing.T, tc sharedCase) renameOutcome {
	t.Helper()
	testA := "func TestA(t *testing.T) {\n" + tc.body + "\n}"
	both := []string{"p/p.go", "package p\n", "q/q.go", "package q\n", "prod/prod.go", prodFile, "prod/table.go", prodTable,
		"p/d_test.go", sharedFile("p", tc.decls),
		"p/z_test.go", sharedFile("p", "func TestB(t *testing.T) {\n"+tc.reader+"\n}")}
	var copies []pathMove
	for _, name := range sharedNames.FindAllStringSubmatch(tc.decls, -1) {
		of := strings.TrimPrefix(name[1]+"."+name[2], ".")
		copies = append(copies, pathMove{from: "p/p." + of, to: "q/q." + of})
	}
	o := runMoveOutcome(t, append([]string{"p/a_test.go", sharedFile("p", testA)}, both...),
		append([]string{"q/a_test.go", sharedFile("q", testA), "q/d_test.go", sharedFile("q", tc.decls)}, both...),
		testMove{from: "p", to: "q", decls: []string{"p/p.TestA"}, copies: copies})
	o.refused = slices.DeleteFunc(o.refused, func(r string) bool { return strings.HasPrefix(r, "imports p: ") })
	return o
}

// wantSharedCases checks that each case is refused for its write of the variable, and for writes alone, or not at all.
func wantSharedCases(t *testing.T, cases []sharedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := sharedOutcome(t, tc)
			if tc.how == "" {
				noOutcome(t, o)
				return
			}
			isWrite := func(r string) bool { return strings.HasPrefix(r, "writes p -> q: example.com/m/p.TestA ") }
			isWant := func(r string) bool {
				return isWrite(r) && strings.Contains(r, ".TestA "+tc.how+", and example.com/m/p.TestB, in p's test binary, "+
					"reads example.com/m/"+tc.variable+";")
			}
			others := slices.DeleteFunc(slices.Clone(o.refused), isWrite)
			if len(o.differ)+len(others) > 0 || !slices.ContainsFunc(o.refused, isWant) {
				t.Fatalf("differ %q, refused %q; want only writes, %s's as %q", o.differ, o.refused, tc.variable, tc.how)
			}
		})
	}
}

// A slice of an array is the array's own memory.
func TestMoveOfATestWritingASharedArrayThroughASliceIsRefused(t *testing.T) {
	t.Parallel()
	const pair, read = "var tbl = [4]byte{1, 1}\n", "_ = tbl[0]"
	wantSharedCases(t, []sharedCase{
		{"a local", pair, "s := tbl[:]; s[0] = 2", read, "p.tbl", "writes through s"},
		{"copy", pair, "copy(tbl[:], []byte{2})", read, "p.tbl", "calls copy on tbl[:]"},
		{"a library", pair, "binary.BigEndian.PutUint32(tbl[:], 2)", read, "p.tbl", "calls (encoding/binary.bigEndian).PutUint32 on tbl[:]"},
		{"slices.Sort", pair, "slices.Sort(tbl[1:])", read, "p.tbl", "calls slices.Sort on tbl[1:]"},
		{"a helper", pair + "func fill(b []byte) { b[0] = 2 }\n", "fill(tbl[:])", "_ = fill; _ = tbl[0]", "p.tbl",
			"writes through b"},
		{"a field", "type st struct{ buf [4]byte }\nvar tbl st\n", "b := tbl.buf[:]; b[0] = 2", "_ = tbl.buf[0]",
			"p.tbl", "writes through b"},
		{"an element", "var tbl = [2][2]int{{1, 1}, {1, 1}}\n", "b := tbl[0][:]; b[0] = 2", read, "p.tbl",
			"writes through b"},
		{"an append to a field of a literal", "type st struct{ list []int }\nvar tbl = []int{1, 1}\n",
			"_ = append(st{list: tbl[:1]}.list, 2)", "_ = st{}; _ = tbl[1]", "p.tbl", "calls append on st{…}.list"},
		{"a library's method expression", "var tbl bytes.Buffer\n", "_, _ = (*bytes.Buffer).Write(&tbl, []byte{2})",
			"_ = tbl.Len()", "p.tbl", "calls (*bytes.Buffer).Write on &tbl"},
		{"a range's element by index", pair, "for i := range tbl { tbl[i] = 2 }", read, "p.tbl",
			"writes example.com/m/p.tbl"},
		{"a pointer", pair, "q := &tbl; q[0] = 2", read, "p.tbl", "writes through q"},
		{"a helper's pointer", pair + "func fill(b *[4]byte) { b[0] = 2 }\n", "fill(&tbl)", "_ = fill; _ = tbl[0]",
			"p.tbl", "writes through b"},
		{"a library's counter", "var tbl atomic.Int64\n", "tbl.Add(1)", "_ = tbl.Load()", "p.tbl",
			"calls (*" + onceName + "/atomic.Int64).Add on tbl"},
		{"read", pair, "c := tbl; c[0] = 2; s := c[:]; s[1] = 3; _ = len(tbl)\n\tfor _, b := range tbl { _ = b }", read, "", ""},
		{"read through a slice", pair + "func sum(b []byte) int { return int(b[0]) + len(b) }\n", "_ = string(tbl[:]); q := &tbl; " +
			"_ = sum(q[1:])\n\tfor _, b := range tbl[:] { _ = b }", "_ = sum(tbl[:])", "", ""},
		{"a counter read", "var tbl atomic.Int64\n", "_ = tbl.Load()", "_ = tbl.Load()", "", ""},
	})
}

// A fake the variable's initialiser makes is reached by no name in the test's own code.
func TestMoveOfATestCallingASharedFakeIsRefused(t *testing.T) {
	t.Parallel()
	const fake = "type fake struct{ n int }\nfunc (f *fake) Now() int { return f.n }\nfunc (f *fake) Add(d int) { f.n += d }\n"
	const clock = "type clock interface { Now() int; Add(int) }\n" + fake
	wantSharedCases(t, []sharedCase{
		{"a field", clock + "type env struct{ clk clock }\nvar shared = env{clk: &fake{1}}\n", "shared.clk.Add(1)",
			"_ = shared.clk", "p.shared", "writes through f"},
		{"an element", clock + "var shared = []clock{&fake{1}}\n", "shared[0].Add(1)", "_ = shared[0]", "p.shared",
			"writes through f"},
		{"a constructor's", clock + "func mk() clock { return &fake{1} }\nvar shared = mk()\n", "shared.Add(1)",
			"_ = shared", "p.shared", "writes through f"},
		{"through a local", clock + "var shared = []clock{&fake{1}}\n", "for _, c := range shared { c.Add(1) }",
			"_ = shared[0]", "p.shared", "writes through f"},
		{"production's interface", fake + "var shared prod.Clock = &fake{1}\n", "shared.Add(1)", "_ = shared",
			"p.shared", "writes through f"},
		{"production's type", "type setter interface { Set(); Get() int }\nvar shared = []setter{&prod.Box{N: 1}}\n", "shared[0].Set()", "_ = shared[0]", "p.shared", "runs (*example.com/m/prod.Box).Set, which writes through b"},
		{"a constraint", "type setter interface{ Set() }\nfunc reset[T setter](x T) { x.Set() }\nvar shared = []*prod.Box{{N: 1}}\n",
			"reset(shared[0])", "_ = reset[*prod.Box]; _ = shared[0].Get()", "p.shared",
			"calls (example.com/m/p.setter).Set on x"},
		{"printed", "type box struct{ n int }\nfunc (b *box) String() string { b.n++; return \"box\" }\nvar shared = []any{&box{1}}\n",
			"_ = fmt.Sprint(shared[0])", "_ = shared[0].(*box).n", "p.shared", "writes through b"},
		{"a fake that writes a variable of its own", "var calls int\ntype fake struct{}\nfunc (f fake) Do() { calls++ }\n" +
			"type doer interface{ Do() }\nvar shared doer = fake{}\n", "shared.Do()", "_, _ = calls, shared", "p.calls",
			"writes example.com/m/p.calls"},
		{"a method expression", fake + "var shared = &fake{1}\n", "(*fake).Add(shared, 1)", "_ = shared.n", "p.shared",
			"writes through f"},
		{"a result of an interface's method", fake + "type src interface{ Get() *fake }\ntype one struct{ k int }\n" +
			"func (o one) Get() *fake { return shared }\nvar shared = &fake{1}\n", "var s src = one{}; s.Get().n = 2",
			"var _ src = one{}; _ = shared.n", "p.shared", "writes through s.Get()"},
		{"two results handed on", fake + "func two() (*fake, int) { return shared, 1 }\nfunc put(f *fake, n int) { f.n = n }\n" +
			"var shared = &fake{1}\n", "put(two())", "put(two()); _ = shared.n", "p.shared",
			"hands the results of two() to put"},
		{"a result of a function's value", fake + "func one() *fake { return shared }\nvar shared = &fake{1}\n",
			"get := one; get().n = 2", "_ = one; _ = shared.n", "p.shared",
			"gives the function example.com/m/p.one, which returns it, as a value"},
		{"a function made by a call", "func counter() func() int { n := 0; return func() int { n++; return n } }\n" +
			"var shared = counter()\n", "shared()", "_ = shared != nil", "p.shared", "runs a function that a call made"},
		{"what another variable's initialiser gives", fake + "var one = &fake{1}\nfunc same() *fake { return one }\n" +
			"var two = same()\n", "two.n = 2", "_ = one.n; _ = two", "p.one", "writes example.com/m/p.two"},
		{"a value once made", fake + "var shared = " + onceName + ".OnceValue(func() *fake { return &fake{1} })\n", "shared().n = 2",
			"_ = shared().n", "p.shared", "writes through shared()"},
		{"a value once made, read", fake + "var shared = " + onceName + ".OnceValue(func() *fake { return &fake{1} })\n", "_ = shared().n",
			"_ = shared().n", "", ""},
		{"a time and a table beside it", "var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)\n" +
			"type row struct{ at time.Time; n int }\nfunc later(r row) row { r.at = r.at.Add(time.Second); r.n++; return r }\n",
			"r := later(row{at: start}); r.n = 2; _ = r.at.Unix()", "_ = later(row{at: start})", "", ""},
		{"its own type", fake + "var shared = &fake{1}\n", "shared.Add(1)", "_ = shared.Now()", "p.shared",
			"writes through f"},
		{"its own type, read", fake + "var shared = &fake{1}\n", "_ = shared.Now()", "_ = shared.Now()", "", ""},
		{"a fake both read", clock + "var shared = []clock{&fake{1}}\n", "_ = shared[0].Now()", "_ = shared[0].Now()", "", ""},
		{"a library's type behind the test's interface", "type sink interface{ Write([]byte) (int, error) }\n" +
			"var shared sink = &bytes.Buffer{}\n", "_, _ = shared.Write(nil)", "_ = shared", "p.shared",
			"calls (example.com/m/p.sink).Write on shared"},
		{"a fake of the test's own", clock + "var start = []int{1}\n", "var c clock = &fake{start[0]}; c.Add(1)",
			"var c clock = &fake{start[0]}; _ = c.Now()", "", ""},
	})
}

// A value is followed only through the uses the check lists; one that goes anywhere else is as good as written.
func TestMoveOfATestGivingASharedVariableAwayIsRefused(t *testing.T) {
	t.Parallel()
	const fake = "type fake struct{ n int }\nfunc (f *fake) Add(d int) { f.n += d }\nvar shared = &fake{1}\n"
	const list, read = "type fake struct{ n int }\nvar shared = []*fake{{1}}\n", "_ = shared"
	wantSharedCases(t, []sharedCase{
		{"a literal's result", fake, "get := func() *fake { return shared }; get().n = 2", read, "p.shared",
			"returns shared from a function literal"},
		{"a literal's named result", fake, "get := func() (f *fake) { f = shared; return }; get().n = 2", read, "p.shared",
			"returns it from a function literal"},
		{"a map's key", fake, "m := map[*fake]bool{}; m[shared] = true\n\tfor f := range m { f.n = 2 }", read, "p.shared",
			"writes through f"},
		{"a panic", fake, "defer func() { recover().(*fake).n = 2 }(); panic(shared)", read, "p.shared", "calls panic on shared"},
		{"a channel", fake, "c := make(chan *fake, 1); c <- shared; (<-c).n = 2", read, "p.shared",
			"uses shared in a way this check does not follow"},
		{"what a channel holds", "var shared = make(chan int, 1)\n", "_ = <-shared", "_ = len(shared)", "p.shared",
			"receives from shared"},
		{"a range of a channel", "var shared = make(chan int, 1)\n", "for range shared { break }", "_ = len(shared)", "p.shared",
			"receives from shared"},
		{"a field's function", fake, "h := struct{ f func(*fake) }{func(f *fake) { f.n = 2 }}; h.f(shared)", read, "p.shared",
			"hands shared to the function h.f"},
		{"a converted function", fake + "type visit func(*fake)\nfunc give(f *fake, v visit) { v(f) }\n",
			"give(shared, visit(func(f *fake) { f.n = 2 }))", "_ = give; _ = shared", "p.shared", "writes through f"},
		{"a method in parentheses", fake, "(shared.Add)(1)", read, "p.shared", "writes through f"},
		{"a copy of references", list, "c := make([]*fake, 1); copy(c, shared); c[0].n = 2", read, "p.shared", "writes through c[0]"},
		{"an embedded pointer", fake, "o := struct{ *fake; k int }{shared, 1}; o.n = 2", read, "p.shared", "writes through o"},
		{"an error set elsewhere", "type myErr struct{ n int }\nfunc (e *myErr) Error() string { return \"e\" }\n" +
			"var shared error = &myErr{1}\n", "to := new(*myErr); _ = errors.As(shared, to); (*to).n = 2", read, "p.shared",
			"puts shared in to"},
		{"its own part of a struct", fake, "o := struct{ *fake; k int }{shared, 1}; o.k = 2; q := &o; q.k = 3", read, "", ""},
		{"a key looked up", fake, "m := map[*fake]bool{}; _ = m[shared]; delete(m, shared)", read, "", ""},
		{"a table's functions", "var shared = []struct{ name string; run func(*testing.T) }{{\"a\", func(*testing.T) {}}}\n",
			"for _, c := range shared { t.Run(c.name, c.run); c.run(t) }", "for _, c := range shared { c.run(t) }", "", ""},
	})
}

// A visitor runs the function it is given on what it visits.
func TestMoveOfATestVisitingASharedVariableIsRefused(t *testing.T) {
	t.Parallel()
	const reg, first, set = "var reg = prod.NewReg()\n", "_ = reg.First().N", "func(b *prod.Box) { b.N = 2 }"
	const each = "func each[T any](m map[string]T, f func(T)) {\n\tfor _, x := range m {\n\t\tf(x)\n\t}\n}\n"
	const box = "type box struct{ n int }\nvar tbl = map[string]*box{\"a\": {1}}\n"
	wantSharedCases(t, []sharedCase{
		{"a method", reg, "reg.Each(" + set + ")", first, "p.reg", "writes through b"},
		{"a function", reg, "prod.Walk(reg, " + set + ")", first, "p.reg", "writes through b"},
		{"a production function's value", reg, "reg.Each(prod.Set)", first, "p.reg",
			"runs example.com/m/prod.Set, which writes through b"},
		{"a local function", reg, "f := " + set + "\n\treg.Each(f)", first, "p.reg", "writes through b"},
		{"a map of slices", "var tbl = map[string][]*prod.Box{\"a\": {{N: 1}}}\n", "for _, s := range tbl { prod.Visit(s, " + set + ") }", `_ = tbl["a"][0].N`, "p.tbl", "writes through b"},
		{"the function in its own field", "var eng = &prod.Eng{Box: &prod.Box{N: 1}, Do: prod.Set}\n", "eng.Run()",
			"_ = eng.Box.N", "p.eng", "runs (*example.com/m/prod.Eng).Run, which hands e.Box to the function e.Do"},
		{"a generic helper", box + each, "each(tbl, func(b *box) { b.n = 2 })", `_ = each[int]; _ = tbl["a"].n`, "p.tbl",
			"writes through b"},
		{"an iterator", reg, "for b := range reg.All() { b.N = 2 }", first, "p.reg",
			"runs (*example.com/m/prod.Reg).All, which hands it to the function yield, which may be any"},
		{"production's own boxes", "func n() int { return prod.OwnN() }\n", "prod.Own(" + set + ")", "_ = n()", "prod.own",
			"writes through b"},
		{"a library's", box, "slices.SortedFunc(maps.Values(tbl), func(a, b *box) int { a.n = 2; return 0 })",
			`_ = tbl["a"].n`, "p.tbl", "writes through a"},
		{"that reads", reg, "n := 0; reg.Each(func(b *prod.Box) { n += b.N }); prod.Walk(reg, prod.Look)", first, "", ""},
		{"that reads production's own", "func n() int { return prod.OwnN() }\n", "prod.Own(prod.Look)", "_ = n()", "", ""},
		{"of the test's own", reg, "prod.NewReg().Each(" + set + "); _ = reg.First().N", first, "", ""},
	})
}

// An error of a type of its own is memory its holders share, as any pointer is.
func TestMoveOfATestChangingASharedErrorIsRefused(t *testing.T) {
	t.Parallel()
	const own = "type myErr struct{ n int }\nfunc (e *myErr) Error() string { return \"e\" }\nvar errX error = &myErr{1}\n"
	const read = "_ = errX.(*myErr).n"
	wantSharedCases(t, []sharedCase{
		{"at once", own, "errX.(*myErr).n = 2", read, "p.errX", "writes example.com/m/p.errX"},
		{"through a local", own, "err := errX; if e, ok := err.(*myErr); ok { e.n = 2 }", read, "p.errX",
			"writes through e"},
		{"errors.As of a wrap", own, "err := fmt.Errorf(\"x: %w\", errX)\n\tvar e *myErr\n\tif errors.As(err, &e) { e.n = 2 }",
			read, "p.errX", "writes through e"},
		{"errors.AsType of a local", own, "err := errX\n\tif e, ok := errors.AsType[*myErr](err); ok { e.n = 2 }", read,
			"p.errX", "writes through e"},
		{"a type switch", own, "switch e := errX.(type) { case *myErr: e.n = 2 }", read, "p.errX", "writes through e"},
		{"errors.Join", own, "err := errors.Join(errX)\n\tif e, ok := errors.AsType[*myErr](err); ok { e.n = 2 }", read,
			"p.errX", "writes through e"},
		{"in a table", own, "for _, c := range []struct{ err error }{{errX}} { c.err.(*myErr).n = 2 }", read, "p.errX",
			"writes through c.err.(*myErr)"},
		{"in production", "var errX error = &prod.Err{N: 1}\n", "prod.Mark(errX)", "_ = errX.(*prod.Err).N", "p.errX",
			"runs example.com/m/prod.Mark, which writes through e"},
		{"its Error method", "type myErr struct{ n int }\nfunc (e *myErr) Error() string { e.n++; return \"e\" }\n" +
			"var errX error = &myErr{1}\n", "t.Log(errX)", read, "p.errX", "writes through e"},
		{"compared and printed", own, "err := fmt.Errorf(\"x: %w\", errX)\n\tif !errors.Is(err, errX) || errX == nil { " +
			"t.Fatal(err, errX) }", read, "", ""},
		{"a plain one", "var errX = errors.New(\"x\")\n", "for _, want := range []error{errX, nil} {\n\t\t" +
			"if err := fmt.Errorf(\"x: %w\", want); errors.Is(err, errX) { t.Log(err.Error()) }\n\t}", "_ = errX", "", ""},
	})
}

// What a test sets for the whole process stays set for the tests that run after it, in its own binary alone.
func TestMoveOfATestBesideOneThatSetsTheProcessIsRefused(t *testing.T) {
	t.Parallel()
	const name, read = "const name = \"CEP_X\"\n", "if v, _ := os.LookupEnv(name); v == \"2\" { t.Fatal(v) }"
	const tail = " for the tests that run after it in p's test binary; a moved test, and those beside it, may change it " +
		"with t.Setenv or t.Chdir, which set it back"
	for _, tc := range []struct {
		name, decls, body, reader string
		want                      []string
	}{
		{"os.Setenv", name, `_ = os.Setenv(name, "2")`, read, []string{"TestA calls os.Setenv, which changes the environment"}},
		{"os.Setenv set back", name, `defer os.Unsetenv(name); _ = os.Setenv(name, "2")`, read,
			[]string{"TestA calls os.Setenv, which changes the environment"}},
		{"as a value", name, `set := os.Setenv; _ = set(name, "2")`, read, []string{"TestA calls os.Setenv, which changes the environment"}},
		{"in a helper", name + "func set() { _ = os.Unsetenv(name) }\n", "set()", "_ = set; _ = name",
			[]string{"TestA calls os.Unsetenv, which changes the environment", "TestB calls os.Unsetenv, which changes the environment"}},
		{"the standard logger", name, "log.SetOutput(nil); _ = name", "_ = name",
			[]string{"TestA calls log.SetOutput, which changes the standard logger"}},
		{"a staying test", name, read, `_ = os.Setenv(name, "2")`, []string{"TestB calls os.Setenv, which changes the environment"}},
		{"a staying test's directory", name, read, `_ = os.Chdir(name)`,
			[]string{"TestB calls os.Chdir, which changes the working directory"}},
		{"t.Setenv", name, `t.Setenv(name, "2")`, read, nil},
		{"a command's own", name, `c := exec.Command("env"); c.Env = []string{name + "=2"}; c.Dir = t.TempDir()`, read, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := sharedOutcome(t, sharedCase{name: tc.name, decls: tc.decls, body: tc.body, reader: tc.reader})
			var want []string
			for _, how := range tc.want {
				want = append(want, "writes p -> q: example.com/m/p."+how+tail)
			}
			refusedOnly(t, o, want...)
		})
	}
}
