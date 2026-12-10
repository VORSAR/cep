package cep_test

// Once Close has begun, Deploy is refused at once with
// ErrClosed — no parse-to-bind pipeline, no connector factory called. Prefix: fr.

import (
	"errors"
	"strings"
	"testing"

	"github.com/vorsar/cep"
)

// TestExpectThenComparesAnObjectFieldByValue (SPEC §6.8): an object field in a block takes a string holding its JSON text; the
// then-record compares the object.
func TestExpectThenComparesAnObjectFieldByValue(t *testing.T) {
	t.Parallel()
	prog := func(then string) string {
		return "language cep/0.1;\n\n" +
			"stream S (k string, doc object, ts timestamp)\n  time ts watermark bounded 1 min;\n\n" +
			"stream O (k string, doc object, ts timestamp);\n\n" +
			"rule R\n  intent 'Pass every key with its document.'\n  from S\n" +
			"  expect given S [ {k: 'a', doc: '{ \"tool\": \"rm\", \"args\": [1, 2] }', ts: timestamp '2026-01-01T10:00:00Z'} ]\n" +
			"         then O [ {k: 'a', doc: '" + then + "'} ]\n" +
			"  select k, doc\n  insert into O;\n"
	}
	if _, err := exDeploy(t, prog(`{"tool":"rm","args":[1,2]}`)); err != nil {
		t.Errorf("the same object, written compact in the then-record: %v; want it deployed", err)
	}
	_, err := exDeploy(t, prog(`{"tool":"ls"}`))
	var de *cep.DeployError
	if !errors.As(err, &de) || len(de.Diagnostics) != 1 || de.Diagnostics[0].Code != "E-EXP-001" || !strings.Contains(de.Diagnostics[0].Message, "doc is ") {
		t.Errorf("another object in the then-record: %v; want one E-EXP-001 naming doc", err)
	}
}
