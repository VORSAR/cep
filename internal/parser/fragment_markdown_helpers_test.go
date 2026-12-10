package parser

// The rule-fragment check's Markdown reader: the arrow-before-absence shape as a reader sees it rendered, the
// blocks, spans and fences a document holds, each judged at its marker's kind, and the faults formatted
// file:line:.

import (
	"errors"
	"fmt"
	"html"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// arrowBeforeAbsencePattern is the incident's shape, declared once: an arrow, then `not` or `and not`, word-bounded, in any
// case, with any white space between — ASCII, every Unicode space separator, the zero-width space — as a reader
// sees it rendered. fragment_research_test.go's incidentRe is this one.
var arrowBeforeAbsencePattern = regexp.MustCompile(`(?i)(->|→)[\s\p{Zs}\x{200B}]*(and[\s\p{Zs}\x{200B}]+)?not\b`)

// entityAt is an HTML entity at the head of a text: named, decimal or hexadecimal.
var entityAt = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)

// rendered is s as a reader sees it, for the incident's shape: emphasis markers (`*`, `_`, `~~`)
// dropped, HTML entities decoded, every Unicode space (and the zero-width space) a plain space. at[i] is the byte
// of s that gave byte i of the result.
func rendered(s string) (string, []int) {
	b := make([]byte, 0, len(s))
	at := make([]int, 0, len(s))
	put := func(text string, from int) {
		for _, r := range text {
			if unicode.Is(unicode.Zs, r) || r == '\u200B' {
				r = ' '
			}
			for range utf8.RuneLen(r) {
				at = append(at, from)
			}
			b = utf8.AppendRune(b, r)
		}
	}
	for i := 0; i < len(s); {
		if e := entityAt.FindString(s[i:]); e != "" {
			put(html.UnescapeString(e), i)
			i += len(e)
			continue
		}
		switch {
		case s[i] == '*' || s[i] == '_':
			i++
		case strings.HasPrefix(s[i:], "~~"):
			i += 2
		default:
			_, size := utf8.DecodeRuneInString(s[i:])
			put(s[i:i+size], i)
			i += size
		}
	}
	return string(b), at
}

// arrowBeforeAbsenceIn finds the incident's shape in text as rendered: the byte of text it starts at and the shape as read.
func arrowBeforeAbsenceIn(text string) (int, string, bool) {
	r, at := rendered(text)
	m := arrowBeforeAbsencePattern.FindStringIndex(r)
	if m == nil {
		return 0, "", false
	}
	return at[m[0]], r[m[0]:m[1]], true
}

// fault is one finding before formatting: its line (0 for the file), its precedence (the incident 0, a parse or
// stage fault 1, a marker fault 2) and its text.
type fault struct {
	line, prec int
	text       string
}

type addFault func(line, prec int, format string, args ...any)

// codeSpan is one inline code span: its content, its first line, its bytes (backticks and marker included) and
// the marker written straight after it.
type codeSpan struct {
	text       string
	line       int
	start, end int
	marker     string
	hasMarker  bool
}

var (
	fenceRun   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	markerAt   = regexp.MustCompile(`^<!--([\s\S]*?)-->`)
	commentAny = regexp.MustCompile(`<!--[\s\S]*?-->`)
	markerForm = regexp.MustCompile(`^(cep|cep-meta|cep-invalid):([a-z]+)$`)
	htmlOpen   = regexp.MustCompile(`^ {0,3}</?[A-Za-z][A-Za-z0-9-]*(\s|>|/>|$)`)
	// the lines after which CommonMark may start an indented code block, besides a blank line and a closed fence:
	// an ATX heading, a thematic break, a setext underline
	headingLine = regexp.MustCompile(`^ {0,3}#{1,6}([ \t]|$)`)
	breakLine   = regexp.MustCompile(`^ {0,3}((-[ \t]*){3,}|(\*[ \t]*){3,}|(_[ \t]*){3,}|=+[ \t]*|-+[ \t]*)$`)
	// the prose lines that begin a text of their own: a list item; and the one-line texts, a table row and a
	// heading
	listItem    = regexp.MustCompile(`^[ \t]*([-+*]|[0-9]{1,9}[.)])([ \t]|$)`)
	oneLineText = regexp.MustCompile(`^[ \t]*(\||#{1,6}([ \t]|$))`)
)

// openFence reads a fence's opening line (CommonMark 4.5): its run and its tag, the info string's first word. A
// backtick fence's info string holds no backtick, or the line is not a fence.
func openFence(l string) (mark, tag string, ok bool) {
	m := fenceRun.FindStringSubmatch(l)
	if m == nil || m[1][0] == '`' && strings.Contains(m[2], "`") {
		return "", "", false
	}
	if f := strings.Fields(m[2]); len(f) > 0 {
		tag, _, _ = strings.Cut(f[0], "`")
	}
	return m[1], tag, true
}

// closesFence reports whether l closes a fence opened by mark: a run of its character, at least as long, alone.
func closesFence(l, mark string) bool {
	m := fenceRun.FindStringSubmatch(l)
	return m != nil && strings.HasPrefix(m[1], mark) && strings.TrimSpace(m[2]) == ""
}

// checkMarkdown judges one Markdown document: every fence and every rule-like inline span, its marker, its parse,
// and the invalid examples listed for this file. One fault per line, each naming file:line; none when it is clean.
func checkMarkdown(file, markdown string, invalid []invalidExample) []string {
	var faults []fault
	add := func(line, prec int, format string, args ...any) {
		faults = append(faults, fault{line, prec, fmt.Sprintf(format, args...)})
	}
	listed := map[string][]string{} // a span's stages, one per entry: each entry covers one occurrence
	for _, e := range invalid {
		if e.File != file {
			continue
		}
		switch e.Stage {
		case stageGrammar, stageLowering, stageValidator:
			listed[e.Span] = append(listed[e.Span], e.Stage)
		default:
			add(0, 1, "unknown stage %s (%s)", e.Stage, e.Span)
		}
	}
	prose, lineAt, html := readBlocks(markdown, add)
	found := map[string]int{}
	text := []byte(prose)
	for _, s := range readSpans(prose, lineAt) {
		blankOut(text, s.start, s.end-s.start)
		if html[s.line] {
			add(s.line, 2, "HTML block: a code span inside it is not read; write the span outside the block")
			continue
		}
		judgeSpan(s, listed, found, add)
	}
	// a comment not written straight after a span is a malformed marker; then the incident's shape on every prose
	// text — a paragraph, a list item, a table row, a heading, its lines joined — with its code spans removed
	for _, m := range commentAny.FindAllIndex(text, -1) {
		add(lineAt[m[0]], 2, "malformed marker %s: write it straight after its span", text[m[0]:m[1]])
		blankOut(text, m[0], m[1]-m[0])
	}
	for _, u := range proseTexts(string(text)) {
		checkArrowBeforeAbsence(u.text, lineAt[u.start], add)
	}
	for _, span := range slices.Sorted(maps.Keys(listed)) {
		switch n, want := found[span], len(listed[span]); {
		case n == 0:
			add(0, 2, "listed invalid example not found: %s", span)
		case n < want:
			add(0, 2, "listed invalid example not found: %s (listed %d times, found %d)", span, want, n)
		}
	}
	return formatFaults(file, faults)
}

// readBlocks reads the block structure: it judges each fence, refuses each indented code block and each HTML block
// by name, and gives the prose (fences and indented blocks blanked, blockquote markers spaced out, byte offsets
// kept), each byte's line, and the lines of an HTML block. An indented block starts where CommonMark starts one:
// after a blank line, a heading, a thematic break or a closed fence, never inside a paragraph; an HTML block where
// one may start, on its first line; a fence still open at the end of the file is a fault.
func readBlocks(markdown string, add addFault) (string, []int, map[int]bool) {
	masked := []byte(markdown)
	lineAt := make([]int, 0, len(markdown)+1)
	html := map[int]bool{}
	lines := strings.SplitAfter(markdown, "\n")
	inFence, mark, tag, at := false, "", "", 0
	var body []string
	mayStart, inIndent, inHTML, offset := true, false, false, 0
	for n, raw := range lines {
		ln := n + 1
		for range len(raw) {
			lineAt = append(lineAt, ln)
		}
		l := strings.TrimRight(raw, "\n")
		blank := strings.TrimSpace(l) == ""
		fMark, fTag, opens := openFence(l)
		switch {
		case inFence:
			if closesFence(l, mark) {
				judgeFence(tag, at, body, add)
				inFence, mayStart = false, true
			} else {
				body = append(body, l)
			}
			blankOut(masked, offset, len(l))
		case blank:
			inHTML, inIndent, mayStart = false, false, true
		case !inHTML && (inIndent || mayStart) && (strings.HasPrefix(l, "    ") || strings.HasPrefix(l, "\t")):
			if !inIndent {
				add(ln, 2, "indented code block: fence it with a tag")
			}
			inIndent = true
			checkArrowBeforeAbsence(l, ln, add)
			blankOut(masked, offset, len(l))
		case opens:
			inFence, mark, tag, at, body, inHTML, inIndent = true, fMark, fTag, ln, nil, false, false
			blankOut(masked, offset, len(l))
		default:
			if !inHTML && mayStart && htmlOpen.MatchString(l) {
				inHTML = true
				add(ln, 2, "HTML block: write rule text in a tagged fence")
			}
			if inHTML {
				html[ln] = true
			}
			inIndent = false
			mayStart = !inHTML && (headingLine.MatchString(l) || breakLine.MatchString(l))
			blankOut(masked, offset, blockquote(l))
		}
		offset += len(raw)
	}
	if inFence {
		add(at, 2, "fence never closes: close it, or it hides every line after it")
		judgeFence(tag, at, body, add)
	}
	lineAt = append(lineAt, len(lines)+1)
	return string(masked), lineAt, html
}

// proseText is one text a reader reads as one, and its first byte in the prose.
type proseText struct {
	start int
	text  string
}

// proseTexts splits the prose into its texts as a reader reads them: a paragraph or a list item, its lines joined; a
// table row; a heading. A blank line ends each.
func proseTexts(prose string) []proseText {
	var out []proseText
	start, off := -1, 0
	flush := func(end int) {
		if start >= 0 {
			out = append(out, proseText{start, prose[start:end]})
			start = -1
		}
	}
	for line := range strings.SplitAfterSeq(prose, "\n") {
		switch {
		case strings.TrimSpace(line) == "":
			flush(off)
		case listItem.MatchString(line) || oneLineText.MatchString(line):
			flush(off)
			start = off
		case start < 0:
			start = off
		}
		off += len(line)
		if oneLineText.MatchString(line) {
			flush(off)
		}
	}
	flush(len(prose))
	return out
}

func blankOut(b []byte, from, n int) {
	for i := from; i < from+n && i < len(b); i++ {
		if b[i] != '\n' {
			b[i] = ' '
		}
	}
}

// blockquote is the length of a line's blockquote markers (`>` and one optional space, repeated).
func blockquote(line string) int {
	i := 0
	for {
		j := i
		for j < len(line) && j-i < 3 && line[j] == ' ' {
			j++
		}
		if j >= len(line) || line[j] != '>' {
			return i
		}
		j++
		if j < len(line) && line[j] == ' ' {
			j++
		}
		i = j
	}
}

// readSpans finds the inline code spans of the prose (CommonMark: a run of n backticks closes at the next run of
// exactly n in the same paragraph; a line break is a space; one space each side is stripped when both are there).
func readSpans(prose string, lineAt []int) []codeSpan {
	var out []codeSpan
	for i := 0; i < len(prose); {
		switch {
		case prose[i] == '\\' && i+1 < len(prose) && prose[i+1] == '`':
			i += 2
			continue
		case prose[i] != '`':
			i++
			continue
		}
		j := i
		for j < len(prose) && prose[j] == '`' {
			j++
		}
		closeAt := closingRun(prose, j, j-i)
		if closeAt < 0 {
			i = j
			continue
		}
		text := strings.ReplaceAll(prose[j:closeAt], "\n", " ")
		if len(text) >= 2 && text[0] == ' ' && text[len(text)-1] == ' ' && strings.TrimSpace(text) != "" {
			text = text[1 : len(text)-1]
		}
		s := codeSpan{text: text, line: lineAt[i], start: i, end: closeAt + j - i}
		if m := markerAt.FindStringSubmatch(prose[s.end:]); m != nil {
			s.marker, s.hasMarker = m[1], true
			s.end += len(m[0])
		}
		out = append(out, s)
		i = s.end
	}
	return out
}

// closingRun is the start of the next run of exactly n backticks from j in the same paragraph, or -1.
func closingRun(prose string, j, n int) int {
	for k := j; k < len(prose); {
		if prose[k] == '\n' {
			rest := prose[k+1:]
			if e := strings.IndexByte(rest, '\n'); e >= 0 {
				rest = rest[:e]
			}
			if strings.TrimSpace(rest) == "" {
				return -1 // a blank line ends the paragraph
			}
		}
		if prose[k] != '`' {
			k++
			continue
		}
		e := k
		for e < len(prose) && prose[e] == '`' {
			e++
		}
		if e-k == n {
			return k
		}
		k = e
	}
	return -1
}

// checkArrowBeforeAbsence gives the incident's fault for each place text, which starts at line ln, holds its shape as
// rendered (arrowBeforeAbsenceIn), at the line the shape starts on.
func checkArrowBeforeAbsence(text string, ln int, add addFault) {
	for off := 0; off < len(text); {
		at, m, ok := arrowBeforeAbsenceIn(text[off:])
		if !ok {
			return
		}
		add(ln+strings.Count(text[:off+at], "\n"), 0, "-> before and/not: %s", strings.Join(strings.Fields(m), " "))
		_, size := utf8.DecodeRuneInString(text[off+at:])
		off += at + size
	}
}

// parsesAt is the first kind, in name order with trivia last, at which src parses; "" when none takes it.
func parsesAt(src string) fragmentKind {
	for _, k := range append(slices.Sorted(maps.Keys(fragEntries)), kindTrivia) {
		if parseFragment(k, src) == nil {
			return k
		}
	}
	return ""
}

// judgeSpan judges one inline span: the incident's shape, its marker, its parse and its listing. A listed span's
// k-th cep-invalid occurrence takes the span's k-th entry; one more occurrence than entries is not listed.
func judgeSpan(s codeSpan, listed map[string][]string, found map[string]int, add addFault) {
	tr := detect(s.text)
	quoted := "`" + s.text + "`"
	_, _, incident := arrowBeforeAbsenceIn(s.text)
	if !s.hasMarker || s.marker == "text" {
		if incident {
			add(s.line, 0, "-> before and/not: %s", quoted)
		}
		if !tr.ruleLike || tr.exempt {
			return
		}
		if tr.unbound != nil { // bound and judged on the bound tokens, as the marked forms are
			add(s.line, 2, "%v: %s", tr.unbound, quoted)
		}
		switch {
		case !s.hasMarker:
			add(s.line, 2, "unmarked rule-like span: mark its kind: %s", quoted)
		case !tr.notation:
			add(s.line, 2, "text marker on grammar tokens: mark its kind: %s", quoted)
		}
		return
	}
	m := markerForm.FindStringSubmatch(s.marker)
	if m == nil {
		add(s.line, 2, "malformed marker <!--%s-->: %s", s.marker, quoted)
		return
	}
	form, kind := m[1], fragmentKind(m[2])
	if !knownKind(kind) {
		add(s.line, 2, "unknown kind %s: %s", kind, quoted)
		return
	}
	src := s.text
	if form != "cep" {
		bound, err := bindPlaceholders(s.text)
		if err != nil {
			add(s.line, 2, "%v: %s", err, quoted)
			return
		}
		src = bound
	}
	err := parseFragment(kind, src)
	if form != "cep-invalid" {
		switch {
		case incident && err != nil:
			add(s.line, 0, "-> before and/not: %v", err)
		case incident:
			add(s.line, 0, "-> before and/not: %s", quoted)
		case err != nil:
			add(s.line, 1, "%v", err)
		}
		return
	}
	stages := listed[s.text]
	found[s.text]++
	n := found[s.text]
	if n > len(stages) {
		if incident {
			add(s.line, 0, "-> before and/not: %s", quoted)
		}
		if err == nil {
			add(s.line, 1, "documented as invalid, but parses: %s", quoted)
		}
		if len(stages) == 0 {
			add(s.line, 2, "not a listed invalid example: %s", quoted)
		} else {
			add(s.line, 2, "not a listed invalid example: %s is listed %d times and this is occurrence %d: list each", quoted, len(stages), n)
		}
		return
	}
	switch stage := stages[n-1]; {
	case err == nil && stage != stageValidator:
		add(s.line, 1, "documented as invalid, but parses: %s", quoted)
	case err != nil && stageOf(err) != stage:
		add(s.line, 1, "fails at %s, listed at %s: %s (%v)", stageOf(err), stage, quoted, err)
	case stage == stageValidator:
		// a listed span stands, the incident's shape included
	default:
		if k := parsesAt(src); k != "" { // invalid at every kind, not only its marker's
			add(s.line, 1, "documented as invalid, but parses at %s: %s", k, quoted)
		}
	}
}

// judgeFence judges one fence by its tag: cep is a program, cep-<kind> a kind, text line by line under the
// inline text rule, go not read; any other tag is refused. The incident's shape is checked on the whole body.
func judgeFence(tag string, at int, body []string, add addFault) {
	checkArrowBeforeAbsence(strings.Join(body, "\n"), at+1, add) // the body as one text
	switch {
	case tag == "":
		add(at, 2, "untagged fence: tag it cep, cep-<kind>, text or go")
	case tag == "go":
	case tag == "text":
		for i, l := range body {
			tr := detect(l)
			if !tr.ruleLike || tr.exempt {
				continue
			}
			if tr.unbound != nil { // bound and judged on the bound tokens
				add(at+1+i, 2, "%v: `%s`", tr.unbound, strings.TrimSpace(l))
			}
			if _, _, incident := arrowBeforeAbsenceIn(l); !tr.notation && !incident {
				add(at+1+i, 2, "text marker on grammar tokens: mark its kind: `%s`", strings.TrimSpace(l))
			}
		}
	case tag == "cep" || strings.HasPrefix(tag, "cep-"):
		kind := kindProgram
		if k, ok := strings.CutPrefix(tag, "cep-"); ok {
			kind = fragmentKind(k)
		}
		if !knownKind(kind) {
			add(at, 2, "unknown kind %s: fence tag %s", kind, tag)
			return
		}
		if err := parseFragment(kind, strings.Join(body, "\n")); err != nil {
			line := at + 1
			if e, ok := errors.AsType[*fragError](err); ok && e.pos.Line > 0 {
				line = at + e.pos.Line
			}
			add(line, 1, "%v", err)
		}
	default:
		add(at, 2, "unknown fence tag %s", tag)
	}
}

// formatFaults gives one fault per line — file:line: and its findings in precedence order — and each file-level
// finding as file: and its text.
func formatFaults(file string, faults []fault) []string {
	slices.SortStableFunc(faults, func(a, b fault) int {
		if a.line != b.line {
			return a.line - b.line
		}
		return a.prec - b.prec
	})
	var out []string
	for i := 0; i < len(faults); {
		f := faults[i]
		if f.line == 0 {
			out = append(out, file+": "+f.text)
			i++
			continue
		}
		var texts []string
		j := i
		for ; j < len(faults) && faults[j].line == f.line; j++ {
			if !slices.Contains(texts, faults[j].text) {
				texts = append(texts, faults[j].text)
			}
		}
		out = append(out, fmt.Sprintf("%s:%d: %s", file, f.line, strings.Join(texts, "; ")))
		i = j
	}
	return out
}

// hasFault: some fault begins with at — "file:line:" (the colon, so line 1 is not line 12), or "file:" for any
// line — and holds sub ("" for any); sub may list alternatives split by " | ". Faults are "file:line: text".
func hasFault(faults []string, at, sub string) bool {
	for _, f := range faults {
		if !strings.HasPrefix(f, at) {
			continue
		}
		if sub == "" {
			return true
		}
		for _, alt := range strings.Split(sub, " | ") {
			if strings.Contains(f, alt) {
				return true
			}
		}
	}
	return false
}
