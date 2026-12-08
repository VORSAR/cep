package event_test

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

func (g *payloadGen) pick(xs []string) string { return xs[g.r.IntN(len(xs))] }
func (g *payloadGen) chance(p float64) bool   { return g.r.Float64() < p }

// value is a valid JSON value for type t: from validFor, or random.
func (g *payloadGen) value(t event.Type) string {
	if g.chance(0.6) {
		return g.pick(validFor[t])
	}
	switch t {
	case event.TString:
		var sb strings.Builder
		sb.WriteByte('"')
		for range g.r.IntN(8) {
			sb.WriteString(g.pick(stringPieces))
		}
		sb.WriteByte('"')
		return sb.String()
	case event.TInt, event.TDuration:
		if g.chance(0.5) {
			return strconv.FormatInt(int64(g.r.Uint64()), 10)
		}
		return strconv.FormatInt(g.r.Int64N(2000000)-1000000, 10)
	case event.TFloat:
		for {
			f := math.Float64frombits(g.r.Uint64())
			if g.chance(0.5) {
				f = g.r.NormFloat64() * 1e6
			}
			if !math.IsNaN(f) && !math.IsInf(f, 0) {
				return strconv.FormatFloat(f, g.pick([]string{"g", "e", "f"})[0], -1, 64)
			}
		}
	case event.TBool:
		return g.pick(validFor[t])
	case event.TTimestamp:
		// Any instant in years 0001-9999, any whole-minute offset within +-23:59, 0-9 fraction digits.
		lo, hi := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC).Unix()
		tm := time.Unix(lo+g.r.Int64N(hi-lo), g.r.Int64N(1e9))
		zone := time.FixedZone("", (g.r.IntN(2*1439+1)-1439)*60)
		layout := g.pick([]string{time.RFC3339, time.RFC3339Nano, "2006-01-02T15:04:05.000Z07:00", "2006-01-02T15:04:05.000000Z07:00",
			"2006-01-02T15:04:05.000000000Z07:00"})
		s := tm.In(zone).Format(layout)
		// The strict reader's own forms: lowercase t and z, and a leap second in any minute.
		if g.chance(0.15) {
			s = s[:10] + "t" + s[11:]
		}
		if strings.HasSuffix(s, "Z") && g.chance(0.3) {
			s = s[:len(s)-1] + "z"
		}
		if g.chance(0.05) {
			s = s[:17] + "60" + s[19:]
		}
		return `"` + s + `"`
	case event.TObject:
		return g.pick(append(slices.Clone(validFor[t]), nestedValues[:4]...))
	}
	panic(fmt.Sprintf("gen: no values for %v", t)) //nolint:forbidigo // PERMANENT reason="a test fixture's own invariant: a wrong fixture, never the code under test" ref=docs/sprints/decisions.md#owner-decisions-2026-11-14--s11c-5s-plan-check sprint=S1.1c-5
}

func (g *payloadGen) anyValue() string {
	switch g.r.IntN(4) {
	case 0:
		return g.pick(nestedValues[:4])
	case 1:
		return "null"
	default:
		return g.value(event.Type(1 + g.r.IntN(7)))
	}
}

// base is a valid payload's members, in a random order. An optional attribute is sometimes absent or null; the
// time attribute and the required ones are always present and valid; a declared text_invisibles is left out.
func (g *payloadGen) base() []member {
	var es []member
	for i := range g.s.NumAttrs() {
		a := g.s.Attr(i)
		if a.Name == event.InvisiblesAttr {
			continue
		}
		if a.Optional && i != g.s.TimeAttr() {
			switch {
			case g.chance(0.15):
				continue
			case g.chance(0.12):
				es = append(es, member{a.Name, "null"})
				continue
			}
		}
		es = append(es, member{a.Name, g.value(a.Type)})
	}
	g.r.Shuffle(len(es), func(i, j int) { es[i], es[j] = es[j], es[i] })
	return es
}

// attr picks a declared attribute (not text_invisibles) for which keep holds, or returns false.
func (g *payloadGen) attr(keep func(event.Attr) bool) (event.Attr, bool) {
	var cands []event.Attr
	for i := range g.s.NumAttrs() {
		if a := g.s.Attr(i); a.Name != event.InvisiblesAttr && keep(a) {
			cands = append(cands, a)
		}
	}
	if len(cands) == 0 {
		return event.Attr{}, false
	}
	return cands[g.r.IntN(len(cands))], true
}

func anyAttr(event.Attr) bool { return true }

func ofType(ts ...event.Type) func(event.Attr) bool {
	return func(a event.Attr) bool { return slices.Contains(ts, a.Type) }
}

// set gives attribute name the value val: its existing member is replaced, or one is inserted at random.
func (g *payloadGen) set(es []member, name, val string) []member {
	for i := range es {
		if es[i].key == name {
			es[i].val = val
			return es
		}
	}
	return g.insert(es, member{name, val})
}

func (g *payloadGen) insert(es []member, e member) []member {
	return slices.Insert(es, g.r.IntN(len(es)+1), e)
}

func without(es []member, name string) []member {
	return slices.DeleteFunc(es, func(e member) bool { return e.key == name })
}

// twice puts first, then later, under name, at random positions in that order.
func (g *payloadGen) twice(es []member, name, first, later string) []member {
	es = without(es, name)
	p := g.r.IntN(len(es) + 1)
	es = slices.Insert(es, p, member{name, first})
	q := p + 1 + g.r.IntN(len(es)-p)
	return slices.Insert(es, q, member{name, later})
}

func (g *payloadGen) render(es []member) []byte {
	var sb strings.Builder
	sb.WriteString(g.pick(validWS))
	sb.WriteByte('{')
	for i, e := range es {
		if i > 0 {
			sb.WriteString(g.pick(validWS))
			sb.WriteByte(',')
		}
		sb.WriteString(g.pick(validWS))
		sb.WriteString(`"` + e.key + `"`)
		sb.WriteString(g.pick(validWS))
		sb.WriteByte(':')
		sb.WriteString(g.pick(validWS))
		sb.WriteString(e.val)
	}
	sb.WriteString(g.pick(validWS))
	sb.WriteByte('}')
	sb.WriteString(g.pick(validWS))
	return []byte(sb.String())
}

// escapeKey writes one character of an ASCII key as a \u escape, in either hex case.
func (g *payloadGen) escapeKey(k string) string {
	if k == "" {
		return k
	}
	i := g.r.IntN(len(k))
	format := g.pick([]string{`\u%04x`, `\u%04X`})
	return k[:i] + fmt.Sprintf(format, k[i]) + k[i+1:]
}

// payload builds one payload and names its mutation class.
func (g *payloadGen) payload() (string, []byte) {
	es := g.base()
	class := g.pick(mutationClasses)
	switch class {
	case "typeswap":
		if a, ok := g.attr(anyAttr); ok {
			es = g.set(es, a.Name, g.pick(invalidFor[a.Type]))
		}
	case "null":
		if a, ok := g.attr(anyAttr); ok {
			es = g.set(es, a.Name, "null")
		}
	case "absent":
		if a, ok := g.attr(anyAttr); ok {
			es = without(es, a.Name)
		}
	case "repeat-valid-then-invalid":
		if a, ok := g.attr(anyAttr); ok {
			es = g.twice(es, a.Name, g.value(a.Type), g.pick(append(slices.Clone(invalidFor[a.Type]), "null")))
		}
	case "repeat-invalid-then-valid":
		if a, ok := g.attr(anyAttr); ok {
			es = g.twice(es, a.Name, g.pick(append(slices.Clone(invalidFor[a.Type]), "null", nestedValues[0])), g.value(a.Type))
		}
	case "repeat-valid-valid":
		if a, ok := g.attr(anyAttr); ok {
			es = g.twice(es, a.Name, g.value(a.Type), g.value(a.Type))
		}
	case "repeat-syntax":
		if a, ok := g.attr(anyAttr); ok {
			es = g.twice(es, a.Name, g.pick(syntaxBad), g.value(a.Type))
		}
	case "unknown":
		for range 1 + g.r.IntN(3) {
			es = g.insert(es, member{g.pick(unknownKeys), g.anyValue()})
		}
	case "invisibles":
		for range 1 + g.r.IntN(2) {
			es = g.insert(es, member{g.pick(invisiblesKeys), g.anyValue()})
		}
	case "escapes":
		if a, ok := g.attr(ofType(event.TString)); ok && g.chance(0.8) {
			es = g.set(es, a.Name, g.pick(escapedStrings))
		} else {
			es = g.insert(es, member{g.pick(unknownKeys), g.pick(escapedStrings)})
		}
	case "utf8":
		bad := g.pick(badUTF8)
		switch a, ok := g.attr(ofType(event.TString, event.TTimestamp, event.TObject)); {
		case ok && a.Type == event.TString:
			es = g.set(es, a.Name, `"a`+bad+`b"`)
		case ok && a.Type == event.TTimestamp:
			es = g.set(es, a.Name, `"2026-11-04T10:00:00`+bad+`Z"`)
		case ok && a.Type == event.TObject:
			es = g.set(es, a.Name, `{"k`+bad+`":"`+bad+`"}`)
		default:
			es = g.insert(es, member{"k" + bad, `"` + bad + `"`})
		}
	case "control":
		c := g.r.IntN(32)
		val := fmt.Sprintf(`"a\u%04x"`, c)
		if g.chance(0.5) {
			val = "\"a" + string(rune(c)) + "\""
		}
		if a, ok := g.attr(ofType(event.TString)); ok {
			es = g.set(es, a.Name, val)
		} else {
			es = g.insert(es, member{"x", val})
		}
	case "int-extreme":
		if a, ok := g.attr(ofType(event.TInt, event.TDuration)); ok {
			es = g.set(es, a.Name, g.pick(intExtremes))
		}
	case "float-extreme":
		if a, ok := g.attr(ofType(event.TFloat)); ok {
			es = g.set(es, a.Name, g.pick(floatExtremes))
		}
	case "rfc3339":
		if a, ok := g.attr(ofType(event.TTimestamp)); ok {
			es = g.set(es, a.Name, g.pick(tsForms))
		}
	case "nesting":
		// The top-level object is one level: a value nested 9999 deep is the deepest encoding/json accepts.
		n := 9998 + g.r.IntN(4)
		v := deep(n)
		if g.chance(0.4) {
			v = deepObj(n)
		}
		if a, ok := g.attr(ofType(event.TObject)); ok && g.chance(0.6) {
			es = g.set(es, a.Name, v)
		} else {
			es = g.insert(es, member{"deep", v})
		}
	case "key-escape":
		if a, ok := g.attr(anyAttr); ok {
			for i := range es {
				if es[i].key == a.Name {
					es[i].key = g.escapeKey(a.Name)
				}
			}
		}
	case "key-case":
		if a, ok := g.attr(anyAttr); ok {
			for i := range es {
				if es[i].key == a.Name {
					es[i].key = strings.ToUpper(a.Name[:1]) + a.Name[1:]
				}
			}
		}
	case "syntax-value":
		if a, ok := g.attr(anyAttr); ok {
			es = g.set(es, a.Name, g.pick(syntaxBad))
		}
	}
	b := g.render(es)
	switch class {
	case "trailing":
		b = append(b, g.pick(trailingBytes)...)
	case "leading":
		b = append([]byte(g.pick(leadingBytes)), b...)
	case "toplevel":
		b = []byte(g.pick(topLevelDocuments))
	case "truncate":
		b = b[:g.r.IntN(len(b))]
	case "byte-flip":
		b[g.r.IntN(len(b))] = flipBytes[g.r.IntN(len(flipBytes))]
	case "byte-delete":
		i := g.r.IntN(len(b))
		b = append(b[:i], b[i+1:]...)
	case "byte-insert":
		b = slices.Insert(b, g.r.IntN(len(b)+1), flipBytes[g.r.IntN(len(flipBytes))])
	}
	return class, b
}

// TestTheGeneratorsEscapedSpellingsHoldTheirEscapes: no list repeats a value (a lost backslash leaves a twin), every
// escapedStrings entry holds a backslash, and the escaped spellings of é中, 😀 and text_invisibles are written as
// backslash-u text.
func TestTheGeneratorsEscapedSpellingsHoldTheirEscapes(t *testing.T) {
	t.Parallel()
	lists := map[string][]string{"invisiblesKeys": invisiblesKeys, "validFor[TString]": validFor[event.TString],
		"escapedStrings": escapedStrings, "stringPieces": stringPieces}
	for name, list := range lists {
		seen := map[string]bool{}
		for _, s := range list {
			if seen[s] {
				t.Errorf("%s holds %q twice", name, s)
			}
			seen[s] = true
		}
	}
	for _, s := range escapedStrings {
		if !strings.Contains(s, `\`) {
			t.Errorf("escapedStrings holds %q, which has no escape", s)
		}
	}
	for _, s := range []string{`"\u00e9\u4e2d"`, `"\ud83d\ude00"`} {
		if !slices.Contains(validFor[event.TString], s) {
			t.Errorf("validFor[TString] lacks %s", s)
		}
	}
	for _, s := range []string{`\u00e9`, `\ud83d\ude00`} {
		if !slices.Contains(stringPieces, s) {
			t.Errorf("stringPieces lacks %s", s)
		}
	}
	for _, k := range invisiblesKeys[1:] {
		if !strings.Contains(k, `\u`) {
			t.Errorf("invisiblesKeys holds %q; want an escaped spelling of %s", k, event.InvisiblesAttr)
		}
	}
}
