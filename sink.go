package cep

import (
	"context"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
	cepio "github.com/vorsar/cep/io"
)

// adaptSink wraps a cepio.Sink as the engine's sink: each output's canonical JSON is a fresh slice the sink may
// keep; Row reads the output's values until Write returns; ctx is the app's sink context, cancelled when Undeploy or
// Close removes the app, or when Close ends without removing it (at its deadline, or after a failed removal).
func adaptSink(stream string, sch event.Schema, s cepio.Sink) func(ctx context.Context) runtime.Sink {
	attrs := make([]event.Attr, sch.NumAttrs())
	for i := range attrs {
		attrs[i] = sch.Attr(i)
	}
	ns := names(sch)
	return func(ctx context.Context) runtime.Sink {
		return func(e event.Event) error {
			canon, err := playback.AppendEvent(nil, sch, e)
			if err != nil {
				return err // the encoder refused the output: counted as a sink error
			}
			return s.Write(ctx, cepio.OutEvent{Stream: stream, Timestamp: e.Ts, Row: &rowReader{attrs: attrs, names: ns,
				values: e.Values}, Canonical: canon})
		}
	}
}

// rowReader is the facade's RowReader over an output's values.
type rowReader struct {
	attrs  []event.Attr
	names  []string
	values []event.Value
}

func (r *rowReader) get(attr int, kind event.Type) (event.Value, bool) {
	if attr < 0 || attr >= len(r.values) {
		return event.Value{}, false
	}
	v := r.values[attr]
	if v.Null || v.Kind != kind {
		return event.Value{}, false
	}
	return v, true
}

func (r *rowReader) String(attr int) (string, bool) {
	v, ok := r.get(attr, event.TString)
	return v.Str, ok
}
func (r *rowReader) Int(attr int) (int64, bool) { v, ok := r.get(attr, event.TInt); return v.I, ok }
func (r *rowReader) Float(attr int) (float64, bool) {
	v, ok := r.get(attr, event.TFloat)
	return v.F, ok
}
func (r *rowReader) Bool(attr int) (bool, bool) { v, ok := r.get(attr, event.TBool); return v.B, ok }
func (r *rowReader) Timestamp(attr int) (int64, bool) {
	v, ok := r.get(attr, event.TTimestamp)
	return v.T, ok
}
func (r *rowReader) Duration(attr int) (int64, bool) {
	v, ok := r.get(attr, event.TDuration)
	return v.D, ok
}
func (r *rowReader) Object(attr int) (string, bool) {
	v, ok := r.get(attr, event.TObject)
	if !ok {
		return "", false
	}
	s, isText := v.Obj.(string)
	return s, isText
}
func (r *rowReader) IsNull(attr int) bool {
	return attr < 0 || attr >= len(r.values) || r.values[attr].Null
}
func (r *rowReader) AttrIndex(name string) int { return attrIndex(r.names, name) }
func (r *rowReader) AttrType(attr int) cepio.Type {
	if attr < 0 || attr >= len(r.attrs) {
		return cepio.Invalid
	}
	return cepio.Type(r.attrs[attr].Type)
}
func (r *rowReader) Len() int { return len(r.values) }
