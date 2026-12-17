package main

import (
	"fmt"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// The write cases move TestA from p_test to q_test. Both reach package p's exported variables; TestP, which stays in
// p_test, reads them.

// sharedProd is package p's production file: the variables the cases write and read.
const sharedProd = `package p

import (
	"bytes"
	"errors"
)

type Cell struct{ N int }

func (c *Cell) Set(n int) { c.N = n }

func (c Cell) Get() int { return c.N }

type Setter interface{ Set(n int) }

type Bad struct{ N int }

func (*Bad) Error() string { return "bad" }

type Holder struct{ V any }

func Hold(Holder) {}

type Reg struct{ All []*Cell }

func (r *Reg) Add(c *Cell) { r.All = append(r.All, c) }

func (r *Reg) Get() *Cell { return r.All[0] }

func NewReg(c *Cell) *Reg {
	r := &Reg{}
	r.All = append(r.All, c)
	return r
}

func Opt(c *Cell) func(*Reg) { return func(r *Reg) { r.All = append(r.All, c) } }

func With(opts ...func(*Reg)) *Reg {
	r := &Reg{}
	for _, o := range opts {
		o(r)
	}
	return r
}

func Again() *Cell { return Cells() }

func Bump(a struct{ C *Cell }) { a.C.N++ }

func Put(m map[string]*Cell, c *Cell) { m["a"] = c }

func SendOn(to chan<- *Cell, c *Cell) { to <- c }

type Pusher interface{ Push(*Cell) }

func PushTo(to Pusher, c *Cell) { to.Push(c) }

func Iter(cells []*Cell) func(func(*Cell) bool) {
	return func(yield func(*Cell) bool) {
		for _, c := range cells {
			if !yield(c) {
				return
			}
		}
	}
}

func SetAll(all ...any) {
	for _, v := range all {
		v.(Setter).Set(2)
	}
}

var (
	Count  int
	Order  = []int{2, 1}
	Lines  = [][]byte{[]byte("a"), []byte("b")}
	Names  = map[string]int{"a": 1}
	Shared = &Cell{N: 1}
	Value  Cell
	Alias  = &Count
	Same   = Shared
	Log    bytes.Buffer
	ErrBad = errors.New("bad")

	ErrOwn error = &Bad{N: 1}
)

func SetCount(n int) { Count = n }

func Cells() *Cell { return Shared }

func Find(name string) *Cell {
	for _, c := range []*Cell{Shared} {
		if name != "" {
			return c
		}
	}
	found := Shared
	return found
}

func Itself(c *Cell) *Cell { return c }

func Each(cells []*Cell, f func(*Cell)) {
	for _, c := range cells {
		f(c)
	}
}

func Len(line []byte) int { return len(line) }

func First(xs []int) int { return xs[0] }

func Fill(xs []int) { xs[0] = 9 }

func FillAll(xs []int) {
	rest := xs[0:]
	Fill(rest)
}

func Forget(name string) {
	names := Names
	delete(names, name)
}
`

// importerFile is a test file of package pkg that imports package p and the named standard packages, holding decls.
func importerFile(pkg, imports, decls string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\nimport (\n", pkg)
	for _, im := range strings.Fields(imports + " testing") {
		fmt.Fprintf(&b, "\t%q\n", im)
	}
	fmt.Fprintf(&b, "\n\t\"example.com/m/p\"\n)\n\n%s\n", decls)
	return b.String()
}

// writeOutcome is the move of TestA, whose statements are body, beside TestP, whose statements are reader: TestA's
// file holds the helpers too, which move with it, as decls names them.
func writeOutcome(t *testing.T, imports, body, helpers, reader string, decls ...string) renameOutcome {
	t.Helper()
	moved := "func TestA(t *testing.T) {\n" + body + "\n}\n" + helpers
	both := []string{"p/p.go", sharedProd, "p/b_test.go",
		importerFile("p_test", "", "func TestP(t *testing.T) {\n"+reader+"\n}\n"), "q/q.go", "package q\n"}
	before := append([]string{"p/a_test.go", importerFile("p_test", imports, moved)}, both...)
	after := append([]string{"q/a_test.go", importerFile("q_test", imports, moved)}, both...)
	return runMoveOutcome(t, before, after, testMove{from: "p", to: "q", decls: append([]string{"p/p_test.TestA"},
		decls...)})
}

// runMoveOutcome proves one move over the before and after path, source pairs. What a package does at start-up is not
// loaded: the cases change none of the packages a test binary links.
func runMoveOutcome(t *testing.T, before, after []string, mv testMove) renameOutcome {
	t.Helper()
	fset := token.NewFileSet()
	b, _ := builtSide(t, fset, before)
	a, _ := builtSide(t, fset, after)
	o, err := compareKindSides(b, a, &renameMap{schema: 2, moves: []testMove{mv}}, fset)
	if err != nil {
		t.Fatalf("compareKindSides: %v", err)
	}
	return o
}

// writeRefusal is the refusal of TestA writing the variable of package p as how says, TestP reading it.
func writeRefusal(variable, how string) string {
	return "writes p -> q: example.com/m/p_test.TestA " + how + ", and example.com/m/p_test.TestP, in p's test binary, " +
		"reads " + variable + "; a moved test may write a package-level variable, or use one in a way this check does not " +
		"follow, only when no other test of its source's or its destination's binary reads it"
}

// Each case writes a variable TestP reads, so run with go test TestP sees the write before the move and not after it.
func TestMoveOfATestWritingAVariableAStayingTestReadsIsRefused(t *testing.T) {
	t.Parallel()
	const p = "example.com/m/p."
	for _, tc := range []struct{ name, imports, body, reader, variable, how string }{
		{"assigned", "", "p.Count = 1", "_ = p.Count", p + "Count", "writes " + p + "Count"},
		{"incremented in a subtest", "", `t.Run("x", func(t *testing.T) { p.Count++ })`, "_ = p.Count", p + "Count",
			"writes " + p + "Count"},
		{"an element", "", "p.Order[0] = 3", "_ = p.First(p.Order)", p + "Order", "writes " + p + "Order"},
		{"through a local", "", `m := p.Names; m["a"] = 2`, `_ = p.Names["a"]`, p + "Names", "writes through m"},
		{"through a pointer", "", "c := &p.Count; *c = 2", "_ = p.Count", p + "Count", "writes through c"},
		{"through a range", "", "for _, c := range []*p.Cell{p.Shared} { c.N = 2 }", "_ = p.Shared.N", p + "Shared",
			"writes through c"},
		{"through another variable", "", "*p.Alias = 2", "_ = p.Count", p + "Count", "writes " + p + "Alias"},
		{"of a variable another holds", "", "p.Shared.N = 2", "_ = p.Same.N", p + "Shared", "writes " + p + "Shared"},
		{"through a function's result", "", "p.Cells().N = 2", "_ = p.Shared.N", p + "Shared",
			"writes through p.Cells()"},
		{"through a longer function's result", "", `p.Find("a").N = 2`, "_ = p.Shared.N", p + "Shared",
			"writes through p.Find(\"a\")"},
		{"through a function's returned parameter", "", "p.Itself(p.Shared).N = 2", "_ = p.Shared.N", p + "Shared",
			"writes through p.Itself(p.Shared)"},
		{"in a production function's callback", "", "p.Each([]*p.Cell{p.Shared}, func(c *p.Cell) { c.N = 2 })",
			"_ = p.Shared.N", p + "Shared", "writes through c"},
		{"in a production function", "", "p.SetCount(2)", "_ = p.Count", p + "Count",
			"runs " + p + "SetCount, which writes " + p + "Count"},
		{"through a production parameter", "", "p.Fill(p.Order)", "_ = p.Order[0]", p + "Order",
			"runs " + p + "Fill, which writes through xs"},
		{"through a production function's callee", "", "p.FillAll(p.Order)", "_ = p.Order[0]", p + "Order",
			"runs " + p + "Fill, which writes through xs"},
		{"by a production function's local", "", `p.Forget("a")`, "_ = len(p.Names)", p + "Names",
			"runs " + p + "Forget, which calls delete on names"},
		{"through a receiver", "", "p.Value.Set(2)", "_ = p.Value.N", p + "Value",
			"runs (*" + p + "Cell).Set, which writes through c"},
		{"through an interface", "", "var s p.Setter = p.Shared; s.Set(2)", "_ = p.Shared.N", p + "Shared",
			"calls (" + p + "Setter).Set on s"},
		{"through a closure's parameter", "", "set := func(c *p.Cell) { c.N = 2 }; set(p.Shared)", "_ = p.Shared.N",
			p + "Shared", "writes through c"},
		{"through a field a helper sets", "", "var h struct{ m map[string]int }\nhold := func(m *map[string]int) " +
			"{ *m = p.Names }\nhold(&h.m)\nh.m[\"a\"] = 2", `_ = p.Names["a"]`, p + "Names", "puts p.Names in *m"},
		{"deleted", "", `delete(p.Names, "a")`, "_ = len(p.Names)", p + "Names", "calls delete on p.Names"},
		{"in the standard library", "slices", "slices.Sort(p.Order)", "_ = p.Order[0]", p + "Order",
			"calls slices.Sort on p.Order"},
		{"by a standard method", "", `p.Log.WriteString("x")`, "_ = p.Log.Len()", p + "Log",
			"calls (*bytes.Buffer).WriteString on p.Log"},
		{"in a callback", "slices", "for range slices.Values([]int{1}) {}\nslices.IndexFunc([]*p.Cell{p.Shared}, " +
			"func(c *p.Cell) bool { c.N = 2; return true })", "_ = p.Shared.N", p + "Shared", "writes through c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			refusedOnly(t, writeOutcome(t, tc.imports, tc.body, "", tc.reader), writeRefusal(tc.variable, tc.how))
		})
	}
}

// No case writes a variable another test reads.
func TestMoveOfATestWritingNothingAnotherTestReadsIsEqual(t *testing.T) {
	t.Parallel()
	const reader = `_, _, _, _ = p.Order[0], p.Names["a"], p.Shared.N, p.ErrBad`
	for _, tc := range []struct{ name, imports, body, reader string }{
		{"reads alone", "errors reflect slices", `_, _ = p.First(p.Order), p.Shared.Get()
	if !slices.Contains(p.Order, 1) || !reflect.DeepEqual(p.Names, map[string]int{"a": 1}) || errors.Is(nil, p.ErrBad) {
		t.Fatal(p.Order, p.ErrBad)
	}`, reader},
		{"writes a clone", "slices", "xs := slices.Clone(p.Order); xs[0] = 3; p.Fill(xs); slices.Sort(xs)", reader},
		{"writes a copied value", "", "c := *p.Shared; c.N = 2; c.Set(3)", reader},
		{"writes a field beside a reference", "", "c := struct{ err error; n int }{err: p.ErrBad}; c.n = 1; _ = c", reader},
		{"rebinds a local", "", "m := p.Names; m = nil; _ = m", reader},
		{"writes what only it reads", "", "p.Count = 2; if p.Count != 2 { t.Fatal() }", reader},
		{"sets what another test only sets", "", "p.Count = 2", "p.Count = 3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			noOutcome(t, writeOutcome(t, tc.imports, tc.body, "", tc.reader))
		})
	}
}

// The write is in a helper that moves with the test, of the variable it names or of the one the test passes it.
func TestMoveOfATestWhoseMovedHelperWritesASharedVariableIsRefused(t *testing.T) {
	t.Parallel()
	refusedOnly(t, writeOutcome(t, "", "fill(p.Order)", "\nfunc fill(xs []int) { xs[0] = 9 }\n", "_ = p.Order[0]",
		"p/p_test.fill"), writeRefusal("example.com/m/p.Order", "writes through xs"))
	refusedOnly(t, writeOutcome(t, "", "bump()", "\nvar bump = func() { p.Count++ }\n", "_ = p.Count", "p/p_test.bump"),
		writeRefusal("example.com/m/p.Count", "writes example.com/m/p.Count"))
	refusedOnly(t, writeOutcome(t, "", "bump()", "\nfunc bump() { p.Count++ }\n", "_ = p.Count", "p/p_test.bump"),
		writeRefusal("example.com/m/p.Count", "writes example.com/m/p.Count"))
}

// countFile is package pkg's test file holding the variable count and extra declarations.
func countFile(pkg, extra string) string {
	return "package " + pkg + "\n\nimport \"testing\"\n\nvar count = 0\n\nfunc Test" + strings.ToUpper(pkg) +
		"(t *testing.T) {\n\t" + extra + "\n}\n"
}

// copiedCount is the move of TestA, whose statement is body, from p to q, with count listed as a copy, p's and q's
// staying files given.
func copiedCount(t *testing.T, body, pFile, qFile string) renameOutcome {
	t.Helper()
	testA := func(pkg string) string {
		return "package " + pkg + "\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { " + body + " }\n"
	}
	both := []string{"p/p.go", "package p\n", "p/b_test.go", pFile, "q/q.go", "package q\n", "q/b_test.go", qFile}
	return runMoveOutcome(t, append([]string{"p/a_test.go", testA("p")}, both...),
		append([]string{"q/a_test.go", testA("q")}, both...), testMove{from: "p", to: "q", decls: []string{"p/p.TestA"},
			copies: []pathMove{{from: "p/p.count", to: "q/q.count"}}})
}

// No test of p but TestA uses count, which its TestMain keeps there. q already holds its own count, which TestQ reads:
// run with go test, TestQ sees TestA's write only after the move.
func TestMoveOfATestWritingACopyTheDestinationReadsIsRefused(t *testing.T) {
	t.Parallel()
	main := "\n}\n\nfunc TestMain(m *testing.M) {\n\tcount = 1\n\tm.Run()"
	refusedOnly(t, copiedCount(t, "count++", countFile("p", main),
		countFile("q", "if count > 1 {\n\t\tt.Fatal(count)\n\t}"+main)),
		"writes p -> q: example.com/m/q.TestA writes example.com/m/q.count, and example.com/m/q.TestQ, in q's test "+
			"binary, reads example.com/m/q.count; a moved test may write a package-level variable, or use one in a way "+
			"this check does not follow, only when no other test of its source's or its destination's binary reads it")
}

// TestMain sets count up in both packages: it is the binary's harness, no test that reads what TestA writes.
func TestMoveOfATestWritingWhatTestMainSetsUpIsEqual(t *testing.T) {
	t.Parallel()
	main := "\n}\n\nfunc TestMain(m *testing.M) {\n\tcount = 1\n\tif count == 1 {\n\t\tm.Run()\n\t}"
	noOutcome(t, copiedCount(t, "count++", countFile("p", main), countFile("q", main)))
}

// TestMain alone writes count; the moved test and the staying ones read it.
func TestMoveOfATestReadingWhatTestMainWritesIsEqual(t *testing.T) {
	t.Parallel()
	const read = "_ = count\n}\n\nfunc TestMain(m *testing.M) {\n\tcount = 1\n\tm.Run()"
	noOutcome(t, copiedCount(t, "_ = count", countFile("p", read), countFile("q", read)))
}

// readRefusal is the refusal of TestA reading the variable of package p that TestP writes as how says.
func readRefusal(variable, how string) string {
	return "writes p -> q: example.com/m/p_test.TestA reads " + variable + ", and example.com/m/p_test.TestP, in p's " +
		"test binary, " + how + "; a moved test may read a package-level variable only when no test its source's binary " +
		"keeps or its destination's holds writes it, or uses it in a way this check does not follow"
}

// Each case is the reverse: TestP, which stays, writes what TestA reads, so run with go test TestA sees the write
// before the move and not after it.
func TestMoveOfATestReadingAVariableAStayingTestWritesIsRefused(t *testing.T) {
	t.Parallel()
	const p = "example.com/m/p."
	for _, tc := range []struct{ name, body, writer, variable, how string }{
		{"assigned", "if p.Count != 0 { t.Fatal(p.Count) }", "p.Count = 1", p + "Count", "writes " + p + "Count"},
		{"through a local", `_ = p.Names["a"]`, `m := p.Names; m["a"] = 2`, p + "Names", "writes through m"},
		{"of a variable another holds", "_ = p.Same.N", "p.Shared.N = 2", p + "Shared", "writes " + p + "Shared"},
		{"in a production function", "_ = p.Count", "p.SetCount(2)", p + "Count",
			"runs " + p + "SetCount, which writes " + p + "Count"},
		{"through a production parameter", "_ = p.First(p.Order)", "p.Fill(p.Order)", p + "Order",
			"runs " + p + "Fill, which writes through xs"},
		{"by a standard method", "_ = p.Log.Len()", `p.Log.WriteString("x")`, p + "Log",
			"calls (*bytes.Buffer).WriteString on p.Log"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			refusedOnly(t, writeOutcome(t, "", tc.body, "", tc.writer), readRefusal(tc.variable, tc.how))
		})
	}
}

// q's own count, which TestQ sets, is the one TestA reads after the move.
func TestMoveOfATestReadingACopyTheDestinationWritesIsRefused(t *testing.T) {
	t.Parallel()
	main := "\n}\n\nfunc TestMain(m *testing.M) {\n\tcount = 1\n\tm.Run()"
	refusedOnly(t, copiedCount(t, "_ = count", countFile("p", main), countFile("q", "count = 2"+main)),
		"writes p -> q: example.com/m/q.TestA reads example.com/m/q.count, and example.com/m/q.TestQ, in q's test "+
			"binary, writes example.com/m/q.count; a moved test may read a package-level variable only when no test "+
			"its source's binary keeps or its destination's holds writes it, or uses it in a way this check does not follow")
}

// The staying test writes memory of its own or a copy.
func TestMoveOfATestReadingNothingAnotherTestWritesIsEqual(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body, writer string }{
		{"own memory", `_, _ = p.Order[0], p.Names["a"]`, `xs := []int{2, 1}; xs[0] = p.Order[0]
	m := map[string]int{}; m["a"] = p.Names["a"]; p.Fill(xs)`},
		{"a copied value", "_ = p.Shared.N", "c := *p.Shared; c.N = 2; c.Set(3)"},
		{"a spread copy", "_ = p.Order[0]", "xs := append([]int(nil), p.Order...); xs[0] = 4"},
		{"a field beside the variable", `_ = p.Names["a"]`, `c := &struct{ names map[string]int; cells []*p.Cell }{names: p.Names}
	c.cells = []*p.Cell{{N: 1}}; c.cells[0].N = 2`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			noOutcome(t, writeOutcome(t, "", tc.body, "", tc.writer))
		})
	}
}

// What a variable the test reads did when the binary started is no write of the test's: step counts in p.Count before
// any test runs.
func TestMoveOfATestReadingAVariableWhoseStartUpWroteIsNoWrite(t *testing.T) {
	t.Parallel()
	o := writeOutcome(t, "", "_ = start", "\nvar start = step()\n\nfunc step() int { p.Count++; return p.Count }\n",
		"_ = p.Count", "p/p_test.start", "p/p_test.step")
	for _, r := range o.refused {
		if strings.HasPrefix(r, "writes ") {
			t.Errorf("refused %q; want no run-time write", r)
		}
	}
}

// The staying test hands memory of its own and the variable's to the same helper: it appends to its own line, whose
// spare memory no other code holds, and writes a map and a cell that no part of the variable can be, by their types.
func TestMoveOfATestReadingWhatAnotherTestKeepsApartIsEqual(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body, writer string }{
		{"a line of its own", "_ = p.Len(p.Lines[0])", `read := func(line []byte) int { return p.Len(line[:0]) }
	var line []byte
	for range 3 {
		line = append(line, 'x')
	}
	read(line)
	for _, l := range append(append([][]byte{}, p.Lines...), line) {
		read(l)
	}`},
		{"another part of one struct", `_ = p.Names["a"]`, `type holder struct {
		names map[string]int
		cells []*p.Cell
		seen  map[string]bool
	}
	h := &holder{names: p.Names, cells: []*p.Cell{{N: 1}}, seen: map[string]bool{}}
	h.cells[0].N = 2
	h.seen["a"] = true
	delete(h.seen, "a")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			noOutcome(t, writeOutcome(t, "", tc.body, "", tc.writer))
		})
	}
}

// The same shapes writing what the variable does hold stay refused: a line cut short and appended to, and the map.
func TestMoveOfATestReadingWhatAnotherTestWritesBesideItsOwnIsRefused(t *testing.T) {
	t.Parallel()
	const p = "example.com/m/p."
	for _, tc := range []struct{ name, body, writer, variable, how string }{
		{"a line cut short", "_ = p.Len(p.Lines[0])", `for _, l := range append([][]byte{}, p.Lines...) {
		_ = append(l[:0], 'x')
	}`, p + "Lines", "calls append on l[:0]"},
		{"the variable's part of one struct", `_ = p.Names["a"]`, `h := &struct{ names map[string]int; seen map[string]bool }{names: p.Names}
	h.names["a"] = 2`, p + "Names", "writes through h.names"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			refusedOnly(t, writeOutcome(t, "", tc.body, "", tc.writer), readRefusal(tc.variable, tc.how))
		})
	}
}

// A library function that only reads its argument, or writes behind another of its arguments, writes no table it is
// given; the argument it does write behind stays a write.
func TestMoveOfATestPassingASharedTableToALibraryReader(t *testing.T) {
	t.Parallel()
	const p = "example.com/m/p."
	for _, tc := range []struct{ name, imports, body, reader, variable, how string }{
		{"bytes.TrimSpace", "bytes", "_ = len(bytes.TrimSpace(p.Lines[0]))", "_ = p.Lines[0]", "", ""},
		{"sha256.Sum256", "crypto/sha256", "_ = sha256.Sum256(p.Lines[0])", "_ = p.Lines[0]", "", ""},
		{"hex.EncodeToString", "encoding/hex", "_ = hex.EncodeToString(p.Lines[0])", "_ = p.Lines[0]", "", ""},
		{"slices.BinarySearch", "slices", "_, _ = slices.BinarySearch(p.Order, 1)", "_ = p.Order[0]", "", ""},
		{"a ByteOrder's read", "encoding/binary", "_ = binary.BigEndian.Uint16(p.Lines[0])", "_ = p.Lines[0]", "", ""},
		{"json.Unmarshal's input", "encoding/json", "var n int\n\t_ = json.Unmarshal(p.Lines[0], &n)",
			"_ = p.Lines[0]", "", ""},
		{"fmt.Fprint's operands", "fmt strings", "var b strings.Builder\n\tfmt.Fprint(&b, p.Order)",
			"_ = p.Order[0]", "", ""},
		{"maps.Copy's source", "maps", "m := map[string]int{}\n\tmaps.Copy(m, p.Names)", `_ = p.Names["a"]`, "", ""},
		{"json.Unmarshal's target", "encoding/json", "_ = json.Unmarshal([]byte(\"[1]\"), &p.Order)",
			"_ = p.Order[0]", p + "Order", "calls encoding/json.Unmarshal on &p.Order"},
		{"fmt.Fprint's writer", "fmt", "fmt.Fprint(&p.Log, 1)", "_ = p.Log.Len()", p + "Log", "calls fmt.Fprint on &p.Log"},
		{"maps.Copy's destination", "maps", "maps.Copy(p.Names, map[string]int{\"b\": 1})", `_ = p.Names["a"]`,
			p + "Names", "calls maps.Copy on p.Names"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := writeOutcome(t, tc.imports, tc.body, "", tc.reader)
			o.refused = slices.DeleteFunc(o.refused, func(r string) bool { return !strings.HasPrefix(r, "writes ") })
			if tc.how == "" {
				noOutcome(t, o)
				return
			}
			refusedOnly(t, o, writeRefusal(tc.variable, tc.how))
		})
	}
}
