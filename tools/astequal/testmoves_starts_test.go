package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// startCase is a moved test and the production code it calls. All cases of a table are one move of one package, so no
// two declare the same name.
type startCase struct {
	test string // the test's name after Test
	prod string // production declarations
	body string // the test's code
}

// startLines are the lines of the move of every case's test, and of the helpers named, from p to q, by the test's
// name; a line of no test is under "".
func startLines(t *testing.T, prodImports, imports string, cases []startCase, helpers ...string) map[string][]string {
	t.Helper()
	var prod, tests strings.Builder
	mv := testMove{from: "p", to: "q"}
	for _, c := range cases {
		fmt.Fprintf(&prod, "%s\n\n", c.prod)
		fmt.Fprintf(&tests, "func Test%s(t *testing.T) { %s }\n\n", c.test, c.body)
		mv.decls = append(mv.decls, "p/p_test.Test"+c.test)
	}
	for _, helper := range helpers {
		name, _, _ := strings.Cut(strings.TrimPrefix(helper, "func "), "(")
		fmt.Fprintf(&tests, "%s\n\n", helper)
		mv.decls = append(mv.decls, "p/p_test."+name)
	}
	both := []string{"p/p.go", "package p\n\nimport (\n" + importLines(prodImports) + ")\n\n" + prod.String(),
		"q/q.go", "package q\n", "p/bad.txt", "x\n", "p/sub/bad.txt", "x\n", "q/sub/ok.txt", "x\n"}
	o := runMoveOutcome(t, append([]string{"p/a_test.go", importerFile("p_test", imports, tests.String())}, both...),
		append([]string{"q/a_test.go", importerFile("q_test", imports, tests.String())}, both...), mv)
	lines := map[string][]string{}
	for _, line := range slices.Concat(o.differ, o.refused) {
		_, rest, _ := strings.Cut(line, "p/p_test.Test")
		name, _, _ := strings.Cut(rest, " ")
		lines[name] = append(lines[name], line)
	}
	return lines
}

// importLines are the import specs of the packages named, a space between two.
func importLines(packages string) string {
	var specs strings.Builder
	for path := range strings.FieldsSeq(packages) {
		fmt.Fprintf(&specs, "\t%q\n", path)
	}
	return specs.String()
}

// wantStarts checks that each case's test has a line holding want, or, for no want, that no line is told at all.
func wantStarts(t *testing.T, lines map[string][]string, cases []startCase, want string) {
	t.Helper()
	if want == "" && len(lines) > 0 {
		t.Errorf("lines %q, want none", lines)
	}
	for _, c := range cases {
		holds := func(line string) bool { return strings.Contains(line, "Test"+c.test+" "+want) }
		if want != "" && !slices.ContainsFunc(lines[c.test], holds) {
			t.Errorf("Test%s: lines %q, want one holding %q", c.test, lines[c.test], want)
		}
	}
}

// Each test finds p's bad.txt before the move, by a name that production code holds, and not after it.
func TestMoveUsingProductionThatHoldsARelativeNameIsRefused(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"List", `var names = []string{"ok", "bad.txt"}
func List() bool { for _, n := range names { if _, err := os.Stat(n); err == nil { return true } }; return false }`,
			`_ = p.List()`},
		{"Patterns", `var patterns = [...]string{"*.txt"}
func Patterns() bool { for _, n := range patterns { if m, _ := filepath.Glob(n); len(m) > 0 { return true } }; return false }`,
			`_ = p.Patterns()`},
		{"Field", `type config struct{ path string }
var def = config{path: "bad.txt"}
func Field() bool { _, err := os.Stat(def.path); return err == nil }`, `_ = p.Field()`},
		{"Golden", `type Golden struct{ dir string }
var Std = Golden{dir: "testdata"}
func (g Golden) Has(n string) bool { _, err := os.Stat(filepath.Join(g.dir, n)); return err == nil }`, `_ = p.Std.Has("a")`},
		{"Map", `var files = map[string]string{"a": "bad.txt"}
func Map(k string) bool { _, err := os.Stat(files[k]); return err == nil }`, `_ = p.Map("a")`},
		{"Keys", `var known = map[string]int{"bad.txt": 1}
func Keys() bool { for n := range maps.Keys(known) { if _, err := os.Stat(n); err == nil { return true } }; return false }`,
			`_ = p.Keys()`},
		{"Value", `var named = func() string { return "bad.txt" }
func Value() bool { _, err := os.Stat(named()); return err == nil }`, `_ = p.Value()`},
		{"Bare", `func Bare() bool { n := func() (s string) { s = "bad.txt"; return }; _, err := os.Stat(n()); return err == nil }`,
			`_ = p.Bare()`},
		{"Second", `func two() (int, string) { return 1, "bad.txt" }
func Second() bool { _, n := two(); _, err := os.Stat(n); return err == nil }`, `_ = p.Second()`},
		{"SecondBare", `func pair() (ok bool, s string) { ok, s = true, "bad.txt"; return }
func SecondBare() bool { _, n := pair(); _, err := os.Stat(n); return err == nil }`, `_ = p.SecondBare()`},
		{"Or", `func Or(n string) bool { _, err := os.Stat(cmp.Or(n, "bad.txt")); return err == nil }`, `_ = p.Or("")`},
		{"Lower", `func Lower() bool { _, err := os.Stat(strings.ToLower("BAD") + ".txt"); return err == nil }`, `_ = p.Lower()`},
		{"Joined", `func Joined() bool { _, err := os.Stat(strings.Join([]string{"bad", "txt"}, ".")); return err == nil }`,
			`_ = p.Joined()`},
		{"Pointer", `func set(p *string) { *p = "bad.txt" }
func Pointer() bool { var n string; set(&n); _, err := os.Stat(n); return err == nil }`, `_ = p.Pointer()`},
		{"Channel", `func Channel() bool { c := make(chan string, 1); c <- "bad.txt"; _, err := os.Stat(<-c); return err == nil }`,
			`_ = p.Channel()`},
		{"Filled", `func fill(m map[string]string) { m["a"] = "bad.txt" }
func Filled() bool { m := map[string]string{"a": "/none"}; fill(m); _, err := os.Stat(m["a"]); return err == nil }`,
			`_ = p.Filled()`},
		{"Yield", `func each(yield func(string) bool) { _ = yield("bad.txt") }
func Yield() bool { for n := range each { if _, err := os.Stat(n); err == nil { return true } }; return false }`,
			`_ = p.Yield()`},
		{"Callback", `func exists(n string) bool { _, err := os.Stat(n); return err == nil }
func Callback() bool { return slices.ContainsFunc([]string{"bad.txt"}, exists) }`, `_ = p.Callback()`},
		{"Opener", `var open = os.Open
func Opener() bool { _, err := open("bad.txt"); return err == nil }`, `_ = p.Opener()`},
		{"Command", `func Command() string { b, _ := (&exec.Cmd{Path: "/bin/ls", Dir: "sub"}).Output(); return string(b) }`,
			`_ = p.Command()`},
		{"Left", `type Store struct{ Root, Name string }
func New() Store { return Store{Name: "x"} }
func (s Store) Has() bool { _, err := os.Stat(filepath.Join(s.Root, "bad.txt")); return err == nil }`, `_ = p.New().Has()`},
		{"Handed", `var Handed = "bad.txt"
func Has(n string) bool { _, err := os.Stat(n); return err == nil }`, `_ = p.Has(p.Handed)`},
	}
	lines := startLines(t, "cmp maps os os/exec path/filepath slices strings", "", cases)
	wantStarts(t, lines, cases, "uses production code that opens a relative name (p/p.go:")
}

// The start of each path is not known: it is computed, cut, or read from data.
func TestMoveUsingProductionWhosePathStartIsNotKnownIsRefused(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Split", `func Split() bool { _, f := filepath.Split("x/bad.txt"); _, err := os.Stat(f); return err == nil }`, `_ = p.Split()`},
		{"Rel", `func Rel() bool { r, _ := filepath.Rel("/", "/bad.txt"); _, err := os.Stat(r); return err == nil }`, `_ = p.Rel()`},
		{"Base", `func Base(n string) bool { _, err := os.Stat(filepath.Base(n)); return err == nil }`, `_ = p.Base("/bad.txt")`},
		{"Cut", `func Cut() bool { _, err := os.Stat(strings.TrimPrefix("/x/bad.txt", "/x/")); return err == nil }`, `_ = p.Cut()`},
		{"Slice", `func Slice() bool { _, err := os.Stat("/x/bad.txt"[3:]); return err == nil }`, `_ = p.Slice()`},
		{"Caller", `func Caller() bool { _, f, _, _ := runtime.Caller(1); _, err := os.Stat(filepath.Join(filepath.Dir(f), "bad.txt")); return err == nil }`,
			`_ = p.Caller()`},
		{"Decoded", `type decoded struct{ Path string }
func Decoded(b []byte) bool { d := decoded{Path: "/none"}; _ = json.Unmarshal(b, &d); _, err := os.Stat(d.Path); return err == nil }`,
			`_ = p.Decoded([]byte("{\"Path\":\"bad.txt\"}"))`},
		{"Generic", `type conf struct{ Path string }
func load[T any](b string, v T) T { _ = json.Unmarshal([]byte(b), &v); return v }
func Generic() bool { _, err := os.Stat(load("{\"Path\":\"bad.txt\"}", conf{Path: "/"}).Path); return err == nil }`, `_ = p.Generic()`},
		{"Bytes", `func Bytes() bool { b := []byte("/x/bad.txt"); _, err := os.Stat(string(b[3:])); return err == nil }`, `_ = p.Bytes()`},
		{"Reflected", `type named struct{ Path string }
func Reflected() bool { n := named{Path: "/"}; reflect.ValueOf(&n).Elem().Field(0).SetString("bad.txt"); _, err := os.Stat(n.Path); return err == nil }`,
			`_ = p.Reflected()`},
		{"Entry", `func Entry(d string) bool { es, _ := os.ReadDir(d); for _, e := range es { if _, err := os.Stat(e.Name()); err == nil { return true } }; return false }`,
			`_ = p.Entry(t.TempDir())`},
		{"System", `type files struct{}
func (files) Open(n string) (fs.File, error) { return os.Open(n) }
func System() bool { _, err := fs.Stat(files{}, "bad.txt"); return err == nil }`, `_ = p.System()`},
	}
	lines := startLines(t, "encoding/json io/fs os path/filepath reflect runtime strings", "", cases)
	wantStarts(t, lines, cases, "uses production code that opens a path whose start is not known to be the same from every package (p/p.go:")
}

// Each test gives production code a directory of its own, so no default production would take is taken.
func TestMoveGivingProductionADirectoryOfItsOwnIsEqual(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Default", `func Default(p string) bool { if p == "" { p = "cep.yaml" }; return os.WriteFile(p, nil, 0o600) == nil }`,
			`_ = p.Default(filepath.Join(t.TempDir(), "x"))`},
		{"Directory", `func Directory(d string) bool { if len(d) == 0 { d, _ = os.Getwd() }; _, err := os.Stat(d); return err == nil }`,
			`_ = p.Directory(t.TempDir())`},
		{"Returned", `func path(p string) string { if p != "" { return p }; return "cep.yaml" }
func Returned(p string) bool { return os.WriteFile(path(p), nil, 0o600) == nil }`, `_ = p.Returned(t.TempDir() + "/x")`},
		{"Or", `func Or(p string) bool { return os.WriteFile(cmp.Or(p, "cep.yaml"), nil, 0o600) == nil }`,
			`_ = p.Or(filepath.Join(t.TempDir(), "x"))`},
		{"Options", `type Options struct{ Path string }
func Run(o Options) bool { switch { case o.Path == "": o.Path = "cep.yaml" }; return os.WriteFile(o.Path, nil, 0o600) == nil }`,
			`_ = p.Run(p.Options{Path: filepath.Join(t.TempDir(), "x")})`},
		{"Walk", `func Walk(d string) (n int) { _ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error { b, _ := os.ReadFile(p); n += len(b); return nil }); return n }`,
			`_ = p.Walk(t.TempDir())`},
		{"Entries", `func Entries(d string) bool { es, _ := os.ReadDir(d); for _, e := range es { if _, err := os.Stat(filepath.Join(d, e.Name())); err != nil { return false } }; return true }`,
			`_ = p.Entries(t.TempDir())`},
		{"Store", `type Store struct{ dir string }
func Open(d string) (Store, error) { if d == "/" { return Store{}, os.ErrInvalid }; return Store{d}, nil }
func (s Store) Put(k string) error { return os.WriteFile(filepath.Join(s.dir, k), nil, 0o600) }`,
			`s, err := p.Open(t.TempDir()); if err != nil { t.Fatal(err) }; _ = s.Put("x")`},
		{"Parts", `func at(elem ...string) string { return filepath.Join(elem...) }
func Parts(d string) bool { parts := append([]string{d}, "a.txt"); _, err := os.Stat(filepath.Join(parts...)); return err == nil || os.Remove(at(d, "b")) == nil }`,
			`_ = p.Parts(t.TempDir())`},
		{"Variable", `func Variable() bool { _, err := os.Stat(filepath.Join(os.Getenv("CEP_DIR"), "x")); return err == nil }`,
			`t.Setenv("CEP_DIR", t.TempDir()); _ = p.Variable()`},
		{"Renamed", `func Renamed(p string) bool { f, err := os.CreateTemp(filepath.Dir(p), "x"); return err == nil && os.Rename(f.Name(), p) == nil }`,
			`_ = p.Renamed(filepath.Join(t.TempDir(), "x"))`},
		{"Served", `type handler struct{ dir string }
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { b, _ := os.ReadFile(filepath.Join(h.dir, r.URL.Path)); _, _ = w.Write(b) }
func Served(d string) http.Handler { m := http.NewServeMux(); m.Handle("/", &handler{dir: d}); return m }`, `_ = p.Served(t.TempDir())`},
		{"Printed", `type entry struct{ Dir string }
func Printed(d string) bool { c := exec.Command("go", "list", "-json"); c.Dir = d; out, _ := c.Output(); var e entry; _ = json.Unmarshal(out, &e); _, err := os.Stat(filepath.Join(e.Dir, "x")); return err == nil }`,
			`_ = p.Printed(t.TempDir())`},
	}
	lines := startLines(t, "cmp encoding/json io/fs net/http os os/exec path/filepath", "path/filepath", cases)
	wantStarts(t, lines, cases, "")
}

// A text that may be empty leaves production code its default: the test gives none, production does not give its own,
// or the branch is taken for another reason.
func TestMoveLeavingProductionItsDefaultIsRefused(t *testing.T) {
	t.Parallel()
	const load = `func load%[1]s(p string) bool { if p == "" { p = "bad.txt" }; _, err := os.Stat(p); return err == nil }
func %[1]s(p string) bool { return load%[1]s(%[2]s) }`
	cases := []startCase{
		{"None", fmt.Sprintf(load, "None", "p"), `_ = p.None("")`},
		{"Own", fmt.Sprintf(load, "Own", `""`), `_ = p.Own(t.TempDir())`},
		{"Trimmed", fmt.Sprintf(load, "Trimmed", "strings.TrimSpace(p)"), `_ = p.Trimmed(" ")`},
		{"Other", `func Other(p, q string) bool { if q == "" { p = "bad.txt" }; _, err := os.Stat(p); return err == nil }`,
			`_ = p.Other(t.TempDir(), "")`},
		{"Forced", `func Forced(p string, force bool) bool { if p == "" || force { p = "bad.txt" }; _, err := os.Stat(p); return err == nil }`,
			`_ = p.Forced(t.TempDir(), true)`},
		{"Emptied", `func Emptied(p string) bool { if len(p) > 3 { p = "" }; if p == "" { p = "bad.txt" }; _, err := os.Stat(p); return err == nil }`,
			`_ = p.Emptied(t.TempDir())`},
	}
	lines := startLines(t, "os strings", "", cases)
	wantStarts(t, lines, cases, "uses production code that opens a relative name (p/p.go:")
}

// Production code gives each test the name of p's bad.txt, which the test opens before the move and not after it.
func TestMoveOpeningANameProductionGivesItIsRefused(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Returned", `func Name() string { return "bad.txt" }`, `_, _ = os.Stat(p.Name())`},
		{"Field", `type Config struct{ Path string }
var Default = Config{Path: "bad.txt"}`, `_, _ = os.Stat(p.Default.Path)`},
		{"Variable", `var File = "bad.txt"`, `_, _ = os.Stat(p.File)`},
		{"List", `var Files = []string{"bad.txt"}`, `for _, f := range p.Files { _, _ = os.Stat(f) }`},
		{"Folder", `func Folder() string { return "sub" }`, `_, _ = os.Stat(p.Folder() + "/bad.txt")`},
		{"Helper", `func Helped() string { return "sub" }`, `in(p.Helped())`},
		{"Opener", `func Opened() string { return "bad.txt" }`, `open := os.Open; _, _ = open(p.Opened())`},
		{"Directory", `func Directory() string { return "sub" }`, `t.Chdir(p.Directory())`},
	}
	lines := startLines(t, "", "os path/filepath", cases,
		`func in(dir string) { _, _ = os.Stat(filepath.Join(dir, "bad.txt")) }`)
	const want = "opens a relative name, which production code gives it (p/p.go:"
	inHelper := func(line string) bool { return strings.Contains(line, "p/p_test.in "+want) }
	if !slices.ContainsFunc(lines[""], inHelper) || len(lines["Helper"]) > 0 {
		t.Errorf("the helper: lines %q, want one of its own holding %q, and none of its caller", lines, want)
	}
	wantStarts(t, lines, slices.DeleteFunc(cases, func(c startCase) bool { return c.test == "Helper" }), want)
}

func TestMoveOpeningANameInADirectoryOfItsOwnIsEqual(t *testing.T) {
	t.Parallel()
	cases := []startCase{
		{"Joined", `func Name() string { return "bad.txt" }`, `_, _ = os.Stat(filepath.Join(t.TempDir(), p.Name()))`},
		{"Temporary", `var Dir = os.TempDir()`, `_, _ = os.Stat(p.Dir + "/bad.txt")`},
		{"Handed", `func Cleaned(dir string) string { return filepath.Clean(dir) }`, `_, _ = os.Stat(p.Cleaned(t.TempDir()))`},
	}
	wantStarts(t, startLines(t, "os path/filepath", "os path/filepath", cases), cases, "")
}
