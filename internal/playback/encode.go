package playback

import (
	"fmt"

	"github.com/vorsar/cep/internal/event"
)

// AppendValue appends v's canonical JSON, as event.AppendValue writes it.
func AppendValue(dst []byte, v event.Value) ([]byte, error) { return event.AppendValue(dst, v) }

// AppendEvent appends e as one log line without a newline, as event.AppendEvent writes it; the text of a refusal
// begins with "playback: ".
func AppendEvent(dst []byte, s event.Schema, e event.Event) ([]byte, error) {
	return appendEvent(dst, s, e, "")
}

// appendEvent is AppendEvent leaving out the attribute named skip ("" for none), as event.AppendRecordingEvent does.
func appendEvent(dst []byte, s event.Schema, e event.Event, skip string) ([]byte, error) {
	dst, err := event.AppendRecordingEvent(dst, s, e, skip)
	if err != nil {
		return dst, fmt.Errorf("playback: %w", err)
	}
	return dst, nil
}
