package conformance_test

// The expect tests' helpers: a runtime of the test's own with the wall clock injected, a corpus file read by name, a
// one-line change planted into a program, and a refused Deploy asserted on each E-EXP-001 diagnostic's code, position,
// rule and attribute. Rules (testing.md): no sleep; every wait is on a state under a ceiling; each test owns its
// runtime.

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep"
)

const fcCeilingDur = 60 * time.Second

// fcT0 is 2026-01-01T00:00:00Z in ms.
var fcT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()

// fcNow is the injected wall clock: a fixed instant.
func fcNow() time.Time { return time.UnixMilli(fcT0).UTC() }

// fcCeiling is the test's deadline context (testing.md rule 4).
func fcCeiling(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), fcCeilingDur)
	t.Cleanup(cancel)
	return ctx
}

// fcNew starts a runtime (Now injected when nil) and closes it at the test's end.
func fcNew(t testing.TB, cfg cep.Config) *cep.Runtime {
	t.Helper()
	if cfg.Now == nil {
		cfg.Now = fcNow
	}
	r, err := cep.New(cfg)
	if err != nil {
		t.Fatalf("cep.New: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), fcCeilingDur)
		defer cancel()
		if err := r.Close(ctx); err != nil {
			t.Errorf("Close at cleanup: %v (state: every app stopped and removed)", err)
		}
	})
	return r
}

// fcExample reads docs/language/examples/<file> (the test runs in conformance/).
func fcExample(t testing.TB, file string) string {
	t.Helper()
	b, err := os.ReadFile("../docs/language/examples/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// exWant is one E-EXP-001 diagnostic a refused Deploy must carry.
type exWant struct {
	block int    // the failing block, 1-based in source order
	rule  string // the owning rule's name, named in the message
	attr  string // the diverging attribute, named in the message; "" when the divergence names none
	// at is where E-EXP-001 points (SPEC §6.8): k > 0 the block's k-th
	// then-record's `{` (an expected record that did not come out, or the first out of order); exThen the block's
	// `then` (an output the then-list does not have); exAtExpect its `expect` (a panic).
	at int
}

const (
	exThen     = 0
	exAtExpect = -1
)

// exAt is the line and column exWant.at names in block n of src: the `then` keyword is the first "then " token after
// the block's `expect`; then-record k's `{` is the k-th "{" after it.
func exAt(t testing.TB, src string, n, at int) (line, col int) {
	t.Helper()
	el, ec := exExpectPos(t, src, n)
	if at == exAtExpect {
		return el, ec
	}
	lines := strings.SplitAfter(src, "\n")
	off := ec - 1
	for _, l := range lines[:el-1] {
		off += len(l)
	}
	m := regexp.MustCompile(`\sthen\s`).FindStringIndex(src[off:])
	if m == nil {
		t.Fatalf("block %d has no then", n)
	}
	off += m[0] + 1
	for k := 0; k < at; k++ {
		j := strings.Index(src[off+1:], "{")
		if j < 0 {
			t.Fatalf("block %d's then-list has fewer than %d records", n, at)
		}
		off += j + 1
	}
	before := src[:off]
	return strings.Count(before, "\n") + 1, off - (strings.LastIndex(before, "\n") + 1) + 1
}

// exExpectPos is the line and column of the n-th (1-based) `expect` keyword of src: the first token of a line
// whose text after its indentation starts with "expect " (comments start with "--").
func exExpectPos(t testing.TB, src string, n int) (line, col int) {
	t.Helper()
	seen := 0
	for i, l := range strings.Split(src, "\n") {
		trimmed := strings.TrimLeft(l, " \t")
		if strings.HasPrefix(trimmed, "expect ") {
			seen++
			if seen == n {
				return i + 1, len(l) - len(trimmed) + 1
			}
		}
	}
	t.Fatalf("the program has %d expect blocks, not %d", seen, n)
	return 0, 0
}

// exPosOf is the line and column of the n-th (1-based) occurrence of needle in src (ASCII lines).
func exPosOf(t testing.TB, src, needle string, n int) (line, col int) {
	t.Helper()
	from := 0
	for k := 0; k < n; k++ {
		j := strings.Index(src[from:], needle)
		if j < 0 {
			t.Fatalf("%q occurs fewer than %d times", needle, n)
		}
		from += j
		if k < n-1 {
			from += len(needle)
		}
	}
	before := src[:from]
	line = strings.Count(before, "\n") + 1
	col = from - (strings.LastIndex(before, "\n") + 1) + 1
	return line, col
}

// exPlant replaces the one occurrence of old in src; more or fewer is a fault of the test.
func exPlant(t testing.TB, src, old, new string) string {
	t.Helper()
	if c := strings.Count(src, old); c != 1 {
		t.Fatalf("the planted text occurs %d times, want 1: %q", c, old)
	}
	return strings.Replace(src, old, new, 1)
}

// exPlantRe replaces the one match of the expression re in src.
func exPlantRe(t testing.TB, src, re, repl string) string {
	t.Helper()
	x := regexp.MustCompile(re)
	if c := len(x.FindAllStringIndex(src, -1)); c != 1 {
		t.Fatalf("the planted pattern matches %d times, want 1: %q", c, re)
	}
	return x.ReplaceAllString(src, repl)
}

// exNames reports whether msg names word as a whole word.
func exNames(msg, word string) bool {
	return regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(word) + `([^A-Za-z0-9_]|$)`).MatchString(msg)
}

// exDeploy deploys src into a fresh runtime of its own.
func exDeploy(t testing.TB, src string, opts ...cep.DeployOption) (*cep.AppHandle, error) {
	t.Helper()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	return r.Deploy(ctx, "expect", src, opts...)
}

// exDeploys asserts src deploys.
func exDeploys(t testing.TB, src string, opts ...cep.DeployOption) {
	t.Helper()
	if _, err := exDeploy(t, src, opts...); err != nil {
		t.Fatalf("Deploy: %v; want it deployed (every block passes)", err)
	}
}

// exRefused asserts err is a *cep.DeployError of exactly the wanted E-EXP-001 diagnostics, in source order, each
// at its exWant.at, naming the rule and the attribute.
func exRefused(t testing.TB, src string, h *cep.AppHandle, err error, wants ...exWant) {
	t.Helper()
	var de *cep.DeployError
	if !errors.As(err, &de) {
		t.Fatalf("Deploy: handle %v, error %v; want a *cep.DeployError carrying E-EXP-001", h != nil, err)
	}
	if h != nil {
		t.Errorf("a refused Deploy returned a handle")
	}
	if len(de.Diagnostics) != len(wants) {
		t.Fatalf("%d diagnostics, want %d (one per failing block):\n%v", len(de.Diagnostics), len(wants), de)
	}
	for i, w := range wants {
		d := de.Diagnostics[i]
		line, col := exAt(t, src, w.block, w.at)
		if d.Code != "E-EXP-001" || d.Line != line || d.Col != col {
			t.Errorf("diagnostic %d: %s at %d:%d; want E-EXP-001 at %d:%d (block %d, at %d: the then-record, 0 then, -1 expect)", i, d.Code, d.Line, d.Col, line, col, w.block, w.at)
		}
		if !exNames(d.Message, w.rule) {
			t.Errorf("diagnostic %d's message %q does not name the rule %s", i, d.Message, w.rule)
		}
		if w.attr != "" && !exNames(d.Message, w.attr) {
			t.Errorf("diagnostic %d's message %q does not name the attribute %s", i, d.Message, w.attr)
		}
	}
}

// exRefusedDeploy deploys src and asserts the refusal.
func exRefusedDeploy(t testing.TB, src string, wants []exWant, opts ...cep.DeployOption) {
	t.Helper()
	h, err := exDeploy(t, src, opts...)
	exRefused(t, src, h, err, wants...)
}

const (
	ex07 = "07-consent-gate.cep"
	ex09 = "09-params-and-quoting.cep"
	ex10 = "10-grouped-keys.cep"
)

// exSandboxSrc: a partitioned, rate-limited rule over a table (one alert per key every 5 min, keys not in T).
// Its blocks are appended by each test; %s is the blocks.
const exSandboxSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

table T (k string) primary key (k);

stream O (k string, ts timestamp);

rule R
  intent 'Keys not in T, at most one alert per key every 5 min.'
  partition by k of S ttl 10 min
  from S[k not in T]
%s  select k
  output first every 5 min
  insert into O;
`

func exSandbox(blocks ...string) string {
	return strings.Replace(exSandboxSrc, "%s", strings.Join(blocks, ""), 1)
}
