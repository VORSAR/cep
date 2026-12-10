package inmemory_test

// The inmemory Sink: it collects a copy of every output, every attribute type included, keeps each output's Canonical
// and Values across a thousand outputs, and accepts Append.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/vorsar/cep"
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

// TestSinkCollectsCopies: Received returns a copy (mutating it leaves the next Received unchanged); concurrent Received is
// safe under -race; Reset forgets.
func TestSinkCollectsCopies(t *testing.T) {
	t.Parallel()
	ctx := testCtx(t)
	src := inmemory.NewSource(0)
	h, sink := deployForward(t, ctx, src)
	for i := 1; i <= 3; i++ {
		if err := src.Push(ctx, "", keyRow("a", i)); err != nil {
			t.Fatalf("Push: %v", err)
		}
	}
	src.Close()
	if _, err := h.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	first := sink.Received()
	if len(first) != 3 {
		t.Fatalf("%d records; want 3", len(first))
	}
	first[0].Stream = "mutated"
	first[0].Canonical[0] = 'X'
	first[0].Values[0] = "mutated"
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = sink.Received() }()
	}
	wg.Wait()
	second := sink.Received()
	if second[0].Stream != "O" || second[0].Canonical[0] != '{' || second[0].Values[0] != "a" {
		t.Errorf("the second Received saw the mutation: %+v", second[0])
	}
	sink.Reset()
	if n := len(sink.Received()); n != 0 {
		t.Errorf("%d records after Reset; want 0", n)
	}
}

// TestSinkAcceptsAppend: the sink's mode is Append.
func TestSinkAcceptsAppend(t *testing.T) {
	t.Parallel()
	if m := (&inmemory.Sink{}).Accepts(); m != cepio.Append {
		t.Errorf("Accepts() %v; want Append", m)
	}
	_ = os.Getpid
}

// everyTypeRow is an OutEvent row over fixed values of every type, for the sink's per-type copies.
type everyTypeRow struct{}

func (everyTypeRow) String(int) (string, bool)    { return "s", true }
func (everyTypeRow) Int(int) (int64, bool)        { return 1, true }
func (everyTypeRow) Float(int) (float64, bool)    { return 1.5, true }
func (everyTypeRow) Bool(int) (bool, bool)        { return true, true }
func (everyTypeRow) Timestamp(int) (int64, bool)  { return 1000, true }
func (everyTypeRow) Duration(int) (int64, bool)   { return 2000, true }
func (everyTypeRow) Object(int) (string, bool)    { return `{"a":1}`, true }
func (everyTypeRow) IsNull(attr int) bool         { return attr == 7 }
func (everyTypeRow) AttrIndex(string) int         { return -1 }
func (everyTypeRow) Len() int                     { return 8 }
func (everyTypeRow) AttrType(attr int) cepio.Type { return cepio.Type(attr) } // 0 Invalid, 1 String … 7 Object

// TestSinkCopiesEveryAttributeTypeAndLeavesNullsNil: Write reads each attribute by its type into a Go value; a null and an Invalid type
// stay nil.
func TestSinkCopiesEveryAttributeTypeAndLeavesNullsNil(t *testing.T) {
	t.Parallel()
	var s inmemory.Sink
	if err := s.Write(context.Background(), cepio.OutEvent{Stream: "O", Timestamp: 1, Row: everyTypeRow{}, Canonical: []byte("x")}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	recs := s.Received()
	want := []any{nil, "s", int64(1), 1.5, true, int64(1000), int64(2000), nil}
	if len(recs) != 1 || len(recs[0].Values) != len(want) {
		t.Fatalf("records %+v", recs)
	}
	for i, w := range want {
		if recs[0].Values[i] != w {
			t.Errorf("Values[%d] = %v (%T); want %v (%T)", i, recs[0].Values[i], recs[0].Values[i], w, w)
		}
	}
	s.Reset()
	if n := len(s.Received()); n != 0 {
		t.Errorf("%d records after Reset; want 0", n)
	}
}

// TestInmemorySinkKeepsEveryOutputsCanonicalAndValues: after 1000 outputs every record's Canonical still parses and matches its row.
func TestInmemorySinkKeepsEveryOutputsCanonicalAndValues(t *testing.T) {
	t.Parallel()
	ctx := fcCeiling(t)
	r := fcNew(t, cep.Config{})
	sink, bind := fcSink("O")
	h := fcDeploy(t, ctx, r, "fwd", fcFwdSrc, bind)
	fcStart(t, ctx, h)
	in := fcInput(t, h, "S")
	for i := 0; i < 1000; i++ {
		fcSend(t, ctx, in, fcRow(fmt.Sprint(i), int64(i), fcAt(float64(i))))
	}
	fcStop(t, ctx, h)
	recs := sink.Received()
	if len(recs) != 1000 {
		t.Fatalf("%d records; want 1000", len(recs))
	}
	for i, rec := range recs {
		var m map[string]any
		if err := json.Unmarshal(rec.Canonical, &m); err != nil {
			t.Fatalf("record %d: Canonical %q does not parse: %v", i, rec.Canonical, err)
		}
		attrs, _ := m["attrs"].(map[string]any) // Canonical is the whole canonical line (ADR-0003/0005), the attrs inside it
		if attrs["s"] != fmt.Sprint(i) || rec.Values[0] != fmt.Sprint(i) {
			t.Fatalf("record %d: Canonical s %v, Values[0] %v; want %d", i, attrs["s"], rec.Values[0], i)
		}
	}
	_ = inmemory.Record{}
}
