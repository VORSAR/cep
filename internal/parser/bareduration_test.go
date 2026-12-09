package parser

// bareDurationIndex's net: the first number standing alone in a duration slot — after bounded,
// after idle after, inside delay( — from the given index to the statement's end, or -1.

import (
	"errors"
	"testing"
)

func TestBareDurationIndexFindsTheFirstUnitlessNumber(t *testing.T) {
	t.Parallel()
	for _, r := range []struct {
		name, src string
		at, want  int
	}{
		{"a number last, after bounded", "watermark bounded 5", 0, 2},
		{"a number at index 0", "5", 0, -1},
		{"a number at index 1", "bounded 5 ;", 0, 1},
		{"bounded 1", "time ts watermark bounded 1;", 0, 4},
		{"idle after 5", "idle after 5;", 0, 2},
		{"delay(5)", "window delay(5) emit", 0, 3},
		{"after 5 without idle", "match after 5;", 0, -1},
		{"idle, then another word before 5", "idle before 5;", 0, -1},
		{"( 5 without delay", "cron ( 5 )", 0, -1},
		{"delay, then another word before 5", "delay x 5;", 0, -1},
		{"5 min", "bounded 5 min;", 0, -1},
		{"a name after bounded", "bounded x;", 0, -1},
		{"a ; ends the scan", "within 5; bounded 1", 0, -1},
		{"the first of two", "bounded 1 bounded 2", 0, 1},
		{"the scan starts at at", "bounded 1 bounded 2", 2, 3},
		{"none", "select a from S", 0, -1},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			toks, _, err := lexAll("t.cep", r.src)
			if err != nil {
				t.Fatalf("lexAll(%q): %v", r.src, err)
			}
			if got := bareDurationIndex(toks, r.at); got != r.want {
				t.Errorf("bareDurationIndex(%q, %d) = %d; want %d", r.src, r.at, got, r.want)
			}
		})
	}
}

// TestParseNamesTheFirstMistakeBeforeALaterBareDuration: the bare-number check (bareDurationIndex) applies only where
// participle backed out of the number's clause, so a later bare number never replaces the error participle stopped
// at. A stream with a missing comma is E-SYN-001 at the attribute after it, with or without a bare `bounded 1` or
// `idle after 5` later in the statement.
func TestParseNamesTheFirstMistakeBeforeALaterBareDuration(t *testing.T) {
	t.Parallel()
	const head = "language cep/0.1;\n"
	_, ctrl := Parse("p.cep", head+"stream S (a string ts timestamp) time ts watermark bounded 1 min;\n")
	var want *Error
	if !errors.As(ctrl, &want) {
		t.Fatalf("control: a missing comma should be a parse error, got %v", ctrl)
	}
	for _, src := range []string{
		"stream S (a string ts timestamp) time ts watermark bounded 1;\n",
		"stream S (a string ts timestamp) time ts watermark bounded 1 min idle after 5;\n",
	} {
		_, err := Parse("p.cep", head+src)
		var got *Error
		if !errors.As(err, &got) {
			t.Fatalf("%q: want a parse error, got %v", src, err)
		}
		if got.Line != want.Line || got.Col != want.Col {
			t.Errorf("BK-S4: %q reports %s at %d:%d (%s); the first mistake, the missing comma, is %s at %d:%d (%s)",
				src, got.Code, got.Line, got.Col, got.Msg, want.Code, want.Line, want.Col, want.Msg)
		}
	}
}
