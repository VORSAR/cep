package cep_test

// Deploy's pipeline, options and binding.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep"
	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/validate"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// fcTwoDefects: an insert into a source stream (E-GRAPH-002) and an unknown attribute (E-NAME-001).
const fcTwoDefects = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, ts timestamp);

rule R
  intent 'Two defects.'
  from S[nope == 'x']
  select k
  insert into S;
`

// TestDeployReportsEveryDiagnosticAtOnce: every static defect in validate's order, field by field; a parse
// error is one diagnostic with the parser's code; a lint deploys and sits on the handle.
func TestDeployReportsEveryDiagnosticAtOnce(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	res, err := parser.Parse("two", fcTwoDefects)
	if err != nil {
		t.Fatalf("the program must parse: %v", err)
	}
	_, want := validate.Check(res.App, validate.Options{})
	var nonLint []validate.Diagnostic
	for _, d := range want {
		if !d.Lint {
			nonLint = append(nonLint, d)
		}
	}
	if len(nonLint) < 2 {
		t.Fatalf("the program must carry two defects; validate found %+v", want)
	}
	_, err = r.Deploy(ctx, "two", fcTwoDefects)
	var de *cep.DeployError
	if !errors.As(err, &de) {
		t.Fatalf("Deploy: %v; want *DeployError", err)
	}
	if de.Name != "two" || len(de.Diagnostics) != len(nonLint) {
		t.Fatalf("DeployError %+v; want %d diagnostics for %q", de, len(nonLint), "two")
	}
	for i, d := range de.Diagnostics {
		w := nonLint[i]
		if d.Code != w.Code || d.Line != w.Line || d.Col != w.Col || d.Message != w.Msg || d.Fix != w.Fix || d.Lint {
			t.Errorf("diagnostic %d: %+v; want %+v", i, d, w)
		}
	}
	if want := fmt.Sprintf(": %d finding(s):", len(nonLint)); !strings.Contains(de.Error(), want) {
		t.Errorf("Error() %q; want %q", de.Error(), want)
	}
	_, perr := parser.Parse("bad", "language cep/0.1;\nstream (")
	var pe *parser.Error
	if !errors.As(perr, &pe) {
		t.Fatalf("the parser's error is %T; want *parser.Error", perr)
	}
	_, err = r.Deploy(ctx, "bad", "language cep/0.1;\nstream (")
	if !errors.As(err, &de) || len(de.Diagnostics) != 1 || de.Diagnostics[0].Code != pe.Code || de.Diagnostics[0].Line != pe.Line {
		t.Errorf("a parse error: %v; want one diagnostic %s at %d:%d", err, pe.Code, pe.Line, pe.Col)
	}
	lint, err := os.ReadFile("internal/validate/testdata/e-null-002-not-equal-nullable.cep")
	if err != nil {
		t.Fatal(err)
	}
	h, err := r.Deploy(ctx, "lint", string(lint))
	if err != nil {
		t.Fatalf("a lint-only program: %v; want a handle", err)
	}
	if l := h.Lints(); len(l) != 1 || l[0].Code != "E-NULL-002" || !l[0].Lint {
		t.Errorf("Lints() %+v; want one E-NULL-002 with Lint true", l)
	}
	if h.Name() != "lint" {
		t.Errorf("Name() %q; want lint", h.Name())
	}
}

const fcIntParamSrc = `language cep/0.1;

param n int = 0;

stream S (k string, n int, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, ts timestamp);

rule R
  intent 'Above the parameter.'
  from S[n > ${n}]
  select k
  insert into O;
`

// fcRaceEnabled says the test binary was built with -race, read from its build settings.
func fcRaceEnabled(t *testing.T) bool {
	t.Helper()
	info, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("the test binary has no build info")
	}
	return slices.Contains(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"})
}

// TestARuleNestedTooDeepIsRefusedAndARunningRuleGoesOn: a rule nested 100 levels deep deploys, runs and alerts; one
// nested so deep that a walk over it would overflow the stack, and end every rule with the process, is one finding at
// its 101st level, and the running rule goes on.
//
// Under the race detector the deep one has 3,000 levels: reading 200,000 there takes several seconds, which the
// repeated runs have no room for, and the same code refuses both.
func TestARuleNestedTooDeepIsRefusedAndARunningRuleGoesOn(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	nested := func(levels int) string { // the filter's own bracket is the first level
		return strings.Replace(fcIntParamSrc, "n > ${n}",
			strings.Repeat("(", levels-1)+"n > ${n}"+strings.Repeat(")", levels-1), 1)
	}
	out, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "deepest", nested(100), bind)
	fcStart(t, ctx, h)

	levels := 200_000
	if fcRaceEnabled(t) {
		levels = 3000
	}
	_, err := r.Deploy(ctx, "too deep", nested(levels))
	var de *cep.DeployError
	if !errors.As(err, &de) {
		t.Fatalf("Deploy: error %T; want a *DeployError", err)
	}
	if len(de.Diagnostics) != 1 {
		t.Fatalf("Deploy: %d findings; want one", len(de.Diagnostics))
	}
	if d := de.Diagnostics[0]; d.Code != "E-SYN-005" || d.Line != 12 || d.Col != 109 || d.Fix == "" {
		t.Errorf("finding %+v; want E-SYN-005 at 12:109 with a fix", d)
	}

	fcSend(t, ctx, fcInput(t, h, "S"), func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("k"), "a")
		w.SetInt(w.AttrIndex("n"), 1)
		w.SetTimestamp(w.AttrIndex("ts"), fcAt(1))
		return nil
	})
	fcStop(t, ctx, h)
	if got := len(out.Received()); got != 1 {
		t.Errorf("the running rule alerted %d times; want once", got)
	}
}

// fcBlocklistSrc alerts on every address that its filter lets through: the first %s is a statement before the streams,
// the second the filter's condition.
const fcBlocklistSrc = `language cep/0.1;
%sstream Traffic (ip string, ts timestamp) time ts watermark bounded 1 min;
stream Alerts (ip string, ts timestamp);
rule Blocklisted intent 'Alert on traffic of a listed address.' from Traffic[
%s
] select ip insert into Alerts;
`

// fcBlocklist is a condition of parts addresses, 10.0.0.0 and the ones after it, joined by or.
func fcBlocklist(parts int) string {
	var b strings.Builder
	for i := range parts {
		if i > 0 {
			b.WriteString(" or ")
		}
		fmt.Fprintf(&b, "ip == '10.%d.%d.%d'", i>>16, i>>8&255, i&255)
	}
	return b.String()
}

// fcTooManyParts deploys fcBlocklistSrc with parts addresses, which must be one finding at its 1,001st, and returns it.
func fcTooManyParts(t *testing.T, ctx context.Context, r *cep.Runtime, parts int) cep.Diagnostic {
	t.Helper()
	_, err := r.Deploy(ctx, "too long", fmt.Sprintf(fcBlocklistSrc, "", fcBlocklist(parts)))
	de, ok := errors.AsType[*cep.DeployError](err)
	if !ok {
		t.Fatalf("Deploy of %d addresses: error %T; want a *DeployError", parts, err)
	}
	if len(de.Diagnostics) != 1 {
		t.Fatalf("Deploy of %d addresses: %d findings; want one", parts, len(de.Diagnostics))
	}
	// Up to the 1,001st address the line holds 10 addresses with a last number of one digit, 90 of two and 156 of
	// three for each of the first three 256es, and 10, 90 and 132 of the 232 after them; each is 15 characters and
	// its digits, and the " or " after it is 4: 1,000 * 19 + 40 * 1 + 360 * 2 + 600 * 3 characters.
	if d := de.Diagnostics[0]; d.Code != "E-SYN-006" || d.Line != 5 || d.Col != 21561 {
		t.Fatalf("Deploy of %d addresses: %s at %d:%d; want E-SYN-006 at 5:21561", parts, d.Code, d.Line, d.Col)
	}
	return de.Diagnostics[0]
}

// fcAlertsOn starts h, sends one record of each address, stops h and returns the addresses out received.
func fcAlertsOn(t *testing.T, ctx context.Context, h *cep.AppHandle, out *inmemory.Sink, addresses ...string) []string {
	t.Helper()
	fcStart(t, ctx, h)
	for i, ip := range addresses {
		fcSend(t, ctx, fcInput(t, h, "Traffic"), func(w cepio.RowWriter) error {
			w.SetString(w.AttrIndex("ip"), ip)
			w.SetTimestamp(w.AttrIndex("ts"), fcAt(float64(i)))
			return nil
		})
	}
	fcStop(t, ctx, h)
	var alerts []string
	for _, rec := range out.Received() {
		alerts = append(alerts, rec.Values[0].(string))
	}
	return alerts
}

// TestAConditionOfTooManyPartsIsRefusedAndARunningRuleGoesOn: a condition of 1,000 parts deploys, runs and alerts; one
// so long that a walk over it would overflow the stack, and end every rule with the process, is one finding at its
// 1,001st part, and the running rule goes on.
//
// Under the race detector the long one has 3,000 parts: reading 300,000 there takes more than a minute, and the same
// code refuses both.
func TestAConditionOfTooManyPartsIsRefusedAndARunningRuleGoesOn(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	out, bind := fcSink("Alerts")
	h := fcDeploy(t, ctx, r, "longest", fmt.Sprintf(fcBlocklistSrc, "", fcBlocklist(1000)), bind)

	parts := 300_000
	if fcRaceEnabled(t) {
		parts = 3000
	}
	fcTooManyParts(t, ctx, r, parts)

	// 10.0.3.231 is the 1,000th address, 10.0.3.232 would be the one after it.
	if got := fcAlertsOn(t, ctx, h, out, "10.0.3.232", "10.0.3.231", "10.0.0.0"); !slices.Equal(got, []string{"10.0.3.231", "10.0.0.0"}) {
		t.Errorf("the running rule alerted on %v; want 10.0.3.231 and 10.0.0.0", got)
	}
}

// TestTheFixForTooManyPartsDeploys: the table and the two conditions that the finding shows, written into the refused
// program as they stand, are a program that deploys and tells a listed address from another.
func TestTheFixForTooManyPartsDeploys(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	var shown []string // the fix's quoted texts that are parts of a program, a table and the conditions on it
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(fcTooManyParts(t, ctx, r, 1001).Fix, -1) {
		if strings.Contains(m[1], " ") {
			shown = append(shown, m[1])
		}
	}
	if len(shown) != 3 {
		t.Fatalf("the fix shows %q; want a table and two conditions", shown)
	}
	listed := func(w cepio.RowWriter) error { w.SetString(w.AttrIndex("ip"), "10.0.0.7"); return nil }
	for i, want := range []string{"10.0.0.7", "192.0.2.1"} {
		out, bind := fcSink("Alerts")
		h := fcDeploy(t, ctx, r, shown[i+1], fmt.Sprintf(fcBlocklistSrc, shown[0]+"\n", shown[i+1]), bind,
			cep.WithTableRows("Blocked", listed))
		if got := fcAlertsOn(t, ctx, h, out, "10.0.0.7", "192.0.2.1"); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: alerts on %v; want %s", shown[i+1], got, want)
		}
	}
}

// TestWithParamIsTheLanguagesLiteral: an override is parsed as the language parses a default; a non-literal
// is E-PARAM-001 at 0:0; the smallest int parses; an out-of-range float does not.
func TestWithParamIsTheLanguagesLiteral(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("RiskAlerts")
	h := fcDeploy(t, ctx, r, "09", fcExampleWithoutExpects(t, "09-params-and-quoting.cep"), bind,
		cep.WithParam("threshold", "0.5"), cep.WithParam("label", "'prod'"))
	fcStart(t, ctx, h)
	fcSend(t, ctx, fcInput(t, h, "agent-events"), fcAgentEvent("a1", 0.6, "prod", fcAt(1)))
	fcStop(t, ctx, h)
	if n := len(sink.Received()); n != 1 {
		t.Errorf("%d outputs with threshold 0.5 and risk 0.6; want 1", n)
	}
	var de *cep.DeployError
	_, err := r.Deploy(ctx, "09", fcExample(t, "09-params-and-quoting.cep"), bind, cep.WithParam("threshold", "abc"))
	if !errors.As(err, &de) || len(de.Diagnostics) != 1 || de.Diagnostics[0].Code != "E-PARAM-001" || de.Diagnostics[0].Line != 0 || de.Diagnostics[0].Col != 0 {
		t.Errorf("WithParam(threshold, abc): %v; want one E-PARAM-001 at 0:0", err)
	}
	if _, err := r.Deploy(ctx, "09", fcExample(t, "09-params-and-quoting.cep"), bind, cep.WithParam("threshold", "1e400")); !errors.As(err, &de) {
		t.Errorf("WithParam(threshold, 1e400): %v; want a DeployError (the parser's lowering, not strconv)", err)
	}
	if _, err := r.Deploy(ctx, "n", fcIntParamSrc, cep.WithSink("O", &inmemory.Sink{}), cep.WithParam("n", "-9223372036854775808")); err != nil {
		t.Errorf("WithParam(n, the smallest int): %v; want a handle", err)
	}
}

// TestStatsAreKeyedByName: Stats' maps are keyed by the program's names, and a rule without a pattern counts no failed
// output and no match.
func TestStatsAreKeyedByName(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("RiskAlerts")
	h := fcDeploy(t, ctx, r, "09", fcExample(t, "09-params-and-quoting.cep"), bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "agent-events")
	fcSend(t, ctx, in, fcAgentEvent("a1", 0.9, "prod", fcAt(1)))
	fcSend(t, ctx, in, fcAgentEvent("a1", 0.9, "prod", fcAt(2)))
	fcStop(t, ctx, h)
	st := fcStats(t, ctx, h)
	want := cep.RuleStats{Suppressed: 1, OutboxHigh: 1, FailedOutputs: 0, MatchesHigh: 0, MatchesSkipped: 0}
	if rs := st.Rules["HighRisk"]; rs != want {
		t.Errorf("Rules[HighRisk] %+v; want %+v", rs, want)
	}
	if _, ok := st.Streams["agent-events"]; !ok {
		t.Errorf("Streams %v; want a row for agent-events", st.Streams)
	}
	if _, ok := st.Streams["0"]; ok {
		t.Error("Streams has a row keyed \"0\"; want names only")
	}
	if s := st.Sinks["RiskAlerts"]; len(s) != 1 {
		t.Errorf("Sinks[RiskAlerts] %v; want one binding", s)
	}
}

// TestSourceAndInputOnOneStream: a bound source and Input feed one stream.
func TestSourceAndInputOnOneStream(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	src := inmemory.NewSource(0)
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind, cep.WithSource("S", src))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i := 1; i <= 3; i++ {
		if err := src.Push(ctx, "", fcRow("src", int64(i), fcAt(float64(i)))); err != nil {
			t.Fatalf("Push: %v", err)
		}
		fcSend(t, ctx, in, fcRow("in", int64(i), fcAt(float64(i))))
	}
	src.Close()
	fcStop(t, ctx, h)
	if n := len(sink.Received()); n != 6 {
		t.Errorf("%d outputs; want 6", n)
	}
}

// TestWithSinkRefusesAChangelogOnlySink: a sink answering Changelog on an append stream is ErrSinkMode.
func TestWithSinkRefusesAChangelogOnlySink(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	cl := &fcFuncSink{mode: cepio.Changelog, write: func(context.Context, cepio.OutEvent) error { return nil }}
	_, err := r.Deploy(ctx, "09", fcExample(t, "09-params-and-quoting.cep"), cep.WithSink("RiskAlerts", cl))
	if !errors.Is(err, cep.ErrSinkMode) || !strings.Contains(err.Error(), "RiskAlerts") {
		t.Errorf("a Changelog sink on RiskAlerts: %v; want ErrSinkMode naming the stream", err)
	}
}

// TestUnknownNamesAndWrongStreamKindsReturnTheirSentinels: unknown stream and table names, and the wrong stream kind, each its sentinel.
func TestUnknownNamesAndWrongStreamKindsReturnTheirSentinels(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "tbl", fcTableSrc, bind)
	if _, err := h.Input("nope"); !errors.Is(err, cep.ErrUnknownStream) {
		t.Errorf("Input(nope): %v; want ErrUnknownStream", err)
	}
	if _, err := h.Input("O"); !errors.Is(err, cep.ErrNotASourceStream) {
		t.Errorf("Input(O): %v; want ErrNotASourceStream", err)
	}
	if _, err := h.Table("nope"); !errors.Is(err, cep.ErrUnknownTable) {
		t.Errorf("Table(nope): %v; want ErrUnknownTable", err)
	}
	if _, err := r.Deploy(ctx, "tbl", fcTableSrc, cep.WithSink("S", &inmemory.Sink{})); !errors.Is(err, cep.ErrNotADerivedStream) {
		t.Errorf("WithSink on a source stream: %v; want ErrNotADerivedStream", err)
	}
	if _, err := r.Deploy(ctx, "tbl", fcTableSrc, cep.WithSource("O", inmemory.NewSource(0))); !errors.Is(err, cep.ErrNotASourceStream) {
		t.Errorf("WithSource on a derived stream: %v; want ErrNotASourceStream", err)
	}
	if _, err := r.Deploy(ctx, "tbl", fcTableSrc, cep.WithSink("nope", &inmemory.Sink{})); !errors.Is(err, cep.ErrUnknownStream) {
		t.Errorf("WithSink on an unknown stream: %v; want ErrUnknownStream", err)
	}
	if _, err := r.Deploy(ctx, "tbl", fcTableSrc, cep.WithTableRows("nope")); !errors.Is(err, cep.ErrUnknownTable) {
		t.Errorf("WithTableRows on an unknown table: %v; want ErrUnknownTable", err)
	}
}

// TestUnbuiltConnectorAnnotation: example 01's @sink(type = 'http') is
// refused without a Go sink, naming http as not available in this release, and deploys with WithSink on that stream.
func TestUnbuiltConnectorAnnotation(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src := fcExample(t, "01-agent-kill-switch.cep")
	_, err := r.Deploy(ctx, "ann", src)
	if want := `@sink(type = "http") is not available in this release; bind a Go sink with WithSink`; !errors.Is(err, cep.ErrConnectorNotBuilt) || !strings.Contains(err.Error(), want) {
		t.Errorf("example 01 without a Go sink: %v; want ErrConnectorNotBuilt with %q", err, want)
	}
	if _, err := r.Deploy(ctx, "ann", src, cep.WithSink("AgentKillSwitch", &inmemory.Sink{})); err != nil {
		t.Errorf("example 01 with WithSink(AgentKillSwitch): %v; want a handle: a bound Go sink stands in for the unbuilt connector", err)
	}
}

// TestWithTableRowsAreVisibleToTheFirstEvent: the starting rows are written at Start
// before any source opens, so a source emitting at once sees them.
func TestWithTableRowsAreVisibleToTheFirstEvent(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	emitted := make(chan struct{}) // Stop refuses rows a source emits after it began, so the test waits for the
	// emits before stopping
	src := fcFuncSource(func(sctx context.Context, emit cepio.Emitter) error {
		for i, k := range []string{"a", "b"} {
			if err := emit.Emit(sctx, "", fcKey(k, fcAt(float64(i+1)))); err != nil {
				return err
			}
		}
		close(emitted)
		<-sctx.Done()
		return nil
	})
	row := func(w cepio.RowWriter) error {
		w.SetString(w.AttrIndex("k"), "a")
		w.SetInt(w.AttrIndex("v"), 1)
		return nil
	}
	h := fcDeploy(t, ctx, r, "tbl", fcTableSrc, bind, cep.WithSource("S", src), cep.WithTableRows("T", row))
	fcStart(t, ctx, h)
	select {
	case <-emitted:
	case <-ctx.Done():
		t.Fatalf("ceiling hit waiting for the source's emits: %v", ctx.Err())
	}
	fcStop(t, ctx, h)
	recs := sink.Received()
	if len(recs) != 1 || recs[0].Values[0] != "b" {
		t.Errorf("outputs %+v; want exactly b (a was in T before the first event)", recs)
	}
	bad := func(w cepio.RowWriter) error { w.SetInt(w.AttrIndex("v"), 1); return nil }
	if _, err := r.Deploy(ctx, "tbl", fcTableSrc, bind, cep.WithTableRows("T", bad)); err == nil || !strings.Contains(err.Error(), "\"k\"") {
		t.Errorf("WithTableRows with the key unset: %v; want a deploy error naming \"k\"", err)
	}
}

// TestEveryStartingRowOfATableIsVisibleToTheFirstEvent: WithTableRows with two rows for one table puts both in it
// at Start, before the first event. Keys a and b are in T, so of a, b and c the rule NotIn passes only c.
func TestEveryStartingRowOfATableIsVisibleToTheFirstEvent(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	row := func(k string) func(cepio.RowWriter) error {
		return func(w cepio.RowWriter) error {
			w.SetString(w.AttrIndex("k"), k)
			w.SetInt(w.AttrIndex("v"), 1)
			return nil
		}
	}
	h := fcDeploy(t, ctx, r, "tbl", fcTableSrc, bind, cep.WithTableRows("T", row("a"), row("b")))
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i, k := range []string{"a", "b", "c"} {
		fcSend(t, ctx, in, fcKey(k, fcAt(float64(i+1))))
	}
	fcStop(t, ctx, h)
	if recs := sink.Received(); len(recs) != 1 || recs[0].Values[0] != "c" {
		t.Errorf("outputs %+v; want exactly c (a and b, both starting rows of T, were in T before the first event)", recs)
	}
}

// TestAStartingRowWithANullKeyFailsDeployWithTheFacadesText: a null key in a starting row is refused by Deploy, in
// the facade's WithTableRows wording, before the engine sees the row.
func TestAStartingRowWithANullKeyFailsDeployWithTheFacadesText(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	_, bind := fcSink("O")
	nullKey := func(w cepio.RowWriter) error {
		w.SetNull(w.AttrIndex("k"))
		w.SetInt(w.AttrIndex("v"), 1)
		return nil
	}
	_, err := r.Deploy(ctx, "tbl", fcTableSrc, bind, cep.WithTableRows("T", nullKey))
	want := `cep: deploy tbl: WithTableRows("T"): cep: attribute "k" is not optional; SetNull was called`
	if err == nil || err.Error() != want {
		t.Errorf("Deploy with a null key in a starting row: %v; want %q", err, want)
	}
}

// boundaryTableSrc: a table whose columns can carry every value the engine's boundary refuses.
const boundaryTableSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

table T (k string, f float optional, o object optional, t timestamp optional) primary key (k);

stream O (k string, ts timestamp);

rule NotIn
  intent 'Keys not in T.'
  from S[k not in T]
  select k
  insert into O;
`

// twoTablesSrc: two tables, A declared first.
const twoTablesSrc = `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

table A (k string, v int) primary key (k);

table B (k string, v int) primary key (k);

stream O (k string, ts timestamp);

rule NotIn
  intent 'Keys in neither table.'
  from S[k not in A and k not in B]
  select k
  insert into O;
`

// TestWithTableRowsBadValueFailsTheDeploy: a starting row is checked as Table.Upsert checks it, so a NaN,
// malformed UTF-8, an object that is not compact JSON or a timestamp past year 9999 in WithTableRows fails Deploy, not
// Start.
func TestWithTableRowsBadValueFailsTheDeploy(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	key := func(w cepio.RowWriter) { w.SetString(w.AttrIndex("k"), "a") }
	for _, c := range []struct {
		name string
		fill func(cepio.RowWriter) error
	}{
		{"NaN", func(w cepio.RowWriter) error { key(w); w.SetFloat(w.AttrIndex("f"), math.NaN()); return nil }},
		{"+Inf", func(w cepio.RowWriter) error { key(w); w.SetFloat(w.AttrIndex("f"), math.Inf(1)); return nil }},
		{"malformed UTF-8 key", func(w cepio.RowWriter) error { w.SetString(w.AttrIndex("k"), "\xff"); return nil }},
		{"object not compact", func(w cepio.RowWriter) error { key(w); w.SetObject(w.AttrIndex("o"), `{ "a": 1 }`); return nil }},
		{"object not JSON", func(w cepio.RowWriter) error { key(w); w.SetObject(w.AttrIndex("o"), `[1,`); return nil }},
		{"year 10000", func(w cepio.RowWriter) error { key(w); w.SetTimestamp(w.AttrIndex("t"), 253402300800000); return nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, bind := fcSink("O")
			h, err := r.Deploy(ctx, "tbl", boundaryTableSrc, bind, cep.WithTableRows("T", c.fill))
			if err != nil {
				return // refused at Deploy: the contract
			}
			serr := h.Start(ctx)
			t.Errorf("Deploy accepted a starting row with %s; Start then returned %v; want Deploy to refuse it: a row TableWrite would refuse fails the deploy, not the start", c.name, serr)
			_ = h.Undeploy(ctx)
		})
	}
}

// TestStartingTableRowsAreWrittenInTableOrder: starting rows are written table by table in declaration order, so the
// recording of two identical deploys is the same bytes, A's starting rows before B's, whatever order the options came
// in.
func TestStartingTableRowsAreWrittenInTableOrder(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	row := func(k string) func(cepio.RowWriter) error {
		return func(w cepio.RowWriter) error {
			w.SetString(w.AttrIndex("k"), k)
			w.SetInt(w.AttrIndex("v"), 1)
			return nil
		}
	}
	bad := 0
	const runs = 24
	for range runs {
		var buf bytes.Buffer
		_, bind := fcSink("O")
		h := fcDeploy(t, ctx, r, "two", twoTablesSrc, bind, cep.WithRecording(&buf),
			cep.WithTableRows("B", row("b")), cep.WithTableRows("A", row("a")))
		fcStart(t, ctx, h)
		fcStop(t, ctx, h)
		if err := h.Undeploy(ctx); err != nil {
			t.Fatalf("Undeploy: %v", err)
		}
		rec := buf.String()
		ia, ib := strings.Index(rec, `"table":"A"`), strings.Index(rec, `"table":"B"`)
		if ia < 0 || ib < 0 {
			t.Fatalf("recording has no table records for A and B:\n%s", rec)
		}
		if ia > ib {
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("in %d of %d identical deploys B's starting rows were recorded before A's; want A first every time (table order)", bad, runs)
	}
}

// TestWithParamRefusesUndeclaredAndMistypedOverrides (SPEC §2.4): an override of a param the program does not
// declare, and an override of the wrong literal kind, are Deploy errors; every literal kind the language writes is
// accepted for a param of that kind; two malformed overrides are reported together, in a stable order.
func TestWithParamRefusesUndeclaredAndMistypedOverrides(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	src := fcExampleWithoutExpects(t, "09-params-and-quoting.cep")
	_, bind := fcSink("RiskAlerts")
	if h, err := r.Deploy(ctx, "09", src, bind, cep.WithParam("threshhold", "0.5")); err == nil {
		t.Errorf("WithParam of an undeclared param (threshhold, a typo of threshold) deployed; want a Deploy error naming it, not a silently ignored override")
		_ = h.Undeploy(ctx)
	}
	if h, err := r.Deploy(ctx, "09", src, bind, cep.WithParam("threshold", "'high'")); err == nil {
		t.Errorf("WithParam(threshold float, a string literal) deployed; want a Deploy error")
		_ = h.Undeploy(ctx)
	}
	for _, c := range []struct{ name, lit string }{
		{"threshold", "-0.5"}, {"threshold", "1"}, {"lookback", "5 min"}, {"lookback", "1 hour 30 min"},
		{"label", `'it\'s'`}, {"strict", "false"},
	} {
		h, err := r.Deploy(ctx, "09", src, bind, cep.WithParam(c.name, c.lit))
		if err != nil {
			t.Errorf("WithParam(%s, %s): %v; want a handle", c.name, c.lit, err)
			continue
		}
		_ = h.Undeploy(ctx)
	}
	var first string
	for i := range 16 {
		_, err := r.Deploy(ctx, "09", src, bind, cep.WithParam("threshold", "abc"), cep.WithParam("label", "x y"))
		var de *cep.DeployError
		if !errors.As(err, &de) || len(de.Diagnostics) != 2 {
			t.Fatalf("two malformed overrides: %v; want one DeployError with two E-PARAM-001", err)
		}
		got := de.Diagnostics[0].Message + " | " + de.Diagnostics[1].Message
		if i == 0 && strings.Contains(got, "pragma") {
			t.Errorf("a malformed override's message: %s\nwant it to say why the text is not a literal, not that a file lacks its version pragma (parser.ParseLiteral maps the grammar's error as a file's)", got)
		}
		if i == 0 {
			first = got
		} else if got != first {
			t.Errorf("two malformed overrides reported in a different order on deploy %d:\n%s\nfirst:\n%s\nwant one stable order (the overrides range over a map)", i, got, first)
			break
		}
	}
}
