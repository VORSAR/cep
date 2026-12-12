package main

import "testing"

// Run with go test and TZ=UTC, the Format case passes before the move and, moved, TestA (which sets TZ to Asia/Tokyo
// and formats the hour of the epoch) reads "09" where it read "00": the builder had loaded the process time zone
// first.
func TestMoveLeavingABuilderThatLoadsTheProcessTimeZoneBehindDiffers(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ body, effect string }{
		{"var builder = time.UnixMilli(0).Format(\"15\")\n",
			"loads the process time zone through (time.Time).Format"},
		{"var builder = time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)\n",
			"loads the process time zone through time.Date"},
	} {
		wantBuilderEffect(t, "import \"time\"\n", c.body, c.effect)
	}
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
