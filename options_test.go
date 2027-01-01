package cep_test

// The deploy options: each refuses a nil value, an option that may be given once is ErrRepeatedOption when given twice
// (WithSink may repeat), and WithParam reads its text as the program's own default is read.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/io/inmemory"
)

// TestDeployOptionsRefuseNilAndARepeatedWithConnectors: each option refuses a nil value as a plain error, and
// WithConnectors given twice is ErrRepeatedOption.
func TestDeployOptionsRefuseNilAndARepeatedWithConnectors(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	for name, opt := range map[string]cep.DeployOption{
		"source": cep.WithSource("S", nil), "sink": cep.WithSink("O", nil), "recording": cep.WithRecording(nil), "connectors": cep.WithConnectors(nil),
	} {
		if _, err := r.Deploy(ctx, "nil", fcTypesSrc, opt); err == nil || !strings.Contains(err.Error(), "nil") {
			t.Errorf("With%s(nil): %v; want an error naming nil", name, err)
		}
	}
	if _, err := r.Deploy(ctx, "twice", fcTypesSrc, cep.WithConnectors(inmemoryFactory{}), cep.WithConnectors(inmemoryFactory{})); !errors.Is(err, cep.ErrRepeatedOption) {
		t.Errorf("WithConnectors twice: %v; want ErrRepeatedOption", err)
	}
}

// TestRepeatedOptionIsAnError: WithSource twice on one stream, WithParam twice on one name,
// WithRecording twice → ErrRepeatedOption, a plain error naming the option.
func TestRepeatedOptionIsAnError(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src09 := fcExample(t, "09-params-and-quoting.cep")
	_, bind := fcSink("RiskAlerts")
	var de *cep.DeployError
	for name, opts := range map[string][]cep.DeployOption{
		"WithSource":    {cep.WithSource("agent-events", inmemory.NewSource(0)), cep.WithSource("agent-events", inmemory.NewSource(0))},
		"WithParam":     {cep.WithParam("threshold", "0.5"), cep.WithParam("threshold", "0.6")},
		"WithRecording": {cep.WithRecording(&strings.Builder{}), cep.WithRecording(&strings.Builder{})},
	} {
		_, err := r.Deploy(ctx, "09", src09, append(opts, bind)...)
		if !errors.Is(err, cep.ErrRepeatedOption) || !strings.Contains(err.Error(), name) || errors.As(err, &de) {
			t.Errorf("%s twice: %v; want ErrRepeatedOption naming %s, not a DeployError", name, err, name)
		}
	}
	if _, err := r.Deploy(ctx, "09", src09, bind, cep.WithSink("RiskAlerts", &inmemory.Sink{})); err != nil {
		t.Errorf("WithSink twice: %v; want allowed", err)
	}
}

// fcStringParamSrc is a program whose one rule forwards the param p, a string with the default given. The ';' after the
// default stands on a line of its own, so a default may end in a line comment.
func fcStringParamSrc(def string) string {
	return "language cep/0.1;\n" +
		"param p string = " + def + "\n;\n" +
		"stream S (k string, ts timestamp) time ts watermark bounded 1 min;\n" +
		"stream O (v string, ts timestamp);\n" +
		"rule R intent 'Forward the param.' from S select ${p} as v insert into O;\n"
}

// TestWithParamReadsALiteralAsADefault: the same text, written as a param's default or given to WithParam, is the same
// literal. Text that is accepted reaches the sink as the same value by both ways, and text that is not UTF-8 is refused
// by both at the same byte: as the program's E-SYN-001, or as the override's E-PARAM-001 naming the place in its text.
// So no receiver is given a string that JSON must change.
func TestWithParamReadsALiteralAsADefault(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	const defaultAt = len("param p string = ") // the characters before a default on its line, the program's second
	for _, c := range []struct {
		name, text string
		want       string // the value a sink receives
		line, col  int    // where the text is refused; 0 when it is accepted
	}{
		{name: "a bad byte in a quoted string", text: "'a\xffb'", line: 1, col: 3},
		{name: "a bad byte in a triple-quoted string", text: "'''é\né\xff'''", line: 2, col: 2},
		{name: "a bad byte in a comment", text: "'x' -- \xff", line: 1, col: 8},
		{name: "a byte order mark before the literal", text: "\uFEFF'x'", line: 1, col: 1},
		{name: "a byte order mark in a string", text: "'\uFEFFx'", want: "\uFEFFx"},
		{name: "U+FFFD itself", text: "'a\uFFFDb'", want: "a\uFFFDb"},
		{name: "characters of two, three and four bytes", text: "'é€😀'", want: "é€😀"},
	} {
		asDefault, asOverride := fcStringParamSrc(c.text), fcStringParamSrc("'unset'")
		if c.line == 0 {
			if got := fcForwardedParam(t, ctx, r, asDefault); got != c.want {
				t.Errorf("%s: as a default the sink received %q; want %q", c.name, got, c.want)
			}
			if got := fcForwardedParam(t, ctx, r, asOverride, cep.WithParam("p", c.text)); got != c.want {
				t.Errorf("%s: as an override the sink received %q; want %q", c.name, got, c.want)
			}
			continue
		}
		col := c.col
		if c.line == 1 {
			col += defaultAt
		}
		_, err := r.Deploy(ctx, "default", asDefault)
		if d := fcOneFinding(err); d.Code != "E-SYN-001" || d.Line != c.line+1 || d.Col != col {
			t.Errorf("%s: as a default: %v; want one E-SYN-001 at %d:%d", c.name, err, c.line+1, col)
		}
		at := fmt.Sprintf("literal:%d:%d: E-SYN-001", c.line, c.col)
		_, err = r.Deploy(ctx, "override", asOverride, cep.WithParam("p", c.text))
		if d := fcOneFinding(err); d.Code != "E-PARAM-001" || d.Line != 0 || d.Col != 0 || !strings.Contains(d.Message, at) {
			t.Errorf("%s: as an override: %v; want one E-PARAM-001 at 0:0 naming %s", c.name, err, at)
		}
	}
}

// fcForwardedParam deploys src, a program of fcStringParamSrc, sends one event and gives the one value the sink
// received.
func fcForwardedParam(t *testing.T, ctx context.Context, r *cep.Runtime, src string, opts ...cep.DeployOption) string {
	t.Helper()
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "forward", src, append(opts, bind)...)
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "S"), fcKey("a", fcAt(1)))
	fcStop(t, ctx, h)
	if err := h.Undeploy(ctx); err != nil {
		t.Fatalf("Undeploy: %v", err)
	}
	got := sink.Received()
	if len(got) != 1 {
		t.Fatalf("%d outputs; want the one event's", len(got))
	}
	v, ok := got[0].Values[0].(string)
	if !ok {
		t.Fatalf("the output's first value is %T; want a string", got[0].Values[0])
	}
	return v
}

// fcOneFinding is the finding of a *DeployError that has exactly one, else the zero Diagnostic.
func fcOneFinding(err error) cep.Diagnostic {
	de, ok := errors.AsType[*cep.DeployError](err)
	if !ok || len(de.Diagnostics) != 1 {
		return cep.Diagnostic{}
	}
	return de.Diagnostics[0]
}
