package playback

import (
	"fmt"
	"math"
	"strings"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
)

// firstDivergence is a block's verdict (SPEC §6.8: the outputs match the then-list in number and order, the rule never
// panicked, and every output could be made) and, when it fails, its first divergence with its position: a panic, then
// outputs that match while another could not be made, then another order, then the alignment's first edit. Each names
// the outputs that could not be made, and each but the panic ends with the drops; "" and 0, 0 when the block passed.
func firstDivergence(target event.Schema, block *plan.Expect, outputs []event.Event, counts Counts) (string, int, int) {
	thenRecords := block.Then
	n, m := len(outputs), len(thenRecords)
	if counts.Panics > 0 {
		return fmt.Sprintf("the rule panicked %d time(s)", counts.Panics) + failedOutputsReason(counts), block.Line, block.Col
	}
	if n == m && inOrder(outputs, thenRecords) {
		if counts.FailedOutputs == 0 {
			return "", 0, 0
		}
		return failedOutputsText(counts) + drops(counts), block.Line, block.Col
	}
	reason := failedOutputsReason(counts) + drops(counts)
	if j, i := firstMisplaced(outputs, thenRecords); j >= 0 {
		return fmt.Sprintf("the outputs are in another order: then-record %d matches output %d", j+1, i+1) + reason,
			thenRecords[j].Line, thenRecords[j].Col
	}
	// The alignment: a longest common subsequence under match; its first edit is the divergence. A matched prefix is
	// always paired (pairing a match never shortens the subsequence), so the walk starts where the prefix ends; the
	// first edit then needs only two subsequence lengths, computed in rows of the then-list's width (linear memory).
	// Past alignCap comparisons the positional reading stands in for them.
	i := matchedPrefix(outputs, thenRecords)
	if thenRecordFirst(outputs, thenRecords, i) {
		return missingThen(target, outputs, thenRecords, i, reason)
	}
	return unexpectedOutput(target, block, outputs, i, reason)
}

// matches reports whether output i holds every value then-record j names, under sameValue's equality.
func matches(outputs []event.Event, thenRecords []plan.ThenRecord, outIdx, thenIdx int) bool {
	for k, a := range thenRecords[thenIdx].Attrs {
		if !sameValue(outputs[outIdx].Values[a], thenRecords[thenIdx].Values[k]) {
			return false
		}
	}
	return true
}

// inOrder reports whether every output i matches then-record i; the caller has len(o) == len(t).
func inOrder(outputs []event.Event, thenRecords []plan.ThenRecord) bool {
	n := len(outputs)
	for i := range n {
		if !matches(outputs, thenRecords, i, i) {
			return false
		}
	}
	return true
}

// firstMisplaced is the outputs in another order: the first then-record whose match is not its own output, and that
// output; -1, -1 unless the lists are of one length and every then-record has an output of its own.
func firstMisplaced(outputs []event.Event, thenRecords []plan.ThenRecord) (thenIdx, outIdx int) {
	n, m := len(outputs), len(thenRecords)
	if n == m { // another order: each then-record, in order, takes the first unused output it matches
		used, of := make([]bool, n), make([]int, m)
		all := true
		for j := range m {
			of[j] = -1
			for i := range n {
				if !used[i] && matches(outputs, thenRecords, i, j) {
					used[i], of[j] = true, i
					break
				}
			}
			all = all && of[j] >= 0
		}
		if all {
			for j := range m {
				if of[j] != j {
					return j, of[j]
				}
			}
		}
	}
	return -1, -1
}

// matchedPrefix is the length of the prefix in which each output i matches then-record i.
func matchedPrefix(outputs []event.Event, thenRecords []plan.ThenRecord) int {
	n, m := len(outputs), len(thenRecords)
	i := 0
	for i < n && i < m && matches(outputs, thenRecords, i, i) {
		i++
	}
	return i
}

// thenRecordFirst reports whether the alignment's first edit after the matched prefix i is then-record i (it has no
// output) rather than output i (it was not expected).
func thenRecordFirst(outputs []event.Event, thenRecords []plan.ThenRecord, i int) bool {
	n, m := len(outputs), len(thenRecords)
	switch {
	case i == m: // every then-record paired: output i is the first edit
		return false
	case i == n: // every output paired: then-record i is
		return true
	case int64(n-i)*int64(m-i) > alignCap:
		return true
	}
	// The walk's choice at (i, i): then-record i first when the subsequence without it is no shorter.
	return lcsLength(outputs, thenRecords, i, i+1) >= lcsLength(outputs, thenRecords, i+1, i)
}

// lcsLength is the LCS length of o[a:] and t[b:] under matches, computed in rows of the then-list's width.
func lcsLength(outputs []event.Event, thenRecords []plan.ThenRecord, a, b int) int {
	n, m := len(outputs), len(thenRecords)
	w := m - b
	next, cur := make([]int, w+1), make([]int, w+1)
	for r := n - 1; r >= a; r-- {
		cur[w] = 0
		for k := w - 1; k >= 0; k-- {
			best := max(next[k], cur[k+1])
			if matches(outputs, thenRecords, r, b+k) {
				best = max(best, 1+next[k+1])
			}
			cur[k] = best
		}
		next, cur = cur, next
	}
	return next[0]
}

// missingThen is the divergence at then-record i, which has no output: its text with the nearest output, and the
// then-record's position.
func missingThen(target event.Schema, outputs []event.Event, thenRecords []plan.ThenRecord, i int,
	reason string) (string, int, int) {
	n := len(outputs)
	text := fmt.Sprintf("then-record %d has no output: expected %s", i+1, thenText(target, thenRecords[i]))
	if near := nearest(target, outputs, i, thenRecords[i]); near != "" {
		text += "; " + near
	} else {
		text += fmt.Sprintf("; the rule emitted %d", n)
	}
	return text + reason, thenRecords[i].Line, thenRecords[i].Col
}

// unexpectedOutput is the divergence at output i, which was not expected: its text, and the then-list's position.
func unexpectedOutput(target event.Schema, block *plan.Expect, outputs []event.Event, i int,
	reason string) (string, int, int) {
	m := len(block.Then)
	tail := fmt.Sprintf("; the then-list has %d", m)
	if m == 0 {
		tail = "; the then-list is empty"
	}
	return fmt.Sprintf("output %d was not expected: %s%s", i+1, outputText(target, outputs[i]), tail) + reason,
		block.ThenLine, block.ThenCol
}

// alignCap bounds the comparisons the alignment makes for one block (a block of thousands of records each way);
// past it the first divergence is read by position.
const alignCap = 4_000_000

// nearest is "the nearest output is <i>: <a> is <actual>, expected <expected>" — the first attribute, in the
// then-record's written order, whose value differs from output i's; "" when there is no output i or none differs.
func nearest(target event.Schema, outputs []event.Event, i int, r plan.ThenRecord) string {
	if i >= len(outputs) {
		return ""
	}
	for k, a := range r.Attrs {
		if got := outputs[i].Values[a]; !sameValue(got, r.Values[k]) {
			return fmt.Sprintf("the nearest output is %d: %s is %s, expected %s", i+1, target.Attr(a).Name, canon(got), canon(
				r.Values[k]))
		}
	}
	return ""
}

// failedOutputsText says how many outputs could not be made; the caller has at least one.
func failedOutputsText(counts Counts) string {
	if counts.FailedOutputs == 1 {
		return "1 output could not be made"
	}
	return fmt.Sprintf("%d outputs could not be made", counts.FailedOutputs)
}

// failedOutputsReason is that text as the end of another divergence's text; "" when every output could be made.
func failedOutputsReason(counts Counts) string {
	if counts.FailedOutputs == 0 {
		return ""
	}
	return " (" + failedOutputsText(counts) + ")"
}

// drops is the reason a divergence ends with: each non-zero count, in a fixed order. An event on which a condition
// could not be evaluated is dropped for a plain rule only, so a pattern's text does not say "dropped".
func drops(counts Counts) string {
	var b strings.Builder
	if counts.Late > 0 {
		fmt.Fprintf(&b, " (%d given event(s) dropped as stream-late)", counts.Late)
	}
	switch {
	case counts.Errored == 0:
	case !counts.pattern:
		fmt.Fprintf(&b, " (%d dropped by an expression error)", counts.Errored)
	case counts.Errored == 1:
		b.WriteString(" (on 1 event a condition could not be evaluated)")
	default:
		fmt.Fprintf(&b, " (on %d events a condition could not be evaluated)", counts.Errored)
	}
	if counts.KeyErrors > 0 {
		fmt.Fprintf(&b, " (%d dropped by a key error)", counts.KeyErrors)
	}
	return b.String()
}

// sameValue is the equality a then-record is matched under: both null, or the same kind and value; a float also by its
// sign (−0.0 ≠ +0.0).
func sameValue(a, b event.Value) bool {
	if a.Null || b.Null {
		return a.Null && b.Null
	}
	if a.Kind != b.Kind {
		return false
	}
	return samePayload(a, b)
}

// samePayload is the equality of two non-null values of one kind: the same value; a float also by its sign.
func samePayload(a, b event.Value) bool {
	switch a.Kind {
	case event.TString:
		return a.Str == b.Str
	case event.TInt:
		return a.I == b.I
	case event.TFloat:
		return a.F == b.F && math.Signbit(a.F) == math.Signbit(b.F)
	case event.TBool:
		return a.B == b.B
	case event.TTimestamp:
		return a.T == b.T
	case event.TDuration:
		return a.D == b.D
	case event.TObject:
		return sameObject(a, b)
	}
	return false
}

// sameObject is the equality of two objects, both in event.CleanObject's form: the same text is the same object.
func sameObject(a, b event.Value) bool {
	sa, oka := a.Obj.(string)
	sb, okb := b.Obj.(string)
	return oka && okb && sa == sb
}

// canon is a value's canonical text; a value AppendValue refuses is printed for what it is: a non-finite float with
// %v, a timestamp outside the years 0000-9999 by its milliseconds.
func canon(v event.Value) string {
	b, err := AppendValue(nil, v)
	if err == nil {
		return string(b)
	}
	switch v.Kind {
	case event.TFloat:
		return fmt.Sprintf("%v", v.F)
	case event.TTimestamp:
		return fmt.Sprintf("%d ms (outside the years 0000-9999)", v.T)
	}
	return fmt.Sprintf("%v", v)
}

func thenText(target event.Schema, r plan.ThenRecord) string {
	parts := make([]string, len(r.Attrs))
	for k, a := range r.Attrs {
		parts[k] = target.Attr(a).Name + ": " + canon(r.Values[k])
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func outputText(target event.Schema, e event.Event) string {
	parts := make([]string, len(e.Values))
	for i, v := range e.Values {
		parts[i] = target.Attr(i).Name + ": " + canon(v)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}
