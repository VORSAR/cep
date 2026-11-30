package main

import (
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// projectedGoldenFixture projects the before golden over package example.com/m/p of the before module under the
// renames (object, to pairs; a to starting with a lower-case letter of an exported object is an unexport).
func projectedGoldenFixture(t *testing.T, renames, before []string, golden string) []string {
	t.Helper()
	m := &renameMap{}
	for i := 0; i < len(renames); i += 2 {
		object, to := renames[i], renames[i+1]
		m.goNames = append(m.goNames, goRename{pkg: pkgP, object: object, path: parseObjectPath(object), to: to,
			unexport: !strings.Contains(object, "#") && to[0] >= 'a' && to[0] <= 'z'})
	}
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, before...), fset)
	if err != nil {
		t.Fatal(err)
	}
	targets, refused := c.resolveTargets(m)
	if len(refused) > 0 {
		t.Fatalf("refused: %q", refused)
	}
	projected, err := projectGolden(c, []byte(golden), targets, newSpellings(targets, m))
	if err != nil {
		t.Fatal(err)
	}
	return projected
}

// requireGoldenLines fails unless compareGoldenEntries gives exactly want.
func requireGoldenLines(t *testing.T, projected []string, after string, want ...string) {
	t.Helper()
	got := compareGoldenEntries(projected, goldenEntryTexts([]byte(after)))
	if !slices.Equal(got, want) {
		t.Fatalf("golden lines:\n got %q\nwant %q", got, want)
	}
}

const twoStructs = "package p\n\ntype Alpha struct {\n\tName string\n}\n\ntype Beta struct {\n\tCount int\n}\n"

const twoStructsGolden = "p Alpha type type Alpha struct {\n\tName string\n}\n" +
	"p Beta type type Beta struct {\n\tCount int\n}\n"

func TestRenamedGoldenEntryMovesEqual(t *testing.T) {
	t.Parallel()
	projected := projectedGoldenFixture(t, []string{"Alpha", "Gamma"}, []string{"p/p.go", twoStructs}, twoStructsGolden)
	requireGoldenLines(t, projected,
		"p Beta type type Beta struct {\n\tCount int\n}\np Gamma type type Gamma struct {\n\tName string\n}\n")
}

func TestRenamedGoldenProjectionMissingEntryUnequal(t *testing.T) {
	t.Parallel()
	projected := projectedGoldenFixture(t, []string{"Alpha", "Gamma"}, []string{"p/p.go", twoStructs}, twoStructsGolden)
	requireGoldenLines(t, projected, twoStructsGolden,
		"golden: entry missing p Gamma type type Gamma struct {\n\tName string\n}",
		"golden: entry extra p Alpha type type Alpha struct {\n\tName string\n}")
}

func TestRenamedGoldenSameSpelledOtherObjectEqual(t *testing.T) {
	t.Parallel()
	src := "package p\n\ntype Type int\n\nconst (\n\tString Type = iota\n\tInt\n)\n\n" +
		"type Reader interface {\n\tString(attr int) (string, bool)\n\tInt(attr int) (int64, bool)\n}\n"
	reader := "p Reader type type Reader interface {\n\tString(attr int) (string, bool)\n\tInt(attr int) (int64, bool)\n}\n"
	before := "p Int const const Int Type = iota // iota 1\n" + reader +
		"p String const const String Type = iota // iota 0\np Type type type Type int\n"
	projected := projectedGoldenFixture(t, []string{"String", "TypeString", "Int", "TypeInt"},
		[]string{"p/p.go", src}, before)
	requireGoldenLines(t, projected, reader+"p Type type type Type int\n"+
		"p TypeInt const const TypeInt Type = iota // iota 1\np TypeString const const TypeString Type = iota // iota 0\n")
}

func TestRenamedGoldenReceiverRenameEqual(t *testing.T) {
	t.Parallel()
	src := "package p\n\ntype Handler struct{}\n\nfunc (h *Handler) Send(stream string) error { return nil }\n\n" +
		"func Use(h *Handler) {}\n"
	before := "p Handler type type Handler struct {\n}\np Handler.Send func func (h *Handler) Send(stream string) error\n" +
		"p Use func func Use(h *Handler)\n"
	projected := projectedGoldenFixture(t, []string{"Handler.Send#h", "in"}, []string{"p/p.go", src}, before)
	requireGoldenLines(t, projected, "p Handler type type Handler struct {\n}\n"+
		"p Handler.Send func func (in *Handler) Send(stream string) error\np Use func func Use(h *Handler)\n")
}

func TestRenamedGoldenParameterRenameEqual(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc Send(stream string) error { return nil }\n\nfunc Recv(stream string) {}\n"
	before := "p Recv func func Recv(stream string)\np Send func func Send(stream string) error\n"
	projected := projectedGoldenFixture(t, []string{"Send#stream", "name"}, []string{"p/p.go", src}, before)
	requireGoldenLines(t, projected, "p Recv func func Recv(stream string)\np Send func func Send(name string) error\n")
}

func TestRenamedGoldenUnexportDropsEntryEqual(t *testing.T) {
	t.Parallel()
	src := "package p\n\ntype Helper int\n\nfunc Run(h Helper) {}\n"
	before := "p Helper type type Helper int\np Run func func Run(h Helper)\n"
	projected := projectedGoldenFixture(t, []string{"Helper", "helper"}, []string{"p/p.go", src}, before)
	requireGoldenLines(t, projected, "p Run func func Run(h helper)\n")
}

func TestRenamedGoldenExtraEntryUnequal(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc Send(stream string) error { return nil }\n"
	before := "p Send func func Send(stream string) error\n"
	projected := projectedGoldenFixture(t, []string{"Send", "Post"}, []string{"p/p.go", src}, before)
	requireGoldenLines(t, projected, "p Extra func func Extra()\np Post func func Post(stream string) error\n",
		"golden: entry extra p Extra func func Extra()")
}

func TestRenamedGoldenEntryWithoutDeclarationIsTheError(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	c, err := checkSide(module(t, fset, "p/p.go", "package p\n\nfunc Send() {}\n"), fset)
	if err != nil {
		t.Fatal(err)
	}
	_, err = projectGolden(c, []byte("p Send func func Send()\np Gone func func Gone()\n"), nil, nil)
	if err == nil || err.Error() != "golden: no declaration of the before side prints the entry p Gone func func Gone()" {
		t.Fatalf("err = %v", err)
	}
}

// goldenFormFixture holds every declaration form apipartition prints: a function with a variadic parameter, methods
// on pointer, value and generic receivers and on an unexported type, a struct with unexported and multi-name fields,
// an interface, an exported alias of an unexported type, a const block with iota and implicit repetition, a var
// spec of several names.
const goldenFormFixture = `package p

import "time"

type hidden struct {
	Shown  int
	secret string
}

// Alias is an exported alias of an unexported type.
type Alias = hidden

type Mode int

const (
	First Mode = iota + 1
	Second
	third
	Fourth
)

const Limit = 10

var A, b, C = 1, 2, 3

type Pair[K comparable, V any] struct {
	Key   K
	Value V
	n     int
}

func (p *Pair[K, V]) Swap() {}

func (Pair[K, V]) Len() int { return 0 }

type Reader interface {
	Read(p []byte) (n int, err error)
	Close() error
}

type Config struct {
	Name, Path string
	Every      time.Duration
	Tags       map[string][]string
	hook       func()
}

func New(name string, opts ...func(*Config)) (*Config, error) { return nil, nil }

func (c *Config) do() {}

type small struct{}

func (s small) Exported() {}
`

func TestGoldenFormPinnedToApipartition(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "p", "p.go"), []byte(goldenFormFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(dir, "exports.golden")
	cmd := exec.CommandContext(t.Context(), "go", "run", "../apipartition", "--write", golden, filepath.Join(dir, "p"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apipartition --write: %v\n%s", err, out)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if len(goldenEntryTexts(want)) < 12 {
		t.Fatalf("apipartition printed too few entries:\n%s", want)
	}
	projected := projectedGoldenFixture(t, nil, []string{"p/p.go", goldenFormFixture}, string(want))
	if got := strings.Join(projected, "\n") + "\n"; got != string(want) {
		t.Fatalf("printed:\n%s\napipartition:\n%s", got, want)
	}
}
