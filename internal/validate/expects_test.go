package validate

// E-EXP-002's message for each mistake an expect block can make, read from the test programs in testdata/
// (TestEachCounterProgramRaisesItsOneFinding pins the code and the position), and the required-attribute check's
// exception for the engine-owned text_invisibles.

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestExpectMistakeMessages: each program's one finding reads `expect block 1 of rule R: ` then its row's text; a
// row with a `did you mean` suffix is matched up to it.
func TestExpectMistakeMessages(t *testing.T) {
	t.Parallel()
	const at = "expect block 1 of rule R: "
	for _, c := range []struct{ row, file, msg string }{
		{"unknown-stream-or-table", "given-unknown-stream", "unknown stream Q"},
		{"unknown-stream-or-table", "then-unknown-stream", "unknown stream Alerts"},
		{"unknown-stream-or-table", "given-table-unknown-table", "unknown table U"},
		{"unknown-attribute", "given-unknown-field", "S has no attribute m"},
		{"unknown-attribute", "then-unknown-field", "Out has no attribute n"},
		{"unknown-attribute", "given-table-unknown-column", "T has no attribute v"},
		{"wrong-type", "given-wrong-type", "S.n is int; the block gives a string value"},
		{"wrong-type", "then-wrong-type", "Out.k is string; the block gives an int value"},
		{"wrong-type", "given-table-wrong-type", "T.k is string; the block gives an int value"},
		{"required-attribute-missing", "given-null-required", "S.n is required; the block gives it null"},
		{"required-attribute-missing", "given-omitted-required", "S.n is required; the block leaves it out"},
		{"required-attribute-missing", "given-null-time", "S.ts is required; the block gives it null"},
		{"required-attribute-missing", "given-omitted-time", "S.ts is required; the block leaves it out"},
		{"required-attribute-missing", "given-table-null-key", "T.k is required; the block gives it null"},
		{"required-attribute-missing", "given-table-omitted-column", "T.v is required; the block leaves it out"},
		{"null-for-a-never-null-attribute", "then-null-required", "Out.k is never null; the block expects null"},
		{"field-written-twice", "given-duplicate-field", "field n is written twice in one record"},
		{"outside-the-rule", "given-unread-stream", "rule R does not read U"},
		{"outside-the-rule", "given-table-unread", "rule R does not read table T2"},
		{"outside-the-rule", "then-not-target", "rule R inserts into Out, not Out2"},
		{"arrival-stamped-stream", "given-arrival-stream", "A is stamped on arrival; a block cannot give it events"},
		{"stream-given-twice", "given-stream-twice", "S is given twice; give each stream one list"},
		{"engine-computed", "given-text-invisibles", "S.text_invisibles is computed by the engine; a block cannot give it"},
		{"wrong-type", "given-object-not-json", "S.doc is object; the block's string is not one JSON object or array"},
	} {
		t.Run(c.row+"/"+c.file, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join("testdata", "e-exp-002-"+c.file+".cep")
			got := findings(t, path, readFile(t, path), Options{})
			if len(got) != 1 || got[0].Code != "E-EXP-002" {
				t.Fatalf("want one E-EXP-002; got %d: %v", len(got), got)
			}
			if want := at + c.msg; got[0].Msg != want && !strings.HasPrefix(got[0].Msg, want+"; did you mean ") {
				t.Errorf("message %q\nwant      %q", got[0].Msg, want)
			}
		})
	}
}

// TestOmittedTextInvisiblesIsAccepted: the required-attribute check's exception — a given record that leaves out the
// engine-owned text_invisibles is valid (the ingest step computes it). The test fails if the required-attribute check
// reads every declared attribute without the exception (drop its `a.Name == event.InvisiblesAttr` skip, or its
// equivalent).
func TestOmittedTextInvisiblesIsAccepted(t *testing.T) {
	t.Parallel()
	const src = `language cep/0.1;

stream S (k string, text_invisibles bool, ts timestamp)
  time ts watermark bounded 1 min;

table T (k string) primary key (k);

stream Out (k string, ts timestamp);

rule R
  intent 'Forward the keys not in T.'
  from S[k not in T]
  expect given S [ {k: 'a', ts: timestamp '2026-01-01T10:00:00Z'} ]
         then Out [ {k: 'a', ts: timestamp '2026-01-01T10:00:00Z'} ]
  select k
  insert into Out;
`
	if got := findings(t, "text-invisibles-omitted.cep", src, Options{}); len(got) != 0 {
		t.Errorf("a given record without text_invisibles: %v; want no finding", got)
	}
}
