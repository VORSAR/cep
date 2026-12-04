package parser

// firstExpected of a whitespace-only notation other than spaces alone, such as a tab or a newline, returns "", as it
// does for the empty notation: strings.Fields gives it no first item. A notation of spaces alone is returned as
// written.

import "testing"

func TestFirstExpectedOnAWhitespaceOnlyNotation(t *testing.T) {
	t.Parallel()
	for _, r := range []struct{ expect, want string }{
		{"\t", ""},
		{"\t \n", ""},
	} {
		if got := firstExpected(r.expect); got != r.want {
			t.Errorf("firstExpected(%q) = %q; want %q", r.expect, got, r.want)
		}
	}
}
