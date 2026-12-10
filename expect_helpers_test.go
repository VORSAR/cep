package cep_test

// The helpers the expect-stage and lifecycle tests share: a connector factory that counts and refuses every call,
// example 07 with connector annotations (prefix ef), and a one-line change planted into a program with a refused
// Deploy asserted on each E-EXP-001 diagnostic's code, position, rule and attribute (prefix ex).

import (
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
)

// efCounting counts every call and refuses each one: a deploy that reaches bind fails here, after counting.
type efCounting struct{ sources, sinks atomic.Int64 }

func (f *efCounting) Source(typ string, _ map[string]string) (cepio.Source, error) {
	f.sources.Add(1)
	return nil, errors.New("ef: the test factory builds nothing")
}

func (f *efCounting) Sink(typ string, _ map[string]string) (cepio.Sink, error) {
	f.sinks.Add(1)
	return nil, errors.New("ef: the test factory builds nothing")
}

// efAnnotated is example 07 with an @source on ConsentGrants and an @sink on ConsentAlerts.
func efAnnotated(t testing.TB) string {
	t.Helper()
	src := exPlant(t, fcExample(t, ex07), "stream ConsentGrants (", "@source(type = 'http')\nstream ConsentGrants (")
	return exPlant(t, src, "stream ConsentAlerts (", "@sink(type = 'http')\nstream ConsentAlerts (")
}

// exWant is one E-EXP-001 diagnostic a refused Deploy must carry.
type exWant struct {
	block int    // the failing block, 1-based in source order
	rule  string // the owning rule's name, named in the message
	attr  string // the diverging attribute, named in the message; "" when the divergence names none
	// at is where E-EXP-001 points (SPEC §6.8): k > 0 the block's k-th
	// then-record's `{` (an expected record that did not come out, or the first out of order); 0 the block's
	// `then` (an output the then-list does not have); exAtExpect its `expect` (a panic).
	at int
}

const (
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

// exPlant replaces the one occurrence of old in src; more or fewer is a fault of the test.
func exPlant(t testing.TB, src, old, new string) string {
	t.Helper()
	if c := strings.Count(src, old); c != 1 {
		t.Fatalf("the planted text occurs %d times, want 1: %q", c, old)
	}
	return strings.Replace(src, old, new, 1)
}

// exNames reports whether msg names word as a whole word.
func exNames(msg, word string) bool {
	return regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(word) + `([^A-Za-z0-9_]|$)`).MatchString(msg)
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

const (
	ex07 = "07-consent-gate.cep"
	ex09 = "09-params-and-quoting.cep"
)
