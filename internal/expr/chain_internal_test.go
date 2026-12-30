package expr

import (
	"math"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// notesRow is a match of two captures of the stream "Notes" (text string, weight float).
type notesRow struct {
	Row
	texts   [2]string
	weights [2]float64
}

func (r *notesRow) Event(slot int) event.Event {
	return event.Event{Values: []event.Value{
		{Kind: event.TString, Str: r.texts[slot]}, {Kind: event.TFloat, F: r.weights[slot]}}}
}

// notesChain is chain(a, b) over notesRow, its buffer still cold.
func notesChain(t *testing.T) *chain {
	t.Helper()
	notes, err := event.NewSchema("Notes", []event.Attr{{Name: "text", Type: event.TString},
		{Name: "weight", Type: event.TFloat}}, event.ArrivalTime)
	if err != nil {
		t.Fatal(err)
	}
	return &chain{entries: []chainEntry{{step: "a", slot: 0, schema: notes}, {step: "b", slot: 1, schema: notes}}}
}

// notesList is the text of chain(a, b) over captures with these texts, both of weight 0.
func notesList(a, b string) string {
	const from, to = `{"attrs":{"text":"`, `","stream":"Notes","ts":"1970-01-01T00:00:00.000Z"}`
	return "[" + from + a + `","weight":0},"step":"a` + to + "," + from + b + `","weight":0},"step":"b` + to + "]"
}

// TestChainKeepsItsBufferUpToItsLimit: the memory of a chain's text serves the next match, so a small chain settles;
// memory above maxChainBuffer is let go after the call that needed it, whether that call gave its list or failed, so
// one large alert does not hold its size for the life of the shard.
func TestChainKeepsItsBufferUpToItsLimit(t *testing.T) {
	t.Parallel()
	small := &notesRow{texts: [2]string{"x", "y"}}
	large := &notesRow{texts: [2]string{strings.Repeat("l", 2*maxChainBuffer), "y"}}
	largeThenBad := &notesRow{texts: large.texts, weights: [2]float64{0, math.NaN()}}
	for _, c := range []struct {
		name  string
		room  int // the buffer's capacity before the call
		match *notesRow
		want  string // "": the call fails
		kept  bool   // the same memory is the next call's buffer
	}{
		{"a small list in a small buffer", 1024, small, notesList("x", "y"), true},
		{"a small list in a buffer at the limit", maxChainBuffer, small, notesList("x", "y"), true},
		{"a small list in a buffer above the limit", maxChainBuffer + 1, small, notesList("x", "y"), false},
		{"a list above the limit", 1024, large, notesList(large.texts[0], "y"), false},
		{"a list above the limit whose second capture fails", 1024, largeThenBad, "", false},
	} {
		node := notesChain(t)
		node.buf = make([]byte, 0, c.room)
		before := &node.buf[:1][0]
		v, err := node.Eval(c.match)
		if text, _ := v.Obj.(string); text != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s: Eval gave %d bytes, %v; want %d bytes", c.name, len(text), err, len(c.want))
		}
		if c.kept && (cap(node.buf) != c.room || &node.buf[:1][0] != before) {
			t.Errorf("%s: the next call's buffer holds %d bytes; want the same %d", c.name, cap(node.buf), c.room)
		}
		if !c.kept && cap(node.buf) != 0 {
			t.Errorf("%s: %d bytes are kept; want none", c.name, cap(node.buf))
		}
		if v, err := node.Eval(small); err != nil || v.Obj != any(notesList("x", "y")) {
			t.Errorf("%s: the next match's chain = %v, %v; want %s", c.name, v.Obj, err, notesList("x", "y"))
		}
	}
}
