package parser

// A character past U+FFFF, such as an emoji, written as two \u codes, its high half and its low half (SPEC §2.4): read
// as the one character in every string that takes escapes, as an event's JSON reads it, and refused at a half that
// stands without its other one.

import (
	"regexp"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// eventText is the text that an event whose JSON holds the string "<body>" carries.
func eventText(t *testing.T, body string) string {
	t.Helper()
	schema, err := event.NewSchema("S", []event.Attr{{Name: "k", Type: event.TString}}, -1)
	if err != nil {
		t.Fatal(err)
	}
	values, _, err := event.NewDecoder(schema).Decode([]byte(`{"k":"`+body+`"}`), nil)
	if err != nil {
		t.Fatalf("an event holding \"%s\": %v", body, err)
	}
	return values[0].Str
}

// TestTwoHalvesAreTheOneCharacterAnEventReads: a high half straight before a low half is one character, whatever case
// its digits are in and whatever stands around it, and an event whose JSON holds the same codes carries the same text.
// A character is 0x10000, plus 0x400 for each step of the high half above D800, plus the low half's steps above DC00;
// the rows hold the first and the last of each half. The codes next to the halves, D7FF and E000, are characters of
// their own.
func TestTwoHalvesAreTheOneCharacterAnEventReads(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, body, want string }{
		{"an emoji", `\uD83D\uDE00`, "\U0001F600"},
		{"lower-case digits", `\ud83d\ude00`, "\U0001F600"},
		{"digits in both cases", `\uD83d\udE00`, "\U0001F600"},
		{"the first high half and the first low half", `\uD800\uDC00`, "\U00010000"},
		{"the first high half and the last low half", `\uD800\uDFFF`, "\U000103FF"},
		{"the last high half and the first low half", `\uDBFF\uDC00`, "\U0010FC00"},
		{"the last high half and the last low half", `\uDBFF\uDFFF`, "\U0010FFFF"},
		{"between other characters", `a\uD83D\uDE00b`, "a\U0001F600b"},
		{"between other escapes", `\t\uD83D\uDE00\u0041`, "\t\U0001F600A"},
		{"two characters in a row", `\uD83D\uDE00\uD83D\uDE01`, "\U0001F600\U0001F601"},
		{"beside the raw character", `😀\uD83D\uDE00`, "\U0001F600\U0001F600"},
		{"the code before the halves", `\uD7FF`, "\uD7FF"},
		{"the code after the halves", `\uE000`, "\uE000"},
		{"a backslash before the letter u", `\\uD83D`, `\uD83D`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if inEvent := eventText(t, c.body); inEvent != c.want {
				t.Errorf("an event's %s is %+q; want %+q", c.body, inEvent, c.want)
			}
			for _, quote := range []string{"'", `"`} {
				got, err := ParseLiteral(quote + c.body + quote)
				if err != nil || got.Str != c.want {
					t.Errorf("%s%s%s is %+q, error %v; want %+q", quote, c.body, quote, got.Str, err, c.want)
				}
			}
		})
	}
}

// TestHalfACharacterIsRefusedWhereItStands: a half without its other one straight after it, or straight before it, is
// E-STR-002 at the half's backslash, the column counted in characters, in a param's default and in a deployment's
// override alike. An event whose JSON holds the same codes carries U+FFFD there, so no rule could match it.
func TestHalfACharacterIsRefusedWhereItStands(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, body, half string
		col              int // the half's column in the quoted string, whose opening quote is column 1
	}{
		{"a high half at the end", `ab\uD83D`, `\uD83D`, 4},
		{"a high half before a character", `\uD83Dx`, `\uD83D`, 2},
		{"a high half before a low half's text", `\uD83DuDE00`, `\uD83D`, 2},
		{"a high half before another escape", `\uD83D\n`, `\uD83D`, 2},
		{"a high half before a code that is no half", `\uD83D\u0041`, `\uD83D`, 2},
		{"a high half before another high half", `\uD83D\uD83D`, `\uD83D`, 2},
		{"a high half before a whole character", `\uD83C\uD83D\uDE00`, `\uD83C`, 2},
		{"a high half before a code cut short", `\uD83D\uDE0`, `\uD83D`, 2},
		{"a low half alone", `\uDE00`, `\uDE00`, 2},
		{"a low half after a character", `a\uDE00b`, `\uDE00`, 3},
		{"a low half after a whole character", `\uD83D\uDE00\uDE01`, `\uDE01`, 14},
		{"the two halves the wrong way round", `\uDE00\uD83D`, `\uDE00`, 2},
		{"a space between the halves", `\uD83D \uDE00`, `\uD83D`, 2},
		{"a half after a raw emoji", `😀\uD83D`, `\uD83D`, 3},
		{"a half after another escape", `\t\ud83d`, `\ud83d`, 4},
		{"the first high half", `\uD800`, `\uD800`, 2},
		{"the last high half", `\uDBFF`, `\uDBFF`, 2},
		{"the first low half", `\uDC00`, `\uDC00`, 2},
		{"the last low half", `\uDFFF`, `\uDFFF`, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			const before = "param p string = "
			quoted := "'" + c.body + "'"
			_, overrideErr := ParseLiteral(quoted)
			wantHalfRefused(t, "as an override", overrideErr, quoted, c.half, 1, c.col)
			_, defaultErr := Parse("default.cep", "language cep/0.1;\n"+before+quoted+";\n")
			wantHalfRefused(t, "as a default", defaultErr, quoted, c.half, 2, len(before)+c.col)
		})
	}
}

// wantHalfRefused checks that err is E-STR-002 at line:col, naming the string quoted and the half in it.
func wantHalfRefused(t *testing.T, route string, err error, quoted, half string, line, col int) {
	t.Helper()
	e, ok := err.(*Error)
	if !ok {
		t.Errorf("%s: error %v; want E-STR-002 at %d:%d", route, err, line, col)
		return
	}
	msg := quoted + ": " + half +
		` is half of a character: write both codes, \uD800 to \uDBFF and straight after it \uDC00 to \uDFFF`
	if e.Code != "E-STR-002" || e.Line != line || e.Col != col || e.Msg != msg || e.Fix == "" {
		t.Errorf("%s: %s at %d:%d %q, fix %q; want E-STR-002 at %d:%d %q with a fix",
			route, e.Code, e.Line, e.Col, e.Msg, e.Fix, line, col, msg)
	}
}

// stringSlots is a program with each place where a one-line string can stand, its text named in angle brackets. Each
// slot is the last on its line, so nothing after it moves with its length.
const stringSlots = `language cep/0.1;
param p string = '<param default>'
;
@sink(type = '<annotation value>'
) stream Out (k string, ts timestamp);
stream S (k string, ts timestamp) time ts watermark bounded 1 min;
rule Plain
  intent '<intent>'
  from S[k == '<comparison>'
         or k has_cs '<text operand>'
         or k has_any_cs('a', '<set item>'
           )
         or k matches_cs '<pattern>'
         or coalesce(k, '<function argument>'
           ) == 'a'
         or ts > timestamp '<timestamp>'
        ]
  todo '<todo>'
  expect given S [ {k: '<given field>'
                   } ]
         then Out [ {k: '<then field>'
                    } ]
  select '<select item>'
         as k
  insert into Out;
rule Hourly
  intent 'a'
  partition by k of S ttl 1 hour
  from S window cron('<cron expression>'
                     , '<cron time zone>'
                    )
  emit on close
  late events drop
  select k
  insert into Out;
`

var stringSlot = regexp.MustCompile(`<([a-z ]+)>`)

// fillSlots is stringSlots with text in the slot named, and in every other slot a text it takes.
func fillSlots(name, text string) string {
	return stringSlot.ReplaceAllStringFunc(stringSlots, func(slot string) string {
		switch slot {
		case "<" + name + ">":
			return text
		case "<timestamp>":
			return "2026-01-01T00:00:00Z"
		default:
			return "a"
		}
	})
}

// TestEveryStringTakesTwoHalvesAndRefusesOne: in each place where a string can stand, the emoji written as two codes
// gives the model that the raw emoji gives, and a half alone is refused at its own line and column. A timestamp's
// text holds no emoji, so only its half is tried.
func TestEveryStringTakesTwoHalvesAndRefusesOne(t *testing.T) {
	t.Parallel()
	slots := stringSlot.FindAllStringSubmatch(stringSlots, -1)
	if len(slots) != 15 {
		t.Fatalf("test setup: %d string slots; want 15", len(slots))
	}
	for _, slot := range slots {
		name := slot[1]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if name != "timestamp" {
				raw := canonicalModel(t, fillSlots(name, "😀"))
				if !strings.Contains(raw, "😀") {
					t.Fatalf("test setup: the model of the raw emoji does not hold it:\n%s", raw)
				}
				if got := canonicalModel(t, fillSlots(name, `\uD83D\uDE00`)); got != raw {
					t.Errorf("the model of the two codes:\n%s\nwant the raw emoji's:\n%s", got, raw)
				}
			}
			before, _, _ := strings.Cut(stringSlots, "<"+name+">")
			line := strings.Count(before, "\n") + 1
			col := len(before) - strings.LastIndex(before, "\n")
			_, err := Parse("half.cep", fillSlots(name, `\uD83D`))
			wantHalfRefused(t, "a half", err, `'\uD83D'`, `\uD83D`, line, col)
		})
	}
}

// canonicalModel is the canonical encoding of src's model, which holds no source position.
func canonicalModel(t *testing.T, src string) string {
	t.Helper()
	res, err := Parse("slots.cep", src)
	if err != nil {
		t.Fatalf("%v; want it accepted", err)
	}
	data, err := res.App.MarshalCanonical()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
