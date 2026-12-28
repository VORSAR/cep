package event_test

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/vorsar/cep/internal/event"
)

// TestAppendTimeWritesWhatThePackageTimeFormats: the timestamp writer against its oracle, the standard library's
// AppendFormat in UTC with three fraction digits. The days are every day of one 400-year cycle (the calendar repeats
// after it), each at another time of day, and the turn of each year and of each February in the years 0000 to 9999, to
// the millisecond. The writer refuses nothing, so instants outside those years, the int64 extremes included, are held
// to the oracle too.
func TestAppendTimeWritesWhatThePackageTimeFormats(t *testing.T) {
	t.Parallel()
	var buf, want []byte
	check := func(ms int64) {
		t.Helper()
		want = time.UnixMilli(ms).UTC().AppendFormat(want[:0], `"2006-01-02T15:04:05.000Z"`)
		if buf = event.AppendTime(buf[:0], ms); string(buf) != string(want) {
			t.Fatalf("AppendTime(%d) = %s; want %s", ms, buf, want)
		}
	}
	const msPerDay = 24 * 60 * 60 * 1000
	for day := range int64(400*365 + 97) {
		check(day*msPerDay + day*7_654_321%msPerDay)
	}
	for year := range 10000 {
		for _, month := range []time.Month{time.January, time.March} {
			first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
			check(first - 1)
			check(first)
		}
	}
	for _, ms := range []int64{math.MinInt64, math.MinInt64 + 1, math.MaxInt64 - 1, math.MaxInt64} {
		check(ms)
	}
	rng := rand.New(rand.NewPCG(3339, 1))
	for range 20000 {
		check(int64(rng.Uint64()) >> rng.IntN(40))
	}
}
