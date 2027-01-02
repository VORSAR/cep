package runtime_test

// A rule's text and an event's JSON, each in either spelling of one emoji, met at SendPayload.

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// twoCodesProgram: the emoji U+1F600 written in the rule as its two \u codes (SPEC §2.4).
const twoCodesProgram = `language cep/0.1;

stream S (k string, n int, ts timestamp)
  time ts watermark bounded 1 min;

stream O (n int, ts timestamp);

rule Emoji
  intent 'Events whose text is the one emoji.'
  from S[k == '\uD83D\uDE00']
  select n
  insert into O;
`

// payloadNumber is the n of an output of twoCodesProgram: the number of the payload that matched.
func payloadNumber(s event.Schema, e event.Event) string {
	for i, v := range e.Values {
		if s.Attr(i).Name == "n" {
			return strconv.FormatInt(v.I, 10)
		}
	}
	return ""
}

// TestARulesTwoCodesMatchBothJSONSpellingsOfTheEmoji: an event whose JSON writes the emoji as the same two codes, or as
// the raw character, matches the rule. One whose JSON holds two replacement characters, or a half alone, does not.
func TestARulesTwoCodesMatchBothJSONSpellingsOfTheEmoji(t *testing.T) {
	t.Parallel()
	p := buildProgram(t, "two-codes", twoCodesProgram)
	l := startCounting(t, p, 1, rtNow, payloadNumber)
	for n, k := range []string{`\uD83D\uDE00`, `😀`, `\uFFFD\uFFFD`, `\uD83D`, `\uDE00\uD83D`, `\ud83d\ude00`} {
		l.payload(streamIndex(t, p, "S"), fmt.Sprintf(`{"k":"%s","n":%d,"ts":%q}`, k, n, rfc3339Millis(rtT0+int64(n))))
	}
	got := l.finish()
	if outs, want := got.outs[streamIndex(t, p, "O")], []string{"0", "1", "5"}; !slices.Equal(outs, want) {
		t.Errorf("the rule matched the payloads %v; want %v", outs, want)
	}
	if st := streamStatsOf(t, got.stats, streamIndex(t, p, "S")); st.Rejected != 0 || st.Late != 0 {
		t.Errorf("the stream's counters are %+v; want none rejected and none late", st)
	}
}
