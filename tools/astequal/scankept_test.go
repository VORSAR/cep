package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	keptDriver = "gate/proofs/drivers/queue.py"
	// queueDocstring names the old spelling on the third line of the file it opens.
	queueDocstring = "\"\"\"Drives the queue.\n\nThe net's Pending is first.\n\"\"\""
)

// keptFileWorld renames p.Pending to Waiting with one more file in its fixed set, unchanged but by after when that is
// not empty, and the kept entries.
func keptFileWorld(name, before, after string, kept ...string) leftoverWorld {
	w := keptWorld("package p\n\nfunc Pending() int { return 1 }\n", "package p\n\nfunc Waiting() int { return 1 }\n",
		kept...)
	w.otherBefore = map[string]string{name: before}
	if after != "" {
		w.changed[name] = after
	}
	w.fixedSet = append(w.fixedSet, name)
	return w
}

// keptEntry is a source kept entry's JSON.
func keptEntry(name string, line, index int, text string) string {
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(text)
	return fmt.Sprintf(`{"file": "%s", "line": %d, "index": %d, "text": "%s"}`, name, line, index, quoted)
}

// unmatchedKept is the refusal of a kept entry that named no occurrence.
func unmatchedKept(i int, name string, line int) string {
	return fmt.Sprintf("kept[%d]: matches no occurrence of an old spelling at %s:%d", i, name, line)
}

func TestKeptPythonDocstring(t *testing.T) {
	t.Parallel()
	const before = queueDocstring + "\nDEPTH = 1\n"
	w := keptFileWorld(keptDriver, before, "", keptEntry(keptDriver, 1, 0, queueDocstring))
	expectScan(t, w, []string{scopedPending}, nil, nil)
	w = keptFileWorld(keptDriver, "# the queue\n"+before, "# one queue\n"+before, keptEntry(keptDriver, 2, 0, queueDocstring))
	expectScan(t, w, []string{scopedPending}, nil, nil)
	w = keptFileWorld(keptDriver, before, strings.Replace(before, "first", "last", 1),
		keptEntry(keptDriver, 1, 0, queueDocstring))
	expectScan(t, w, []string{scopedPending}, []string{`leftover ` + keptDriver + `:3: "Pending" (string)`,
		unmatchedKept(0, keptDriver, 1)}, nil)
}

// TestKeptPythonWholeToken keeps the one string token of line 1 by its whole text, prefix and quotes included.
func TestKeptPythonWholeToken(t *testing.T) {
	t.Parallel()
	for _, text := range []string{`f"Pending {d["k"]}'s"`, `"""it's 'Pending' now"""`, `rb'Pending'`, `"it's Pending"`,
		`'a # Pending'`} {
		w := keptFileWorld(keptDriver, "NOTE = "+text+"\n", "", keptEntry(keptDriver, 1, 0, text))
		expectScan(t, w, []string{scopedPending}, nil, nil)
	}
}

func TestKeptPythonIdenticalTokensByIndex(t *testing.T) {
	t.Parallel()
	const before = "NOTES = (f'Pending', f'Pending')\n"
	first, second := keptEntry(keptDriver, 1, 0, `f'Pending'`), keptEntry(keptDriver, 1, 1, `f'Pending'`)
	expectScan(t, keptFileWorld(keptDriver, before, "", first, second), []string{scopedPending}, nil, nil)
	for _, one := range []string{first, second} {
		expectScan(t, keptFileWorld(keptDriver, before, "", one), []string{scopedPending},
			[]string{`leftover ` + keptDriver + `:1: "Pending" (string)`}, nil)
	}
}

// TestKeptPythonEntryNamingNoTokenRefused holds entries with a wrong index, a text without its prefix, a line inside
// the token, and a token on a line whose tokens differ in number at the after side.
func TestKeptPythonEntryNamingNoTokenRefused(t *testing.T) {
	t.Parallel()
	const before = queueDocstring + "\nNOTE = f'Pending'\n"
	docstring := keptEntry(keptDriver, 1, 0, queueDocstring)
	leftover := []string{`leftover ` + keptDriver + `:5: "Pending" (string)`, unmatchedKept(1, keptDriver, 5)}
	for _, c := range []struct {
		after, kept string
	}{
		{"", keptEntry(keptDriver, 5, 1, `f'Pending'`)},
		{"", keptEntry(keptDriver, 5, 0, `'Pending'`)},
		{queueDocstring + "\nNOTE = f'Pending' + ''\n", keptEntry(keptDriver, 5, 0, `f'Pending'`)},
	} {
		expectScan(t, keptFileWorld(keptDriver, before, c.after, docstring, c.kept), []string{scopedPending}, leftover, nil)
	}
	inside := keptFileWorld(keptDriver, queueDocstring+"\n", "", keptEntry(keptDriver, 3, 0, queueDocstring))
	expectScan(t, inside, []string{scopedPending}, []string{`leftover ` + keptDriver + `:3: "Pending" (string)`,
		unmatchedKept(0, keptDriver, 3)}, nil)
}

// TestKeptOtherTextKeepsQuotedSpans: a text file that is not Python is still kept by the quoted span on its line.
func TestKeptOtherTextKeepsQuotedSpans(t *testing.T) {
	t.Parallel()
	const name = "gate/queue.yml"
	w := keptFileWorld(name, "note: f'Pending'\n", "", keptEntry(name, 1, 0, `'Pending'`))
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

// TestPythonStringTokens: each string token's whole text, byte offset, 1-based line and docstring flag, read off the
// source by hand; a file holding a carriage return gives none (its offsets are not the reader's).
func TestPythonStringTokens(t *testing.T) {
	t.Parallel()
	const src = "\ufeff\"\"\"D.\n\"\"\"\nA = rb'x' + f\"{d[\"k\"]}\"  # 'c'\ndef f():\n    'e'\n    return ('''a\nb''', 'z')\n"
	want := []pythonString{
		{text: "\"\"\"D.\n\"\"\"", body: "D.\n", offset: 3, line: 1, docstring: true},
		{text: "rb'x'", body: "x", offset: 17, line: 3},
		{text: "f\"{d[\"k\"]}\"", body: "{d[\"k\"]}", offset: 25, line: 3},
		{text: "'e'", body: "e", offset: 57, line: 5, docstring: true},
		{text: "'''a\nb'''", body: "a\nb", offset: 73, line: 6},
		{text: "'z'", body: "z", offset: 84, line: 7},
	}
	if got := pythonStringTokens([]byte(src)); !slices.Equal(got, want) {
		t.Errorf("pythonStringTokens: got %+v, want %+v", got, want)
	}
	if got := pythonStringTokens([]byte("A = 'x'\r\n")); len(got) != 0 {
		t.Errorf("pythonStringTokens of a carriage return: got %+v, want none", got)
	}
}

// keptJSON is a JSON text file in the fixed set; its kept entries name a string token by its line, index and quoted
// text, as for any other text file.
const keptJSON = "gate/queue.json"

// TestKeptJSONStringFarIntoLineEqual keeps a string far into a one-line JSON text (G5-148's 4.5 KB golden line): the
// occurrence lies inside the token the entry names, whatever its offset in the decoded value. The second line's
// token holds escapes before the occurrence, so its decoded offset is not its offset in the token either.
func TestKeptJSONStringFarIntoLineEqual(t *testing.T) {
	t.Parallel()
	const before = `{"id": "q-1", "note": "a note long enough to push the state well along the line", ` +
		`"state": "the Pending state"}` + "\n" + `{"say": "\"x\" and \"Pending\""}` + "\n"
	w := keptFileWorld(keptJSON, before, "", keptEntry(keptJSON, 1, 0, `"the Pending state"`),
		keptEntry(keptJSON, 2, 0, `"\"x\" and \"Pending\""`))
	expectScan(t, w, []string{scopedPending}, nil, nil)
}

// TestKeptJSONOneOfTwoStringsOnLineRefused: two strings on one line each hold the old spelling; an entry keeping one
// exempts that token only. The second string's occurrence lies 3 bytes into its value, inside the first token when
// counted from the line's start: keeping the first must still leave the second a leftover.
func TestKeptJSONOneOfTwoStringsOnLineRefused(t *testing.T) {
	t.Parallel()
	const before = "[\n\"Pending\", \"ab Pending\"\n]\n"
	leftover := []string{`leftover ` + keptJSON + `:2: "Pending" (string)`}
	for _, text := range []string{`"ab Pending"`, `"Pending"`} {
		w := keptFileWorld(keptJSON, before, "", keptEntry(keptJSON, 2, 0, text))
		expectScan(t, w, []string{scopedPending}, leftover, nil)
	}
	both := keptFileWorld(keptJSON, before, "", keptEntry(keptJSON, 2, 0, `"Pending"`),
		keptEntry(keptJSON, 2, 0, `"ab Pending"`))
	expectScan(t, both, []string{scopedPending}, nil, nil)
}

// TestKeptJSONEntryNamingNoTokenRefused holds entries naming no string token on their line: a text that is only part
// of a token, a key holding no occurrence, a wrong index.
func TestKeptJSONEntryNamingNoTokenRefused(t *testing.T) {
	t.Parallel()
	const before = `{"note": "a note long enough to push the state along", "state": "the Pending state"}` + "\n"
	for _, kept := range []string{keptEntry(keptJSON, 1, 0, `"Pending"`), keptEntry(keptJSON, 1, 0, `"state"`),
		keptEntry(keptJSON, 1, 1, `"the Pending state"`)} {
		expectScan(t, keptFileWorld(keptJSON, before, "", kept), []string{scopedPending},
			[]string{`leftover ` + keptJSON + `:1: "Pending" (string)`, unmatchedKept(0, keptJSON, 1)}, nil)
	}
}
