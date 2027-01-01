package playback

import (
	"bufio"
	"errors"
	"fmt"
	"io"

	"github.com/vorsar/cep/internal/event"
)

// maxLine is the longest line a log may hold: event.MaxLogLine, which live intake honours too.
const maxLine = event.MaxLogLine

var errReadLineTooLong = errors.New("line too long")

// Reader reads a log one record at a time. Its first fault stops it: Next returns the same *LoadError from then on.
// Only an event's attrs are read by an event's decoder (sdec). Everything else is no event, so the engine's name on a
// stream, event.InvisiblesAttr, is there a table's column or an unknown key (event.NewRecordDecoder).
type Reader struct {
	br        *bufio.Reader
	app       *App
	env       *event.Decoder
	header    *event.Decoder
	rejected  *event.Decoder
	streams   map[string]int
	tables    map[string]int
	sdec      []*event.Decoder // per stream: its payload
	tput      []*event.Decoder // per table: a full row
	tdel      []*event.Decoder // per table: its key columns, in key order
	tkey      [][]int          // per table: the key columns' attribute indexes
	line      int
	records   int
	recording bool
	stopped   bool
	last      int64 // a recording's latest arrival or tick
	err       error
	envBuf    []event.Value
}

// NewReader reads src against app; an invalid App is an error.
func NewReader(src io.Reader, app *App) (*Reader, error) {
	if err := validateApp(app); err != nil {
		return nil, err
	}
	envSchema, hdrSchema, rejSchema, err := envelopeSchemas()
	if err != nil {
		return nil, err
	}
	r := &Reader{
		br: bufio.NewReaderSize(src, 64<<10), app: app, env: event.NewRecordDecoder(envSchema),
		header: event.NewRecordDecoder(hdrSchema), rejected: event.NewRecordDecoder(rejSchema),
		streams: map[string]int{}, tables: map[string]int{},
	}
	for i, s := range app.Streams {
		r.streams[s.Schema.Stream()] = i
		r.sdec = append(r.sdec, event.NewDecoder(s.Schema))
	}
	for i, t := range app.Tables {
		if err := r.addTable(i, t); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// envelopeSchemas are the schemas every log line is first decoded against: the envelope, the recording header and
// the rejected record.
func envelopeSchemas() (env, header, rejected event.Schema, err error) {
	envSchema, err := event.NewSchema("log", envelopeAttrs[:], event.ArrivalTime)
	if err != nil {
		return env, header, rejected, fmt.Errorf("playback: the envelope schema: %w", err)
	}
	hdrSchema, err := event.NewSchema("recording", []event.Attr{{Name: "start", Type: event.TTimestamp}},
		event.ArrivalTime)
	if err != nil {
		return env, header, rejected, fmt.Errorf("playback: the header schema: %w", err)
	}
	rejSchema, err := event.NewSchema("rejected", []event.Attr{{Name: "attr", Type: event.TString, Optional: true}, {
		Name: "reason", Type: event.TString}}, event.ArrivalTime)
	if err != nil {
		return env, header, rejected, fmt.Errorf("playback: the rejected record's schema: %w", err)
	}
	return envSchema, hdrSchema, rejSchema, nil
}

// addTable adds table t, id i: its name, its full-row and key-column decoders and its key columns' attribute indexes;
// a key column t does not declare is an error.
func (r *Reader) addTable(i int, t Table) error {
	r.tables[t.Name] = i
	full, err := event.NewSchema(t.Name, t.Attrs, event.ArrivalTime)
	if err != nil {
		return fmt.Errorf("playback: table %q: %w", t.Name, err)
	}
	keyAttrs := make([]event.Attr, len(t.Key))
	keyIdx := make([]int, len(t.Key))
	for j, col := range t.Key {
		keyIdx[j] = -1
		for k, a := range t.Attrs {
			if a.Name == col {
				keyAttrs[j], keyIdx[j] = event.Attr{Name: a.Name, Type: a.Type}, k
			}
		}
		if keyIdx[j] < 0 {
			return fmt.Errorf("playback: table %q: key column %q is not declared", t.Name, col)
		}
	}
	keys, err := event.NewSchema(t.Name, keyAttrs, event.ArrivalTime)
	if err != nil {
		return fmt.Errorf("playback: table %q's key: %w", t.Name, err)
	}
	r.tput = append(r.tput, event.NewRecordDecoder(full))
	r.tdel = append(r.tdel, event.NewRecordDecoder(keys))
	r.tkey = append(r.tkey, keyIdx)
	return nil
}

// validateApp checks what a log is read against: unique, non-empty stream and table names, no negative bound.
func validateApp(app *App) error {
	if app == nil {
		return errors.New("playback: no app")
	}
	if err := validateStreams(app); err != nil {
		return err
	}
	return validateTables(app)
}

// validateStreams checks app's streams in order: each has a schema, a name declared once and no negative bound.
func validateStreams(app *App) error {
	seen := map[string]bool{}
	for i, s := range app.Streams {
		name := s.Schema.Stream()
		switch {
		case name == "" || s.Schema.NumAttrs() == 0:
			return fmt.Errorf("playback: stream %d has no schema", i)
		case seen[name]:
			return fmt.Errorf("playback: stream %q is declared twice", name)
		case s.Delay < 0 || s.IdleAfter < 0:
			return fmt.Errorf("playback: stream %q has a negative bound", name)
		}
		seen[name] = true
	}
	return nil
}

// validateTables checks app's tables in order: each has a name, declared once.
func validateTables(app *App) error {
	seen := map[string]bool{}
	for i, t := range app.Tables {
		switch {
		case t.Name == "":
			return fmt.Errorf("playback: table %d has no name", i)
		case seen[t.Name]:
			return fmt.Errorf("playback: table %q is declared twice", t.Name)
		}
		seen[t.Name] = true
	}
	return nil
}

// Next is the next record; io.EOF after the last; a *LoadError at the first fault, after which it returns the same.
func (r *Reader) Next() (Record, error) {
	if r.err != nil {
		return Record{}, r.err
	}
	for {
		raw, err := r.readLine()
		if errors.Is(err, io.EOF) {
			return Record{}, io.EOF
		}
		r.line++
		if errors.Is(err, errReadLineTooLong) {
			r.err = r.fault("the line is longer than %d bytes", maxLine)
			return Record{}, r.err
		}
		if err != nil {
			r.err = err
			return Record{}, err
		}
		if blank(raw) {
			continue
		}
		rec, err := r.record(raw)
		if err != nil {
			r.err = err
			return Record{}, err
		}
		r.records++
		return rec, nil
	}
}

// readLine is the next line without its line ending; io.EOF when there is none.
func (r *Reader) readLine() ([]byte, error) {
	chunk, err := r.rawLine()
	if errors.Is(err, io.EOF) && len(chunk) == 0 {
		return nil, io.EOF
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	chunk = trimLineEnd(chunk)
	if len(chunk) > maxLine {
		return nil, errReadLineTooLong
	}
	return chunk, nil
}

// rawLine is the next line with its ending, read whole across buffer-full chunks, and ReadSlice's error;
// errReadLineTooLong past maxLine+2 bytes.
func (r *Reader) rawLine() ([]byte, error) {
	var long []byte
	for {
		chunk, err := r.br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long, chunk...)
			if len(long) > maxLine+2 {
				return nil, errReadLineTooLong
			}
			continue
		}
		if long != nil {
			chunk = append(long, chunk...)
		}
		return chunk, err
	}
}

// trimLineEnd strips one trailing "\n", then one trailing "\r".
func trimLineEnd(chunk []byte) []byte {
	if n := len(chunk); n > 0 && chunk[n-1] == '\n' {
		chunk = chunk[:n-1]
	}
	if n := len(chunk); n > 0 && chunk[n-1] == '\r' {
		chunk = chunk[:n-1]
	}
	return chunk
}

// blank says a line holds only JSON whitespace.
func blank(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			return false
		}
	}
	return true
}

func (r *Reader) fault(format string, args ...any) *LoadError {
	return &LoadError{Line: r.line, Msg: fmt.Sprintf(format, args...)}
}

// decodeMsg is a decode error's message without the package prefix.
func decodeMsg(err error) string {
	var de *event.DecodeError
	if errors.As(err, &de) {
		return de.Msg
	}
	return err.Error()
}
