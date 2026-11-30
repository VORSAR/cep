package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// editScopeRefusals holds every literals and edits entry to the leftover scan (fix round F-SCOPE): an entry may
// rename an identifier run old → new only where the scan would report the unedited old spelling as a leftover. Each
// renamed run must be covered by a needle of a mapped Go object spelled old whose new spelling is new: a qualified
// spelling of it occurring in the entry's from text around the run, its bare spelling distinctive, or its bare
// spelling applying at the entry's place as needleApplies applies it with the scan's own fixed set. Each entry with an
// uncovered run is refused once, naming its first; an entry the loader or the token rule refuses is left to them.
func editScopeRefusals(m *renameMap, targets []target, beforeFiles map[string][]byte, needles []leftoverNeedle,
	fixedSet map[string]bool) []string {
	scope := editScope{m: m, targets: targets, needles: needles, fixedSet: fixedSet}
	var refused []string
	for i, edit := range m.literals {
		body := beforeFiles[edit.file]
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
	for i, edit := range m.edits {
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

// editScope is what the leftover scan searches with: the map and its resolved targets, the needles, the fixed set.
type editScope struct {
	m        *renameMap
	targets  []target
	needles  []leftoverNeedle
	fixedSet map[string]bool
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
	for i, run := range beforeRuns {
		old, renamed := before[run.start:run.end], after[afterRuns[i].start:afterRuns[i].end]
		if old == renamed || s.runCovered(name, seg, before, run, renamed) {
			continue
		}
		return fmt.Sprintf(`"%s" → "%s" is outside the leftover scan of %s (not qualified, not distinctive, %s not `+
			`in its fixed set)`, old, renamed, old, name)
	}
	return ""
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
