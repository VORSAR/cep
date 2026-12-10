package validate

// The helpers the package's tests share: the base program and its pieces, parsing and checking a program, a
// finding's position, and the language corpus readers.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/model"
	"github.com/vorsar/cep/internal/parser"
)

// Pieces of the test programs: a pattern tail, a timed stream's time clause with idleness, and a given timestamp.
const (
	patternTail    = " within 5 min after match skip past last late events drop select "
	idleTimeClause = " time ts watermark bounded 1 min idle after 1 min;\n"
	givenTs        = "timestamp '2026-01-01T10:00:00Z'"
)

// base is a clean preamble: two source streams with idleness, an output stream, a one-column and a composite
// table, and three params. Every case appends rules, at least one of them inserting into Out.
const base = `language cep/0.1;
param lim int = 5;
param terms string = 'a, b';
param ratio float = 2;
stream S (k string, n int, note string optional, ts timestamp)
  time ts watermark bounded 1 min idle after 1 min;
stream R (k string, m int, ts timestamp)
  time ts watermark bounded 1 min idle after 1 min;
stream Out (k string, ts timestamp);
table T (k string) primary key (k);
table Pair (k string, v string) primary key (k, v);
`

func parse(t *testing.T, src string) *model.App {
	t.Helper()
	res, err := parser.Parse("unit.cep", src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return res.App
}

const plainRuleIntoOut = "rule P intent 'x' from S select k insert into Out;\n"

func clearPositions(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[model.Pos]() {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		for i := range v.NumField() {
			clearPositions(v.Field(i))
		}
	case reflect.Slice:
		if v.Type() == reflect.TypeFor[[]model.Pos]() {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		for i := range v.Len() {
			clearPositions(v.Index(i))
		}
	}
}

const languageDocs = "../../docs/language"

// finding is one diagnostic as the tests compare it, from either the parser (a lowering code) or Check.
type finding struct {
	Code      string
	Line, Col int
	Msg, Fix  string
}

func (f finding) String() string { return fmt.Sprintf("%s at %d:%d: %s", f.Code, f.Line, f.Col, f.Msg) }

// findings runs a program the way the facade will: parse (its lowering's one error ends it), then Check.
func findings(t *testing.T, name, src string, opts Options) []finding {
	t.Helper()
	res, err := parser.Parse(name, src)
	if err != nil {
		var perr *parser.Error
		if !errors.As(err, &perr) {
			t.Fatalf("%s: parse error %T: %v", name, err, err)
		}
		return []finding{{perr.Code, perr.Line, perr.Col, perr.Msg, perr.Fix}}
	}
	_, diags := Check(res.App, opts)
	out := []finding{}
	for _, d := range diags {
		out = append(out, finding{d.Code, d.Line, d.Col, d.Msg, d.Fix})
	}
	return out
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func programs(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "*.cep"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no test programs in testdata/ (%v)", err)
	}
	return files
}

// posOf is where the nth occurrence of tok in src starts, plus off bytes, as line:col (both from 1).
func posOf(t *testing.T, src, tok string, nth, off int) string {
	t.Helper()
	i := -1
	for range nth {
		j := strings.Index(src[i+1:], tok)
		if j < 0 {
			t.Fatalf("occurrence %d of %q is not in the source", nth, tok)
		}
		i += 1 + j
	}
	i += off
	line := 1 + strings.Count(src[:i], "\n")
	return fmt.Sprintf("%d:%d", line, i-strings.LastIndex(src[:i], "\n"))
}

// codesAt is every finding as code@line:col, in the order check returns them (sorted by position, code, message).
func codesAt(diags []Diagnostic) []string {
	out := make([]string, 0, len(diags))
	for _, d := range diags {
		out = append(out, fmt.Sprintf("%s@%d:%d", d.Code, d.Line, d.Col))
	}
	return out
}
