package main

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// The leftover scan's needle kinds (design note §2.10), printed in a refusal's parentheses.
const (
	leftoverQualified   = "qualified"   // a qualified spelling or an old path: every tracked text file
	leftoverString      = "string"      // the bare old spelling: the fixed set's strings only
	leftoverDistinctive = "distinctive" // a distinctive bare old spelling: whole word anywhere
)

// leftoverNeedle is one spelling the leftover scan searches the after side for.
type leftoverNeedle struct {
	text string
	kind string
	// localFile is a #local's enclosing declaration's file, where its bare spelling is searched besides the fixed set.
	localFile string
	// onlyIn, when not nil, is searched instead of the fixed set: a package move's bare spelling, in the scan list.
	onlyIn map[string]bool
	// movedFrom is a moved file's old path when the needle is its old base name (baseNameForm): every file's strings.
	movedFrom string
	newBase   string // a pattern or fragment needle's moved file's new base name
}

// leftoverNeedles builds each mapped Go object's needles (§2.10's table): its qualified spellings, its bare old
// spelling (distinctive or scoped, judged on the before side: before type-checked, beforeSide its files and module),
// each moved file's old path and each moved package's old path forms. report holds "distinctive: <old>" or
// "scoped: <old> (<n> other declarations)" per entry. linkedIDs are the objectIDs of the objects linked to a mapped
// one; an identifier resolving to one counts as the object's own.
func leftoverNeedles(before *typeCheckedSide, beforeSide side, m *renameMap, targets []target,
	linkedIDs map[string]bool) (needles []leftoverNeedle, report []string) {
	own := maps.Clone(linkedIDs)
	if own == nil {
		own = map[string]bool{}
	}
	for _, tg := range targets {
		own[tg.id] = true
	}
	for _, tg := range targets {
		g := m.goNames[tg.entry]
		old := g.path.lastName()
		for _, q := range qualifiedSpellings(tg.obj, g.path) {
			needles = append(needles, leftoverNeedle{text: q, kind: leftoverQualified})
		}
		others := otherDeclarations(before, beforeSide.files, old, own)
		bare := leftoverNeedle{text: old, kind: leftoverString}
		if g.path.hasLocal {
			_, bare.localFile = findFuncDecl(before.files, before.unitsOf(g.pkg), g.path.scope)
		}
		if others == 0 {
			bare.kind = leftoverDistinctive
			report = append(report, "distinctive: "+old)
		} else {
			report = append(report, fmt.Sprintf("scoped: %s (%d other declarations)", old, others))
		}
		needles = append(needles, bare)
	}
	for _, form := range movePathForms(beforeSide.module, m) {
		needles = append(needles, form.needle)
	}
	return needles, report
}

// movePathForm is one old path form the leftover scan searches for a files or packages move, as its needle, with the
// move's new form.
type movePathForm struct {
	needle leftoverNeedle
	to     string
}

// movePathForms are the old path forms of the map's moves with their new forms, in map order: each moved file's old
// path, then each moved package's <module>/<from>, ./<from> and <from>/ (module the before side's), all qualified, and
// its bare <from>, searched only in the map's scan list (it may spell another package too, as io does).
func movePathForms(module string, m *renameMap) []movePathForm {
	var forms []movePathForm
	qualified := func(from, to string) movePathForm {
		return movePathForm{needle: leftoverNeedle{text: from, kind: leftoverQualified}, to: to}
	}
	for _, move := range m.files {
		forms = append(forms, qualified(move.from, move.to))
		if base, ok := baseNameForm(move); ok {
			forms = append(forms, base)
		}
		if stem, ok := stemForm(move); ok {
			forms = append(forms, stem)
		}
		if pattern, ok := patternForm(move); ok {
			forms = append(forms, pattern)
		}
		forms = append(forms, fragmentForms(move)...)
	}
	for _, move := range m.packages {
		forms = append(forms, qualified(module+"/"+move.from, module+"/"+move.to),
			qualified("./"+move.from, "./"+move.to), qualified(move.from+"/", move.to+"/"), movePathForm{to: move.to,
				needle: leftoverNeedle{text: move.from, kind: leftoverString, onlyIn: scanList(m)}})
	}
	return forms
}

// qualifiedSpellings are a package-level object's <pkgname>.<Name>, a member's <Type>.<Member> and
// <pkgname>.<Type>.<Member>, and a method's (*<Type>).<M>, *<Type>) <M>( and <Type>) <M>(; a local has none.
func qualifiedSpellings(obj types.Object, p objectPath) []string {
	if p.hasLocal {
		return nil
	}
	scoped := strings.Join(p.scope, ".")
	spellings := []string{obj.Pkg().Name() + "." + scoped}
	if len(p.scope) == 1 {
		return spellings
	}
	spellings = append(spellings, scoped)
	if _, isMethod := obj.(*types.Func); isMethod && len(p.scope) == 2 {
		typ, method := p.scope[0], p.scope[1]
		spellings = append(spellings, "(*"+typ+")."+method, "*"+typ+") "+method+"(", typ+") "+method+"(")
	}
	return spellings
}

// otherDeclarations counts the declarations other than own's objects that share the spelling old at the before
// side: each other object an identifier of a type-checked Go file resolves to (a package clause counts as its
// directory's package); each Go file no unit compiles, and each Python file, holding the spelling as an identifier
// token counts once (neither is resolved here: Go cannot resolve Python).
func otherDeclarations(before *typeCheckedSide, beforeFiles map[string][]byte, old string, own map[string]bool) int {
	others := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(before.files)) {
		typedOtherDeclarations(before, name, old, own, others)
	}
	isIdent := func(tok leftoverToken) bool { return tok.kind == token.IDENT && tok.text == old }
	for name, body := range beforeFiles {
		_, typeChecked := before.files[name]
		goUntyped := strings.HasSuffix(name, ".go") && !typeChecked && slices.ContainsFunc(goTokens(body), isIdent)
		if goUntyped || strings.HasSuffix(name, ".py") && pythonHasIdentifier(body, old) {
			others["file "+name] = true
		}
	}
	return len(others)
}

// typedOtherDeclarations adds to others each declaration other than own's objects that an identifier spelled old in
// the type-checked Go file name resolves to: its objectID, its directory's package for the package clause.
func typedOtherDeclarations(before *typeCheckedSide, name, old string, own, others map[string]bool) {
	f, info := before.files[name], before.typeInfoOfFile(name)
	ast.Inspect(f, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || id.Name != old {
			return true
		}
		obj := info.Defs[id]
		if obj == nil {
			obj = info.Uses[id]
		}
		switch {
		case id == f.Name:
			others["package "+path.Dir(name)] = true
		case obj == nil:
			others["unresolved "+before.fset.Position(id.Pos()).String()] = true
		case !own[before.objectID(originOf(obj))]:
			others[before.objectID(originOf(obj))] = true
		}
		return true
	})
}

// originOf is a field's or method's generic origin; any other object itself.
func originOf(obj types.Object) types.Object {
	switch o := obj.(type) {
	case *types.Var:
		return o.Origin()
	case *types.Func:
		return o.Origin()
	}
	return obj
}

// leftoverSegment is one searchable piece of an after-side file: a Go STRING token, a JSON string, a Python string
// constant or the text between two, a line's code before a '#' comment or that comment, or a whole Markdown file.
type leftoverSegment struct {
	text   string
	offset int  // the segment's byte offset in the file
	bare   bool // the bare (string) needle may match here: a string value, a text line's code; no key, no import path
	net    string
	field  string // the gate/nets.json net and field a value belongs to
}

// scanLeftovers searches every after-side file for the needles (design note §2.10). fixedSet holds the repo paths
// the bare spelling is searched in, a net as "gate/nets.json#<id>". An occurrence that a kept entry names is not a
// hit, nor one lying inside another needle's hit (the value-receiver form inside the pointer form); a hit in a
// checked file is "checked <path>:<line>: <old>"; every other hit is refused as "leftover <path>:<line>: "<old>"
// (<kind>)", then each kept entry that named no occurrence (unmatchedKeptRefusals). A Go comment is never searched
// (P5 reviews it); a '#' comment of any other text file is searched by the qualified and distinctive needles, never
// by the bare one.
func scanLeftovers(before, after map[string][]byte, fixedSet map[string]bool, needles []leftoverNeedle,
	m *renameMap) (refused, checked []string) {
	used := map[int]bool{}
	for _, name := range slices.Sorted(maps.Keys(after)) {
		body := after[name]
		if bytes.IndexByte(body, 0) >= 0 {
			continue // not a text file
		}
		file := leftoverFile{name: name, before: before[name], fixedSet: fixedSet, m: m, used: used,
			exempt: keptRanges(name, before[name], body, m)}
		for _, seg := range leftoverSegments(name, body) {
			for _, h := range outermostHits(file.hits(seg, needles)) {
				line := 1 + bytes.Count(body[:seg.offset], []byte("\n")) + strings.Count(seg.text[:h.start], "\n")
				if slices.Contains(m.checked, name) {
					checked = append(checked, fmt.Sprintf("checked %s:%d: %s", name, line, h.text))
				} else {
					refused = append(refused, fmt.Sprintf("leftover %s:%d: %q (%s)", name, line, h.text, h.needle.kind))
				}
			}
		}
	}
	refused = append(slices.Compact(refused), unmatchedKeptRefusals(m, used)...)
	return refused, slices.Compact(checked)
}

// leftoverFile is one after-side file under the scan: its path, its before bytes, and its kept exemptions.
type leftoverFile struct {
	name     string
	before   []byte
	fixedSet map[string]bool
	m        *renameMap
	exempt   func(offset int) int // the source kept entry naming the token at this after-side offset; -1 when none
	used     map[int]bool         // the kept entries that named an occurrence
}

// hits are the needles' occurrences in one segment of the file that no kept entry names; an occurrence of any needle
// a kept entry names marks that entry used.
func (f leftoverFile) hits(seg leftoverSegment, needles []leftoverNeedle) []leftoverHit {
	var hits []leftoverHit
	for _, nd := range needles {
		applies := needleApplies(nd, seg, f.name, f.fixedSet)
		for _, span := range f.spans(seg.text, nd) {
			kept := keptNetOccurrence(seg, nd, span.start, f.before, f.m)
			if kept < 0 {
				kept = f.exempt(seg.offset + span.start)
			}
			switch {
			case kept >= 0:
				f.used[kept] = true
			case applies:
				hits = append(hits, leftoverHit{start: span.start, end: span.end, needle: nd,
					text: seg.text[span.start:span.end]})
			}
		}
	}
	return hits
}

// leftoverHit is one needle's occurrence in a segment, start and end its byte offsets there, text what it spans.
type leftoverHit struct {
	start, end int
	needle     leftoverNeedle
	text       string
}

// outermostHits orders a segment's hits by offset and drops each hit lying inside another one.
func outermostHits(hits []leftoverHit) []leftoverHit {
	slices.SortStableFunc(hits, func(x, y leftoverHit) int {
		if x.start != y.start {
			return x.start - y.start
		}
		return y.end - x.end
	})
	var outer []leftoverHit
	for _, h := range hits {
		if !slices.ContainsFunc(outer, func(o leftoverHit) bool { return o.start <= h.start && h.end <= o.end }) {
			outer = append(outer, h)
		}
	}
	return outer
}

// needleApplies says whether a needle is searched in a segment: qualified and distinctive needles everywhere, the
// bare spelling only where seg.bare holds in the fixed set (or a #local's own file, or the needle's onlyIn).
func needleApplies(nd leftoverNeedle, seg leftoverSegment, name string, fixedSet map[string]bool) bool {
	if nd.kind != leftoverString && nd.movedFrom == "" {
		return true
	}
	if !seg.bare || nd.movedFrom != "" {
		return seg.bare
	}
	if nd.onlyIn != nil {
		fixedSet = nd.onlyIn
	}
	if seg.net != "" {
		return fixedSet[netsFile+"#"+seg.net]
	}
	return fixedSet[name] || nd.localFile == name
}

// leftoverSegments splits an after-side file by its kind: Go STRING tokens (an import path not bare; a Go comment is
// never a segment); a JSON file's strings (keys not bare; gate/nets.json's values carry their net and field); a
// Markdown file whole (not bare); a Python file's string constants (bare) and the text between them (not bare,
// pythonSegments); any other text file by its lines (textLineSegments).
func leftoverSegments(name string, body []byte) []leftoverSegment {
	var segs []leftoverSegment
	switch {
	case strings.HasSuffix(name, ".go"):
		for _, tok := range goTokens(body) {
			if tok.kind == token.STRING {
				segs = append(segs, leftoverSegment{text: tok.text, offset: tok.offset, bare: !tok.importPath})
			}
		}
	case strings.HasSuffix(name, ".json"):
		segs = jsonSegments(name, body)
	case strings.HasSuffix(name, ".md"):
		segs = append(segs, leftoverSegment{text: string(body)})
	case strings.HasSuffix(name, ".py"):
		segs = pythonSegments(body)
	default:
		segs = textLineSegments(body)
	}
	return segs
}

// textLineSegments splits a text file line by line: each line's code before a '#' comment (bare) and the comment (not
// bare).
func textLineSegments(body []byte) []leftoverSegment {
	var segs []leftoverSegment
	offset := 0
	for line := range strings.SplitSeq(string(body), "\n") {
		// the bare needle searches only the code before a '#' comment; the qualified and distinctive needles
		// search the comment too (a '#' comment naming an old object is a stale reference). No needle holds a
		// '#', so no occurrence straddles the two segments.
		code, _ := textLineParts(line)
		segs = append(segs, leftoverSegment{text: code, offset: offset, bare: true})
		if len(code) < len(line) {
			segs = append(segs, leftoverSegment{text: line[len(code):], offset: offset + len(code)})
		}
		offset += len(line) + 1
	}
	return segs
}

// jsonSegments lists a JSON file's string tokens; in gate/nets.json a value under /nets/<i>/<field> carries the
// net's id and the field. A file that does not decode gives none.
func jsonSegments(name string, body []byte) []leftoverSegment {
	var nets []*jsonObject
	if name == netsFile {
		nets = netObjects(body)
	}
	var segs []leftoverSegment
	dec := jsontext.NewDecoder(bytes.NewReader(body), jsontext.AllowDuplicateNames(true))
	for {
		tok, err := dec.ReadToken()
		if err != nil {
			return segs
		}
		if tok.Kind() != '"' {
			continue
		}
		kind, length := dec.StackIndex(dec.StackDepth())
		seg := leftoverSegment{text: tok.String(), offset: int(dec.InputOffset()), bare: kind != '{' || length%2 == 0}
		if seg.bare {
			seg.net, seg.field = netField(string(dec.StackPointer()), nets)
		}
		// a JSON string holds no raw line break: the token ends on the line it starts on, so the offset of its end
		// gives its line; the occurrence offsets inside a decoded value are not file offsets
		seg.offset = bytes.LastIndexByte(body[:seg.offset], '\n') + 1
		seg.text = strings.ReplaceAll(seg.text, "\n", " ")
		segs = append(segs, seg)
	}
}

// netField is the net id and field a JSON pointer /nets/<i>/<field> names among nets; "" for any other pointer.
func netField(pointer string, nets []*jsonObject) (net, field string) {
	parts := strings.Split(pointer, "/")
	if len(parts) != 4 || parts[1] != "nets" {
		return "", ""
	}
	if i, err := strconv.Atoi(parts[2]); err == nil && i < len(nets) {
		return nets[i].stringAt("id"), parts[3]
	}
	return "", ""
}

// leftoverToken is a token with its byte offset in its file.
type leftoverToken struct {
	kind       token.Token
	text       string
	offset     int
	line       int
	importPath bool // a STRING token naming an import's path
}

// goTokens scans a Go file (comments skipped); a STRING token of an import declaration is marked importPath.
func goTokens(body []byte) []leftoverToken {
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(body))
	var s scanner.Scanner
	s.Init(file, body, nil, 0)
	var toks []leftoverToken
	state := outsideImport
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return toks
		}
		var isPath bool
		state, isPath = nextImportState(state, tok)
		toks = append(toks, leftoverToken{kind: tok, text: lit, offset: file.Offset(pos), line: file.Line(pos),
			importPath: isPath})
	}
}

// Where goTokens is relative to an import declaration.
const (
	outsideImport = iota // not in an import declaration
	oneImportSpec        // after the import keyword, before its one spec's path or a '('
	importGroup          // inside import ( … )
)

// nextImportState is the import state after tok, and whether tok is an import's path.
func nextImportState(state int, tok token.Token) (int, bool) {
	switch {
	case tok == token.IMPORT:
		return oneImportSpec, false
	case state == oneImportSpec && tok == token.LPAREN:
		return importGroup, false
	case state == importGroup && tok == token.RPAREN:
		return outsideImport, false
	case state == oneImportSpec && tok == token.STRING:
		return outsideImport, true
	}
	return state, state == importGroup && tok == token.STRING
}

// textLineParts splits a line of a non-Go text file: its code before a '#' that is outside quotes (a conservative
// approximation of Python's, YAML's and shell's comments: a '#' inside a triple-quoted string spanning lines ends the
// code early, which only hides text from the bare needle), and the quoted spans in that code, quotes included.
func textLineParts(line string) (code string, spans []byteRange) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '#':
			return line[:i], spans
		case '"', '\'':
			end := closingQuote(line, i)
			spans = append(spans, byteRange{i, end})
			i = end - 1
		}
	}
	return line, spans
}

// closingQuote is the offset just past the quote closing the one at start, a backslash escaping the byte after it;
// the line's length when the quote stays open.
func closingQuote(line string, start int) int {
	for i := start + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case line[start]:
			return i + 1
		}
	}
	return len(line)
}

// isWordByte is a byte of a whole word: [A-Za-z0-9_].
func isWordByte(c byte) bool { return isIdentifierStartByte(c) || isASCIIDigit(c) }

// wordOccurrences are the offsets of needle in s as a whole word: an end of needle that is a word byte must not
// touch another word byte in s.
func wordOccurrences(s, needle string) []int {
	var at []int
	for i := 0; i <= len(s)-len(needle); {
		j := strings.Index(s[i:], needle)
		if j < 0 {
			break
		}
		j += i
		end := j + len(needle)
		startOK := !isWordByte(needle[0]) || j == 0 || !isWordByte(s[j-1])
		endOK := !isWordByte(needle[len(needle)-1]) || end == len(s) || !isWordByte(s[end])
		if startOK && endOK {
			at = append(at, j)
		}
		i = j + 1
	}
	return at
}

// splitWords returns the maximal runs of word bytes in s.
func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r > 0x7f || !isWordByte(byte(r)) })
}
