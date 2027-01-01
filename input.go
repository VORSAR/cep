package cep

import (
	"context"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/runtime"
	cepio "github.com/vorsar/cep/io"
)

// StreamInput feeds one source stream. It holds only ids and the schema, so it is safe for concurrent use.
type StreamInput struct {
	rt       *runtime.Runtime
	app      runtime.AppID
	stream   int
	attrs    []event.Attr
	names    []string
	timeAttr int
}

func newStreamInput(rt *runtime.Runtime, app runtime.AppID, stream int, sch event.Schema) *StreamInput {
	attrs := make([]event.Attr, sch.NumAttrs())
	for i := range attrs {
		attrs[i] = sch.Attr(i)
	}
	return &StreamInput{rt: rt, app: app, stream: stream, attrs: attrs, names: names(sch), timeAttr: sch.TimeAttr()}
}

// SendRow allocates the row, calls fill, checks it and hands it to the engine, which keeps it. It blocks for
// backpressure and respects ctx. batchID names the source batch the row belongs to; "" for none. Any other id must be
// well-formed UTF-8 and, with the row, fit one recording line (16 MiB, every byte of a text counted as six), or SendRow
// returns an error, whether or not the app records. A row dated more than Config.MaxAhead past its arrival is no error
// here: the engine refuses it at intake and counts it in Rejected.
//
// The row arrives when fill has returned, before SendRow waits for room. What the caller held back before that counts
// as the stream's own delay.
func (h *StreamInput) SendRow(ctx context.Context, batchID string, fill func(cepio.RowWriter) error) error {
	w := newStreamRow(h.attrs, h.names, h.timeAttr)
	if err := w.run(fill); err != nil {
		return err
	}
	e := event.Event{StreamID: h.stream, Values: w.values, BatchID: batchID}
	if h.timeAttr != event.ArrivalTime {
		e.Ts = w.values[h.timeAttr].T
	}
	return mapErr(h.rt.Send(ctx, h.app, e))
}

// EndBatch is the batch-close signal: recorded and counted. batchID must not be empty, must be well-formed UTF-8 and
// must fit one recording line: about 2.7 million bytes, and the error for a longer one names the exact number. This
// holds whether or not the app records.
func (h *StreamInput) EndBatch(ctx context.Context, batchID string) error {
	return mapErr(h.rt.BatchEnd(ctx, h.app, h.stream, batchID))
}

// emitter is a source's Emitter over a StreamInput.
type emitter struct{ h *StreamInput }

func (e *emitter) Emit(ctx context.Context, batchID string, fill func(cepio.RowWriter) error) error {
	return e.h.SendRow(ctx, batchID, fill)
}

func (e *emitter) EndBatch(ctx context.Context, batchID string) error {
	return e.h.EndBatch(ctx, batchID)
}

// names is a schema's attribute names, for AttrIndex (built once per handle).
func names(sch event.Schema) []string {
	out := make([]string, sch.NumAttrs())
	for i := range out {
		out[i] = sch.Attr(i).Name
	}
	return out
}
