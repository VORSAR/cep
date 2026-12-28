package playback

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/vorsar/cep/internal/event"
)

// The RFC 3339 range a canonical timestamp can be written in: 0000-01-01T00:00:00.000Z to 9999-12-31T23:59:59.999Z,
// in Unix milliseconds.
const (
	minTimestamp int64 = -62167219200000
	maxTimestamp int64 = 253402300799999
)

var (
	errNonFinite = errors.New("a NaN or infinite float is not encodable")
	errTimeRange = errors.New("a timestamp outside the years 0000-9999 is not encodable in RFC 3339")
)

// AppendValue appends v's canonical JSON. Error: a NaN or ±Inf float; a timestamp outside the
// years 0000–9999; a value of no type.
func AppendValue(dst []byte, v event.Value) ([]byte, error) {
	if v.Null && v.Kind != event.TInvalid {
		return append(dst, "null"...), nil
	}
	switch v.Kind {
	case event.TString:
		return appendString(dst, v.Str), nil
	case event.TInt:
		return strconv.AppendInt(dst, v.I, 10), nil
	case event.TFloat:
		return appendFloat(dst, v.F)
	case event.TBool:
		return strconv.AppendBool(dst, v.B), nil
	case event.TTimestamp:
		return appendTimestamp(dst, v.T)
	case event.TDuration:
		return strconv.AppendInt(dst, v.D, 10), nil
	case event.TObject:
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

// appendTimestamp writes ms as appendTime does; a timestamp outside the years 0000-9999 is refused.
func appendTimestamp(dst []byte, ms int64) ([]byte, error) {
	if ms < minTimestamp || ms > maxTimestamp {
		return dst, errTimeRange
	}
	return appendTime(dst, ms), nil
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

// appendTime appends ms, in Unix milliseconds, as a quoted RFC 3339 UTC timestamp with exactly three fraction digits.
// It refuses nothing: a year outside 0000-9999 is written with its sign or its fifth digit, which RFC 3339 has no form
// for, so a caller checks the range first.
func appendTime(dst []byte, ms int64) []byte {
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

// appendString writes s as a JSON string, escaped as encoding/json does with HTML escaping off:
// `"` and `\`; \b \f \n \r \t short; every other byte below 0x20 as \u00XX; U+2028 and U+2029 escaped; DEL and every
// other rune raw; malformed UTF-8 as U+FFFD.
func appendString(dst []byte, s string) []byte {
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
			dst = appendEscape(dst, c)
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

// appendEscape writes the JSON escape of c, an ASCII byte appendString escapes: `"` and `\`; \b \f \n \r \t short;
// every other byte below 0x20 as \u00XX.
func appendEscape(dst []byte, c byte) []byte {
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
func AppendEvent(dst []byte, s event.Schema, e event.Event) ([]byte, error) {
	return appendEvent(dst, s, e, "")
}

// appendEvent is AppendEvent leaving out the attribute named skip ("" for none): a recording leaves out the
// engine-owned text_invisibles, which the engine computes and a payload never sets.
func appendEvent(dst []byte, s event.Schema, e event.Event, skip string) ([]byte, error) {
	n := s.NumAttrs()
	if len(e.Values) != n {
		return dst, fmt.Errorf("playback: stream %q: an event with %d values for %d attributes", s.Stream(), len(e.Values), n)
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
	dst, err := appendAttrs(dst, s, e, order, skip)
	if err != nil {
		return dst, err
	}
	dst = append(dst, '}')
	return appendEventTail(dst, s, e)
}

// appendAttrs writes order's attributes as "name":value members, leaving out skip; dst is returned as far as written
// on an error.
func appendAttrs(dst []byte, s event.Schema, e event.Event, order []int, skip string) ([]byte, error) {
	k := 0
	for _, i := range order {
		a := s.Attr(i)
		if skip != "" && a.Name == skip {
			continue // never read: the engine owns the slot
		}
		v := e.Values[i]
		if v.Kind != a.Type {
			return dst, fmt.Errorf("playback: stream %q: attribute %q holds a %v value; it is declared %v", s.Stream(), a.Name,
				v.Kind, a.Type)
		}
		if k > 0 {
			dst = append(dst, ',')
		}
		k++
		dst = appendString(dst, a.Name)
		dst = append(dst, ':')
		var err error
		if dst, err = AppendValue(dst, v); err != nil {
			return dst, fmt.Errorf("playback: stream %q: attribute %q: %w", s.Stream(), a.Name, err)
		}
	}
	return dst, nil
}

// appendEventTail writes ,"batch" (when set), ,"stream" and, on a `time arrival` stream, ,"ts", then the closing
// brace.
func appendEventTail(dst []byte, s event.Schema, e event.Event) ([]byte, error) {
	if e.BatchID != "" {
		dst = append(dst, `,"batch":`...)
		dst = appendString(dst, e.BatchID)
	}
	dst = append(dst, `,"stream":`...)
	dst = appendString(dst, s.Stream())
	if s.TimeAttr() == event.ArrivalTime {
		if e.Ts < minTimestamp || e.Ts > maxTimestamp {
			return dst, fmt.Errorf("playback: stream %q: ts: %w", s.Stream(), errTimeRange)
		}
		dst = append(dst, `,"ts":`...)
		dst = appendTime(dst, e.Ts)
	}
	return append(dst, '}'), nil
}
