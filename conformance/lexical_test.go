package conformance_test

// The source's lexical rules through the public API (SPEC §2).

import (
	"errors"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// TestDeployRefusesANonUTF8StringLiteral: SPEC §2.1 says source is UTF-8, yet a string literal holding a raw 0xFF
// byte lexes, and a block giving it passes: the filter and the then-record compare the same malformed bytes. No live
// event can carry them (a payload's malformed UTF-8 becomes U+FFFD; a Go entry point refuses it), so the block proves
// a path the deployed rule can never take. Deploy must refuse the source.
func TestDeployRefusesANonUTF8StringLiteral(t *testing.T) {
	t.Parallel()
	const bad = "\xff"
	src := "language cep/0.1;\n\n" +
		"stream S (k string, ts timestamp)\n  time ts watermark bounded 1 min;\n\n" +
		"stream O (k string, ts timestamp);\n\n" +
		"rule R\n  intent 'Pass the one key.'\n  from S[k == '" + bad + "']\n" +
		"  expect given S [ {k: '" + bad + "', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
		"         then O [ {k: '" + bad + "'} ]\n" +
		"  select k\n  insert into O;\n"
	if _, err := exDeploy(t, src); err == nil {
		t.Errorf("Deploy of a source holding a 0xFF byte in its string literals: deployed, its block passing; want it refused (SPEC 2.1: source is UTF-8)")
	}
}

// lexRule is a rule that forwards the events whose k is the literal quoted.
func lexRule(quoted string) string {
	return `language cep/0.1;

stream S (k string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, ts timestamp);

rule R
  intent 'Pass the one key.'
  from S[k == ` + quoted + `]
  select k
  insert into O;
`
}

// TestAnEmojiWrittenAsTwoCodesMatchesTheEventsEmoji: SPEC §2.4: a rule that writes an emoji as its two \u codes matches
// the event that holds the emoji, and not one that holds two replacement characters.
func TestAnEmojiWrittenAsTwoCodesMatchesTheEventsEmoji(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	sink := &inmemory.Sink{}
	h, err := fcNew(t, cep.Config{}).Deploy(ctx, "emoji", lexRule(`'\uD83D\uDE00'`), cep.WithSink("O", sink))
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	if err := h.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	in, err := h.Input("S")
	if err != nil {
		t.Fatalf("Input: %v", err)
	}
	for _, k := range []string{"\uFFFD\uFFFD", "😀", "x"} {
		if err := in.SendRow(ctx, "", func(w cepio.RowWriter) error {
			w.SetString(w.AttrIndex("k"), k)
			w.SetTimestamp(w.AttrIndex("ts"), fcT0)
			return nil
		}); err != nil {
			t.Fatalf("SendRow(%q): %v", k, err)
		}
	}
	if _, err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	var got []any
	for _, r := range sink.Received() {
		got = append(got, r.Values[0])
	}
	if len(got) != 1 || got[0] != "😀" {
		t.Errorf("the rule forwarded %q; want the emoji's event alone", got)
	}
}

// TestDeployRefusesHalfAnEmojiAtItsPlace: SPEC §2.4: half of the emoji's code alone is refused at the half.
func TestDeployRefusesHalfAnEmojiAtItsPlace(t *testing.T) {
	t.Parallel()
	_, err := exDeploy(t, lexRule(`'go \uD83D'`))
	de, ok := errors.AsType[*cep.DeployError](err)
	if !ok || len(de.Diagnostics) != 1 {
		t.Fatalf("Deploy: %v; want one diagnostic", err)
	}
	// line 10 is `  from S[k == 'go \uD83D']`: the string opens at column 15 and the half stands three characters on
	if d := de.Diagnostics[0]; d.Code != "E-STR-002" || d.Line != 10 || d.Col != 19 || d.Fix == "" {
		t.Errorf("%s at %d:%d %q, fix %q; want E-STR-002 at 10:19 with a fix", d.Code, d.Line, d.Col, d.Message, d.Fix)
	}
}
