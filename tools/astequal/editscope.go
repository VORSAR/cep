package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// editScopeRefusals holds every literals and edits entry to the leftover scan: an entry may rename an identifier run
// old → new only where the scan would report the unedited old spelling as a leftover. Each renamed run must be covered
// by a needle of a mapped Go object spelled old whose new spelling is new: a qualified spelling of it occurring in the
// entry's from text around the run, its bare spelling distinctive, or its bare spelling applying at the entry's place
// as needleApplies applies it with the scan's own fixed set. A run a files or packages move renames is also covered
// inside an old path form of the move that the edit turns into the move's new form there, a package's bare spelling
// only in the map's scan list. Each entry with an uncovered run is refused once, naming its first; an entry the loader
// or the token rule refuses is left to them, and so is one that follows a moved test (followsItsTest).
func editScopeRefusals(m *renameMap, targets []target, before side, needles []leftoverNeedle,
	fixedSet map[string]bool) []string {
	scope := editScope{m: m, targets: targets, needles: needles, fixedSet: fixedSet,
		forms: movePathForms(before.module, m)}
	var refused []string
	for i, edit := range m.literals {
		body := before.files[edit.file]
		offset, refusal := locateLiteral(i, edit, body)
		if refusal != "" {
			continue
		}
		seg := literalSegment(edit.file, body, offset, len(edit.from))
		place := fmt.Sprintf("literals[%d]: %s:%d", i, edit.file, 1+bytes.Count(body[:offset], []byte("\n")))
		if line := scope.uncoveredRunRefusal(edit.file, seg, edit.from, edit.to); line != "" {
			refused = append(refused, place+": "+line)
		}
	}
	law, _ := decodeLawFile(lawFilePath, before.files[lawFilePath])
	for i, edit := range m.edits {
		if followsItsTest(m, law, edit) {
			continue
		}
		seg := leftoverSegment{bare: true} // an edit names a string value, never a key
		place := fmt.Sprintf("edits[%d]: %s %s", i, edit.file, edit.pointer)
		if edit.file == netsFile {
			seg.net, seg.field = edit.net, edit.field
			place = fmt.Sprintf("edits[%d]: %s %s %s", i, edit.file, edit.net, edit.field)
		}
		if line := scope.uncoveredRunRefusal(edit.file, seg, edit.from, edit.to); line != "" {
			refused = append(refused, place+": "+line)
		}
	}
	return refused
}

// editScope is what the leftover scan searches with: the map and its resolved targets, the needles, the fixed set,
// and the moves' old path forms paired with their new forms.
type editScope struct {
	m        *renameMap
	targets  []target
	needles  []leftoverNeedle
	fixedSet map[string]bool
	forms    []movePathForm
}

// literalSegment is the leftover segment of the before file holding the literal at offset (length bytes long): the
// segment leftoverSegments gives that spans it, for a JSON file the string on its line holding it; a zero segment
// (not bare) when none does.
func literalSegment(name string, body []byte, offset, length int) leftoverSegment {
	lineStart := bytes.LastIndexByte(body[:offset], '\n') + 1
	literal := betweenQuotes(string(body[offset : offset+length]))
	for _, seg := range leftoverSegments(name, body) {
		spans := seg.offset <= offset && offset+length <= seg.offset+len(seg.text)
		if strings.HasSuffix(name, ".json") {
			spans = seg.offset == lineStart && strings.Contains(seg.text, literal)
		}
		if spans {
			return seg
		}
	}
	return leftoverSegment{}
}

// uncoveredRunRefusal is the refusal text of the first renamed run of from → to (the token rule's identifier runs,
// compared between the quotes) that no needle covers in seg of the file name; "" when every run is covered or the
// runs differ in number (the token rule refuses that).
func (s editScope) uncoveredRunRefusal(name string, seg leftoverSegment, from, to string) string {
	before, after := betweenQuotes(from), betweenQuotes(to)
	beforeRuns, _ := splitIdentifierRuns(before)
	afterRuns, _ := splitIdentifierRuns(after)
	if len(beforeRuns) != len(afterRuns) {
		return ""
	}
	moving := s
	moving.forms = slices.DeleteFunc(slices.Clone(s.forms), func(form movePathForm) bool {
		return !needleApplies(form.needle, seg, name, s.fixedSet)
	})
	for i, run := range beforeRuns {
		old, renamed := before[run.start:run.end], after[afterRuns[i].start:afterRuns[i].end]
		if old == renamed || s.runCovered(name, seg, before, run, renamed) ||
			moving.moveCovers(before, after, beforeRuns, afterRuns, run) {
			continue
		}
		if kind, move, ok := s.pairingMove(old, renamed); ok {
			return fmt.Sprintf(`"%s" → "%s" is outside the leftover scan of the %s move %s → %s (not inside an old `+
				`path form that the edit turns into the move's new form)`, old, renamed, kind, move.from, move.to)
		}
		return fmt.Sprintf(`"%s" → "%s" is outside the leftover scan of %s (not qualified, not distinctive, %s not `+
			`in its fixed set)`, old, renamed, old, name)
	}
	return ""
}

// moveCovers reports whether the run of before lies inside an occurrence of a move's old path form whose place in
// after holds the move's new form, an occurrence as the leftover scan finds it (needleOccurrences: a moved file's
// base name or stem as a whole path segment of its old directory, so "router_in" inside "a/router_in.go" is none).
func (s editScope) moveCovers(before, after string, beforeRuns, afterRuns []byteRange, run byteRange) bool {
	return slices.ContainsFunc(s.forms, func(form movePathForm) bool {
		return slices.ContainsFunc(needleSpans(before, form.needle), func(span byteRange) bool {
			start, startOK := afterOffset(span.start, beforeRuns, afterRuns)
			stop, stopOK := afterOffset(span.end, beforeRuns, afterRuns)
			return span.start <= run.start && run.end <= span.end && startOK && stopOK && start <= stop &&
				stop <= len(after) && formCovered(form, before[span.start:span.end], after[start:stop])
		})
	})
}

// afterOffset maps a place of the before text not strictly inside an identifier run to the after text: a run's start
// to the after run's start, any other place by its distance from the end of the run before it (or the text's start).
func afterOffset(place int, beforeRuns, afterRuns []byteRange) (int, bool) {
	base, afterBase := 0, 0
	for i, run := range beforeRuns {
		switch {
		case place == run.start:
			return afterRuns[i].start, true
		case place < run.start:
			return afterBase + place - base, true
		case place < run.end:
			return 0, false
		}
		base, afterBase = run.end, afterRuns[i].end
	}
	return afterBase + place - base, true
}

// pairingMove is the first files or packages move whose old and new paths, split into identifier runs as the token
// rule splits them, pair old with renamed at one place; ok is false when a mapped Go object pairs them.
func (s editScope) pairingMove(old, renamed string) (kind string, move pathMove, ok bool) {
	if slices.ContainsFunc(s.targets, func(tg target) bool {
		g := s.m.goNames[tg.entry]
		return g.path.lastName() == old && g.to == renamed
	}) {
		return "", pathMove{}, false
	}
	for _, list := range []struct {
		kind  string
		moves []pathMove
	}{{"files", s.m.files}, {"packages", s.m.packages}} {
		if i := slices.IndexFunc(list.moves, func(mv pathMove) bool { return movePairs(mv, old, renamed) }); i >= 0 {
			return list.kind, list.moves[i], true
		}
	}
	return "", pathMove{}, false
}

// movePairs reports whether a move's old and new paths, split into identifier runs, hold old and renamed at one place.
func movePairs(move pathMove, old, renamed string) bool {
	fromRuns, _ := splitIdentifierRuns(move.from)
	toRuns, _ := splitIdentifierRuns(move.to)
	if len(fromRuns) != len(toRuns) {
		return false
	}
	for i, run := range fromRuns {
		if move.from[run.start:run.end] == old && move.to[toRuns[i].start:toRuns[i].end] == renamed {
			return true
		}
	}
	return false
}

// runCovered reports whether a needle of a mapped Go object spelled as the run of text, renamed to renamed, covers
// it: a qualified spelling of the object occurring in text around the run, or the object's bare needle distinctive
// or applying to seg of the file name.
func (s editScope) runCovered(name string, seg leftoverSegment, text string, run byteRange, renamed string) bool {
	old := text[run.start:run.end]
	bareCovers := func(nd leftoverNeedle) bool {
		return nd.kind != leftoverQualified && nd.text == old &&
			(nd.kind == leftoverDistinctive || needleApplies(nd, seg, name, s.fixedSet))
	}
	for _, tg := range s.targets {
		g := s.m.goNames[tg.entry]
		if g.path.lastName() != old || g.to != renamed {
			continue
		}
		if qualifiedCovers(qualifiedSpellings(tg.obj, g.path), text, run) || slices.ContainsFunc(s.needles, bareCovers) {
			return true
		}
	}
	return false
}

// qualifiedCovers reports whether one of an object's qualified spellings occurs in text around the run.
func qualifiedCovers(spellings []string, text string, run byteRange) bool {
	return slices.ContainsFunc(spellings, func(q string) bool {
		return slices.ContainsFunc(wordOccurrences(text, q), func(at int) bool {
			return at <= run.start && run.end <= at+len(q)
		})
	})
}
