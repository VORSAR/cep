package main

import "testing"

// p and q each have a directory sub, so the word is the name of one; production code that opens nothing takes it for a
// word.
func TestMoveGivingAWordToProductionThatOpensNothingIsEqual(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Word", `func Is(k string) bool { return k == "sub" }`, `if !p.Is("sub") { t.Fatal("none") }`},
		{"Dotted", `func IsDot(k []byte) bool { return bytes.Equal(k, []byte("./x")) }`,
			`if !p.IsDot([]byte("./x")) { t.Fatal("none") }`},
		{"Made", `type Rule struct{ name string }
func New(n string) *Rule { return &Rule{name: n} }
func (r *Rule) Len() int { return len(r.name) }`, `if r := p.New("sub"); r.Len() != 3 { t.Fatal("none") }`},
		{"Raised", `func Upper(s string) string { return strings.ToUpper(s) }`, `if p.Upper("sub") != "SUB" { t.Fatal("none") }`},
		{"Found", `var words = map[string]int{"sub": 1}
func Find(s string) (int, bool) { n, ok := words[s]; return n, ok }`, `if n, ok := p.Find("sub"); !ok || n != 1 { t.Fatal("none") }`},
		{"Refused", `func Check(s string) error { if s == "sub" { return fmt.Errorf("a reserved word: %s", s) }; return nil }`,
			`if err := p.Check("sub"); err == nil || err.Error() != "a reserved word: sub" { t.Fatal(err) }`},
		{"Shown", `func Show(s string) string { var b strings.Builder; fmt.Fprintf(&b, "-%s", s); return b.String() }`,
			`if p.Show("sub") != "-sub" { t.Fatal("none") }`},
		{"Beside", `func Has(n string) bool { _, err := os.Stat(n); return err == nil }`,
			`if !p.Is("sub") || !p.Has(t.TempDir()) { t.Fatal("none") }`},
	}
	wantStarts(t, startLines(t, "bytes fmt os strings", "", cases), cases, "")
}

// Production code opens nothing, but the word comes back to the test, which opens it.
func TestMoveOpeningAWordThatProductionKeepsIsRefused(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Returned", `func Same(s string) string { return s }`, `_, _ = os.Stat(p.Same("sub") + "/bad.txt")`},
		{"Field", `type Rule struct{ Dir string }
func New(d string) Rule { return Rule{Dir: d} }`, `r := p.New("sub"); _, _ = os.Stat(r.Dir + "/bad.txt")`},
		{"List", `func List(d string) ([]string, error) { return []string{d}, nil }`,
			`l, err := p.List("sub"); if err != nil { t.Fatal(err) }; _, _ = os.Stat(l[0] + "/bad.txt")`},
		{"Callback", `func Each(s string, f func(string)) { f(s) }`, `p.Each("sub", func(d string) { _, _ = os.Stat(d + "/bad.txt") })`},
		{"Predicate", `func Any(s string, f func(string) bool) bool { return slices.ContainsFunc([]string{s}, f) }`,
			`_ = p.Any("sub", func(d string) bool { _, err := os.Stat(d + "/bad.txt"); return err == nil })`},
		{"Writer", `func Put(w io.Writer, s string) { _, _ = io.WriteString(w, s) }`,
			`var b strings.Builder; p.Put(&b, "sub"); _, _ = os.Stat(b.String() + "/bad.txt")`},
		{"Map", `func Store(m map[string]string, s string) { m["a"] = s }`,
			`m := map[string]string{}; p.Store(m, "sub"); _, _ = os.Stat(m["a"] + "/bad.txt")`},
		{"Channel", `func Send(c chan string, s string) { c <- s }`,
			`c := make(chan string, 1); p.Send(c, "sub"); _, _ = os.Stat(<-c + "/bad.txt")`},
		{"Package", `var Kept string
func Keep(s string) { Kept = s }`, `p.Keep("sub")`},
		{"Environment", `func Set(s string) { _ = os.Setenv("CEP_DIR", s) }`, `p.Set("sub")`},
	}
	wantStarts(t, startLines(t, "io os slices", "os strings", cases), cases, "moved")
}

// What production code holds of the word is no text this check follows, or the test gives it only later.
func TestMoveOpeningAWordThatProductionHoldsIsRefused(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Error", `func Fail(d string) error { return errors.New(d) }`, `_, _ = os.Stat(p.Fail("sub").Error() + "/bad.txt")`},
		{"Receiver", `type Box struct{ dir string }
func (b *Box) Set(d string) { b.dir = d }
func (b *Box) Dir() string { return b.dir }`, `var b p.Box; b.Set("sub"); _, _ = os.Stat(b.Dir() + "/bad.txt")`},
	}
	lines := startLines(t, "errors", "os", cases)
	wantStarts(t, lines, cases[:1], "opens a path whose start is not known to be the same from every package, which production")
	wantStarts(t, lines, cases[1:], "leaves dir empty, with which production code starts a path")
}
