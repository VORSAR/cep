package validate_test

// A partition clause that keys one stream twice is refused at deploy (E-PART-004, reported by bounds.go), so no plan
// ever keeps one key of the two and drops the other.

import (
	"testing"

	"github.com/vorsar/cep/internal/parser"
	"github.com/vorsar/cep/internal/validate"
)

// streamKeyedTwiceProgram keys stream S twice in one partition clause: by k and by j. validate.Check refuses it:
// E-PART-004 at the second key.
const streamKeyedTwiceProgram = `language cep/0.1;

stream S (k string, j string, ts timestamp)
  time ts watermark bounded 1 min;

stream O (k string, j string, ts timestamp);

rule Pair
  intent 'Alert per (k, j) at most once per 5 min.'
  partition by k of S, j of S ttl 10 min
  from S
  select k, j
  output first every 5 min
  insert into O;
`

// TestCheckRefusesAStreamKeyedTwiceInOnePartitionClause: a partition clause naming two keys of one stream is refused
// at deploy (a stream named twice in a partition clause is refused, E-PART-004): validate.Check returns no app and
// that one diagnostic, so no plan ever keeps one key of the two and drops the other.
func TestCheckRefusesAStreamKeyedTwiceInOnePartitionClause(t *testing.T) {
	t.Parallel()
	res, err := parser.Parse("bk-twokeys.cep", streamKeyedTwiceProgram)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	app, diags := validate.Check(res.App, validate.Options{})
	if app != nil || len(diags) != 1 || diags[0].Code != "E-PART-004" {
		t.Fatalf("validate.Check = app %v, %v; want no app and one E-PART-004 (SPEC: a stream keyed twice in one partition clause is refused)", app != nil, diags)
	}
}
