package cep

import (
	"testing"
	"time"
)

// TestTickEveryDefaultsToOneSecondAndNegativeIsNone: without ticks a live stream that falls quiet never moves the clock
// of the rules that read it, so an unset TickEvery ticks, and only a negative one turns ticks off.
func TestTickEveryDefaultsToOneSecondAndNegativeIsNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		set, want time.Duration
	}{
		{"unset", 0, time.Second},
		{"set", 5 * time.Minute, 5 * time.Minute},
		{"negative", -1, 0},
		{"the most negative", -1 << 63, 0},
	} {
		if got := (Config{TickEvery: c.set}).engine().TickEvery; got != c.want {
			t.Errorf("%s: the engine ticks every %v, want %v (0: never)", c.name, got, c.want)
		}
	}
}
