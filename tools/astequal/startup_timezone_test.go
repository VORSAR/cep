package main

import "testing"

// Run with go test and TZ=UTC, the Format case passes before the move and, moved, TestA (which sets TZ to Asia/Tokyo
// and formats the hour of the epoch) reads "09" where it read "00": the builder had loaded the process time zone
// first.
func TestMoveLeavingABuilderThatLoadsTheProcessTimeZoneBehindIsRefused(t *testing.T) {
	t.Parallel()
	var cases []startupCase
	for _, c := range []struct{ body, effect string }{
		{"var builder = time.UnixMilli(0).Format(\"15\")\n",
			"calls (time.Time).Format on a time not known to be in UTC (it loads the process time zone)"},
		{"var builder = time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)\n",
			"calls time.Date with a location other than time.UTC (it loads the process time zone)"},
	} {
		cases = append(cases, builderCase(c.body, "import \"time\"\n", c.body, builderEffect(c.effect)))
	}
	wantStartupRefused(t, cases...)
}

func TestMoveLeavingABuilderOfUTCTimesBehindIsEqual(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"var builder = time.UnixMilli(0).UTC().Format(\"15\")\n",
		"var builder = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)\n",
		"var builder = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Format(\"15\")\n",
	} {
		wantNoHarnessLine(t, "import \"time\"\n", body)
	}
}
