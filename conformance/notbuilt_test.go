package conformance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"testing"
)

// TestParseNotBuiltRefusesMalformedListsAndReadsTheRealFile pins the loader of conformance/notbuilt.json (a law
// path): each fault gives its exact error text, an unknown key is the decoder's own error, and the real file parses
// with its seven entries. The expected texts were written before the loader existed.
func TestParseNotBuiltRefusesMalformedListsAndReadsTheRealFile(t *testing.T) {
	t.Parallel()
	bad := []struct {
		name string
		data string
		want string
	}{
		{
			name: "a part, not a row",
			data: `{"schema": 1, "note": "n", "entries": [{"file": "x.cep", "construct": "c", "sprint": "S1.1c-2"}]}`,
			want: `entries[0]: "S1.1c-2" names a part, not a row`,
		},
		{
			name: "a duplicate file",
			data: `{"schema": 1, "note": "n", "entries": [` +
				`{"file": "x.cep", "construct": "c", "sprint": "S4.1"}, ` +
				`{"file": "x.cep", "construct": "d", "sprint": "S7"}]}`,
			want: `entries[1]: duplicate file "x.cep"`,
		},
		{
			name: "schema 2",
			data: `{"schema": 2, "note": "n", "entries": []}`,
			want: `schema 2, want 1`,
		},
		{
			name: "an unknown key",
			data: `{"schema": 1, "note": "n", "comment": "c", "entries": []}`,
			want: `json: unknown field "comment"`,
		},
		{
			name: "a missing note",
			data: `{"schema": 1, "entries": []}`,
			want: `missing key "note"`,
		},
		{
			name: "missing entries",
			data: `{"schema": 1, "note": "n"}`,
			want: `missing key "entries"`,
		},
		{
			name: "an empty construct",
			data: `{"schema": 1, "note": "n", "entries": [{"file": "x.cep", "construct": "", "sprint": "S4.1"}]}`,
			want: `entries[0]: file, construct and sprint must be non-empty`,
		},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseNotBuilt([]byte(tc.data))
			if err == nil {
				t.Fatalf("parseNotBuilt: got %v and no error, want %q", got, tc.want)
			}
			if err.Error() != tc.want {
				t.Fatalf("parseNotBuilt: error %q, want %q", err.Error(), tc.want)
			}
		})
	}
	t.Run("the real file", func(t *testing.T) {
		t.Parallel()
		got := loadNotBuilt(t)
		if len(got) != 7 {
			t.Fatalf("%s: %d entries, want 7: %v", notBuiltPath, len(got), got)
		}
		for file, e := range got {
			if e.File != file {
				t.Errorf("%s: keyed %q, entry says %q", notBuiltPath, file, e.File)
			}
		}
	})
}

// TestSprintRowAcceptsRowsAndRefusesParts pins sprintRow to the sprint-row grammar (S, a number, an optional
// .number, an optional lower-case letter), keeping the row forms: a part (-<n>) is never a row.
func TestSprintRowAcceptsRowsAndRefusesParts(t *testing.T) {
	t.Parallel()
	valid := []string{"S1.1a", "S2.2a", "S10", "S3.3", "S3", "S1.1c"}
	invalid := []string{"s3.3", "S03.3", "S3.03", "S3.3A", "S3.3ab", "S0", "S3.0", "", " S1.1c", "S1.1c ", "S1.1c-1"}
	for _, id := range valid {
		if !sprintRow.MatchString(id) {
			t.Errorf("sprintRow refuses %q, a row", id)
		}
	}
	for _, id := range invalid {
		if sprintRow.MatchString(id) {
			t.Errorf("sprintRow admits %q, not a row", id)
		}
	}
}

// notBuiltEntry is one entry of conformance/notbuilt.json (a law path): the construct a refusal names and the plan row
// that turns the file green. The expiry — red at T4 once gate/current-sprint reaches the row — is the gate's notbuilt
// row; this test only reads the list, and never loosely.
type notBuiltEntry struct {
	File      string `json:"file"`
	Construct string `json:"construct"`
	Sprint    string `json:"sprint"`
}

type notBuiltFile struct {
	Schema  int             `json:"schema"`
	Note    string          `json:"note"`
	Entries []notBuiltEntry `json:"entries"`
}

// notBuiltPath is the list, relative to this package's directory (go test runs a package in its own directory).
const notBuiltPath = "notbuilt.json"

var sprintRow = regexp.MustCompile(`^S[1-9][0-9]*(\.[1-9][0-9]*)?[a-z]?$`) // a row, never a part (no -<n>)

// parseNotBuilt is pure: the file's bytes to the map, or the first fault.
func parseNotBuilt(data []byte) (map[string]notBuiltEntry, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f notBuiltFile
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	var keys map[string]json.RawMessage // every top-level key must be present; unknown ones failed above
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, err
	}
	for _, key := range []string{"schema", "note", "entries"} {
		if _, ok := keys[key]; !ok {
			return nil, fmt.Errorf("missing key %q", key)
		}
	}
	if f.Schema != 1 {
		return nil, fmt.Errorf("schema %d, want 1", f.Schema)
	}
	out := make(map[string]notBuiltEntry, len(f.Entries))
	for i, e := range f.Entries {
		if e.File == "" || e.Construct == "" || e.Sprint == "" {
			return nil, fmt.Errorf("entries[%d]: file, construct and sprint must be non-empty", i)
		}
		if _, dup := out[e.File]; dup {
			return nil, fmt.Errorf("entries[%d]: duplicate file %q", i, e.File)
		}
		if !sprintRow.MatchString(e.Sprint) {
			return nil, fmt.Errorf("entries[%d]: %q names a part, not a row", i, e.Sprint)
		}
		out[e.File] = e
	}
	return out, nil
}

// loadNotBuilt reads conformance/notbuilt.json and fails the test on any fault.
func loadNotBuilt(t *testing.T) map[string]notBuiltEntry {
	t.Helper()
	data, err := os.ReadFile(notBuiltPath)
	if err != nil {
		t.Fatal(err)
	}
	m, err := parseNotBuilt(data)
	if err != nil {
		t.Fatalf("%s: %v", notBuiltPath, err)
	}
	return m
}
