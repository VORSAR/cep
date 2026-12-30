package event

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"
)

// ErrTimeRange is the refusal of a timestamp outside TimestampInRange.
var ErrTimeRange = errors.New("a timestamp outside the years 0000-9999 is not encodable in RFC 3339")

var errNonFinite = errors.New("a NaN or infinite float is not encodable")

// AppendValue appends v's canonical JSON. Error: a NaN or ±Inf float; a timestamp outside the
// years 0000–9999; a value of no type.
func AppendValue(dst []byte, v Value) ([]byte, error) {
	if v.Null && v.Kind != TInvalid {
		return append(dst, "null"...), nil
	}
	switch v.Kind {
	case TString:
		return AppendString(dst, v.Str), nil
	case TInt:
		return strconv.AppendInt(dst, v.I, 10), nil
	case TFloat:
		return appendFloat(dst, v.F)
	case TBool:
		return strconv.AppendBool(dst, v.B), nil
	case TTimestamp:
		return appendTimestamp(dst, v.T)
	case TDuration:
		return strconv.AppendInt(dst, v.D, 10), nil
	case TObject:
		return appendObject(dst, v.Obj)
	}
	return dst, fmt.Errorf("a value of type %v is not encodable", v.Kind)
}

// appendFloat writes f in strconv's shortest 'g' form; a NaN or ±Inf is refused.
func appendFloat(dst []byte, f float64) ([]byte, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return dst, errNonFinite
	}
	return strconv.AppendFloat(dst, f, 'g', -1, 64), nil
}

// appendTimestamp writes ms as AppendTime does; a timestamp outside the years 0000-9999 is refused.
func appendTimestamp(dst []byte, ms int64) ([]byte, error) {
	if !TimestampInRange(ms) {
		return dst, ErrTimeRange
	}
	return AppendTime(dst, ms), nil
}

// appendObject writes obj's JSON text; an object value that is not its text is refused.
func appendObject(dst []byte, obj any) ([]byte, error) {
	if text, ok := obj.(string); ok {
		return append(dst, text...), nil
	}
	return dst, objectError(obj)
}

// objectError is the refusal of an object value that is not its JSON text; out of line, so appendObject inlines.
func objectError(obj any) error {
	return fmt.Errorf("an object value is not its JSON text (%T)", obj)
}

// AppendTime appends ms, in Unix milliseconds, as a quoted RFC 3339 UTC timestamp with exactly three fraction digits.
// It refuses nothing: a year outside 0000-9999 is written with its sign or its fifth digit, which RFC 3339 has no form
// for, so a caller checks the range first.
func AppendTime(dst []byte, ms int64) []byte {
	days, rest := ms/msPerDay, ms%msPerDay
	if rest < 0 { // before 1970 the division rounds up: the day is the one before
		days--
		rest += msPerDay
	}
	year, month, day := civilFromDays(days)
	dst = appendYear(append(dst, '"'), year)
	dst = appendTwoDigits(append(dst, '-'), month)
	dst = appendTwoDigits(append(dst, '-'), day)
	dst = appendTwoDigits(append(dst, 'T'), rest/(60*60*1000))
	dst = appendTwoDigits(append(dst, ':'), rest/(60*1000)%60)
	dst = appendTwoDigits(append(dst, ':'), rest/1000%60)
	dst = append(dst, '.', byte('0'+rest/100%10))
	dst = appendTwoDigits(dst, rest%100)
	return append(dst, 'Z', '"')
}

const msPerDay = 24 * 60 * 60 * 1000

// appendYear appends year in at least four digits, a negative year's sign before them.
func appendYear(dst []byte, year int64) []byte {
	if year < 0 {
		dst = append(dst, '-')
		year = -year
	}
	for unit := int64(1000); unit > 1 && year < unit; unit /= 10 {
		dst = append(dst, '0')
	}
	return strconv.AppendInt(dst, year, 10)
}

// appendTwoDigits appends n, from 0 to 99, in two digits.
func appendTwoDigits(dst []byte, n int64) []byte {
	return append(dst, byte('0'+n/10), byte('0'+n%10))
}

// civilFromDays is the proleptic Gregorian date that is days days after 1970-01-01 (H. Hinnant's algorithm). It counts
// years from March, so a leap day is its year's last, in eras of 400 years, which all have the same 146097 days.
func civilFromDays(days int64) (year, month, day int64) {
	days += 719468 // from 0000-03-01
	era := days / 146097
	if days%146097 < 0 {
		era--
	}
	doe := days - era*146097                                 // the day of the era, 0 to 146096
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365   // the year of the era, 0 to 399
	doy := doe - (365*yoe + yoe/4 - yoe/100)                 // the day of the year from March 1, 0 to 365
	mp := (5*doy + 2) / 153                                  // the month, March = 0
	year, month, day = era*400+yoe, mp+3, doy-(153*mp+2)/5+1 // the month from January, 3 to 14
	if month > 12 {
		year++
		month -= 12
	}
	return year, month, day
}

const hexDigits = "0123456789abcdef"

// AppendString appends s as a JSON string, escaped as encoding/json does with HTML escaping off:
// `"` and `\`; \b \f \n \r \t short; every other byte below 0x20 as \u00XX; U+2028 and U+2029 escaped; DEL and every
// other rune raw; malformed UTF-8 as U+FFFD.
func AppendString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if c >= 0x20 && c != '"' && c != '\\' {
				i++
				continue
			}
			dst = append(dst, s[start:i]...)
			dst = appendStringEscape(dst, c)
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			dst = append(dst, s[start:i]...)
			dst = append(dst, "�"...)
		case r == ' ' || r == ' ':
			dst = append(dst, s[start:i]...)
			dst = append(dst, '\\', 'u', '2', '0', '2', hexDigits[r&0xf])
		default:
			i += size
			continue
		}
		i += size
		start = i
	}
	dst = append(dst, s[start:]...)
	return append(dst, '"')
}

// appendStringEscape writes the JSON escape of c, an ASCII byte AppendString escapes: `"` and `\`; \b \f \n \r \t
// short; every other byte below 0x20 as \u00XX.
func appendStringEscape(dst []byte, c byte) []byte {
	switch c {
	case '"', '\\':
		dst = append(dst, '\\', c)
	case '\b':
		dst = append(dst, '\\', 'b')
	case '\f':
		dst = append(dst, '\\', 'f')
	case '\n':
		dst = append(dst, '\\', 'n')
	case '\r':
		dst = append(dst, '\\', 'r')
	case '\t':
		dst = append(dst, '\\', 't')
	default:
		dst = append(dst, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xf])
	}
	return dst
}

// AppendEvent appends e as one log line without a newline: {"attrs":{…},"batch":"…","stream":"…","ts":"…"}; batch
// only when set, ts only when s has no time attribute. Keys are sorted bytewise; every declared
// attribute appears, a null as null. It allocates nothing into a buffer with room, for up to 64 attributes.
func AppendEvent(dst []byte, s Schema, e Event) ([]byte, error) {
	return AppendRecordingEvent(dst, s, e, "")
}

// AppendRecordingEvent is AppendEvent leaving out the attribute named skip ("" for none): a recording leaves out the
// engine-owned text_invisibles, which the engine computes and a payload never sets.
func AppendRecordingEvent(dst []byte, s Schema, e Event, skip string) ([]byte, error) {
	return appendEventForm(dst, s, e, eventForm{skip: skip})
}

// AppendCapture appends e as an alert's evidence holds the event that the pattern step named step took: AppendEvent's
// form with "step" between the optional batch and the stream, which keeps the names sorted. It leaves out no declared
// attribute, a declared text_invisibles included: evidence shows the event as its rule saw it.
func AppendCapture(dst []byte, s Schema, e Event, step string) ([]byte, error) {
	return appendEventForm(dst, s, e, eventForm{isCapture: true, step: step})
}

// eventForm is where the writers of the canonical event form differ.
type eventForm struct {
	skip      string // the attribute left out, "" for none
	isCapture bool   // "step" is written, whatever its name
	step      string // the name of the step that took the event
}

// appendEventForm is the one implementation of the canonical event form.
func appendEventForm(dst []byte, s Schema, e Event, form eventForm) ([]byte, error) {
	n := s.NumAttrs()
	if len(e.Values) != n {
		return dst, fmt.Errorf("stream %q: an event with %d values for %d attributes", s.Stream(), len(e.Values), n)
	}
	var stack [64]int
	order := stack[:0]
	if n > len(stack) {
		order = make([]int, 0, n)
	}
	for i := range n { // insertion sort by name: attribute lists are short
		order = append(order, i)
		for j := len(order) - 1; j > 0 && s.Attr(order[j]).Name < s.Attr(order[j-1]).Name; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	dst = append(dst, `{"attrs":{`...)
	dst, err := appendAttrs(dst, s, e, order, form.skip)
	if err != nil {
		return dst, err
	}
	dst = append(dst, '}')
	return appendEventTail(dst, s, e, form)
}

// appendAttrs writes order's attributes as "name":value members, leaving out skip; dst is returned as far as written
// on an error.
func appendAttrs(dst []byte, s Schema, e Event, order []int, skip string) ([]byte, error) {
	k := 0
	for _, i := range order {
		a := s.Attr(i)
		if skip != "" && a.Name == skip {
			continue // never read: the engine owns the slot
		}
		v := e.Values[i]
		if v.Kind != a.Type {
			return dst, fmt.Errorf("stream %q: attribute %q holds a %v value; it is declared %v", s.Stream(), a.Name,
				v.Kind, a.Type)
		}
		if k > 0 {
			dst = append(dst, ',')
		}
		k++
		dst = AppendString(dst, a.Name)
		dst = append(dst, ':')
		var err error
		if dst, err = AppendValue(dst, v); err != nil {
			return dst, fmt.Errorf("stream %q: attribute %q: %w", s.Stream(), a.Name, err)
		}
	}
	return dst, nil
}

// appendEventTail writes ,"batch" (when set), ,"step" (for a capture), ,"stream" and, on a `time arrival` stream,
// ,"ts", then the closing brace.
func appendEventTail(dst []byte, s Schema, e Event, form eventForm) ([]byte, error) {
	if e.BatchID != "" {
		dst = append(dst, `,"batch":`...)
		dst = AppendString(dst, e.BatchID)
	}
	if form.isCapture {
		dst = append(dst, `,"step":`...)
		dst = AppendString(dst, form.step)
	}
	dst = append(dst, `,"stream":`...)
	dst = AppendString(dst, s.Stream())
	if s.TimeAttr() == ArrivalTime {
		if !TimestampInRange(e.Ts) {
			return dst, fmt.Errorf("stream %q: ts: %w", s.Stream(), ErrTimeRange)
		}
		dst = append(dst, `,"ts":`...)
		dst = AppendTime(dst, e.Ts)
	}
	return append(dst, '}'), nil
}
