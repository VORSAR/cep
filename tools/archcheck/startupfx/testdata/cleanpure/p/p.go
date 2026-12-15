package p

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrBad is a sentinel.
var ErrBad = errors.New("bad")

var errWrapped = fmt.Errorf("wrapped %d: %w", 1, ErrBad)

var re = regexp.MustCompile(`^a+$`)

var table = build([]string{"a", "b"})

var hook = func() int { return 1 }

var points = []struct{ x, y int }{{1, 2}, {3, 4}}

var suffix = strings.HasSuffix("ab", "b")

var _ = errWrapped

func build(keys []string) map[string]int {
	m := make(map[string]int, len(keys))
	for i, k := range keys {
		m[k] = i
	}
	return m
}

var kind = kindOf(1)

func kindOf(v any) string {
	switch v := v.(type) {
	case int:
		if v > 0 {
			return "positive"
		}
	}
	return "other"
}
