package main

import (
	"fmt"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The leftover scan's kept entries (design note §2.8): which after-side occurrence each names, carried from the
// before side through the line diff, and the refusal of an entry that names none.

// netObjects are gate/nets.json's nets in file order; none when the file does not decode.
func netObjects(body []byte) []*jsonObject {
	top, msg := decodeMap(body)
	if msg != "" {
		return nil
	}
	var nets []*jsonObject
	for _, n := range top.listAt("nets") {
		if net, ok := n.(*jsonObject); ok {
			nets = append(nets, net)
		}
	}
	return nets
}

// keptNetOccurrence is the index of the kept entry naming the occurrence at at of a needle in a gate/nets.json
// value, -1 when none does: the entry's index-th whole-word occurrence of the spelling in the net's field at the
// before side, carried to the after side by word position. When the two values hold different numbers of words no
// entry names it (refused).
func keptNetOccurrence(seg leftoverSegment, nd leftoverNeedle, at int, beforeNets []byte, m *renameMap) int {
	if seg.net == "" || !slices.ContainsFunc(m.kept, func(k keptString) bool { return k.net == seg.net }) {
		return -1
	}
	beforeValue := netFieldValue(beforeNets, seg.net, seg.field)
	occurrences := wordOccurrences(beforeValue, nd.text)
	if len(splitWords(beforeValue)) != len(splitWords(seg.text)) {
		return -1
	}
	for i, k := range m.kept {
		if k.file == netsFile && k.net == seg.net && k.field == seg.field && k.index < len(occurrences) &&
			len(splitWords(beforeValue[:occurrences[k.index]])) == len(splitWords(seg.text[:at])) {
			return i
		}
	}
	return -1
}

// netFieldValue is a net's field in gate/nets.json's bytes, line breaks read as spaces; "" when absent.
func netFieldValue(body []byte, net, field string) string {
	for _, n := range netObjects(body) {
		if n.stringAt("id") == net {
			return strings.ReplaceAll(n.stringAt(field), "\n", " ")
		}
	}
	return ""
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

// keptSpan is the after-side byte range a kept entry's token must hold for the occurrence at span in the segment to
// be the entry's: the occurrence itself, or for a JSON string its whole token.
func (seg leftoverSegment) keptSpan(span byteRange) byteRange {
	if seg.jsonToken.end > 0 {
		return seg.jsonToken
	}
	return byteRange{seg.offset + span.start, seg.offset + span.end}
}

// keptRanges returns, for an after-side byte range, the index of the source kept entry naming the string token that
// holds it (-1 when none does), each entry's before line carried to the after side by keptLineMap and its token by
// keptToken.
func keptRanges(name string, before, after []byte, m *renameMap) func(byteRange) int {
	type keptRange struct {
		byteRange
		entry int
	}
	var ranges []keptRange
	var lineMap map[int]int
	for i, kept := range m.kept {
		if kept.file != name || name == netsFile {
			continue
		}
		if lineMap == nil {
			lineMap = keptLineMap(before, after)
		}
		afterLine, ok := lineMap[kept.line]
		if !ok {
			continue
		}
		b, a := stringTokensOnLine(name, before, kept.line), stringTokensOnLine(name, after, afterLine)
		if r, ok := keptToken(b, a, kept); ok {
			ranges = append(ranges, keptRange{r, i})
		}
	}
	return func(span byteRange) int {
		for _, r := range ranges {
			if r.start <= span.start && span.end <= r.end {
				return r.entry
			}
		}
		return -1
	}
}

// unmatchedKeptRefusals refuses each kept entry that named no occurrence of an old spelling: a stale entry must not
// pass silently.
func unmatchedKeptRefusals(m *renameMap, used map[int]bool) []string {
	var refused []string
	for i, k := range m.kept {
		switch {
		case used[i]:
		case k.file == netsFile:
			refused = append(refused, fmt.Sprintf("kept[%d]: matches no occurrence in net %s %s", i, k.net, k.field))
		default:
			refused = append(refused, fmt.Sprintf("kept[%d]: matches no occurrence of an old spelling at %s:%d", i,
				k.file, k.line))
		}
	}
	return refused
}

// keptFrameRefusals refuses each kept entry whose text holds a stack frame (stackFrameIn), a call's or a creator
// line's, of a function or method the map renames, of a closure or wrapper inside one, or of any method of a type it
// renames, or of a closure or wrapper inside one: a test matching the string against goroutine stacks reads the old
// name at run time, which no scan of the after side sees, so keeping it would leave the test matching a frame no
// goroutine prints.
func keptFrameRefusals(m *renameMap, targets []target) []string {
	var refused []string
	for i, k := range m.kept {
		for _, tg := range targets {
			g := m.goNames[tg.entry]
			stems, anyMethod := goFrameStems(tg.obj, g.path)
			for _, stem := range stems {
				if frame := stackFrameIn(k.text, stem, anyMethod); frame != "" {
					refused = append(refused, fmt.Sprintf("kept[%d]: %s holds the stack frame %s of the renamed %s.%s; "+
						"a goroutine stack read at run time prints the new name: list the string as a literal instead", i,
						k.text, frame, g.pkg, g.object))
					break
				}
			}
		}
	}
	return refused
}

// goFrameStems are the texts a goroutine stack prints before a frame's "(" for an object the map renames: a method
// T.m's (*T).m and .T.m, whatever its receiver; a package-level function f's <the last element of its package
// path>.f, and main.f in a main package (a frame spells the package's whole path, or main); a type T's (*T). and .T.,
// each followed by any method's name (anyMethod); none for another object or a local.
func goFrameStems(obj types.Object, p objectPath) (stems []string, anyMethod bool) {
	if p.hasLocal {
		return nil, false
	}
	switch o := obj.(type) {
	case *types.TypeName:
		return []string{"(*" + o.Name() + ").", "." + o.Name() + "."}, true
	case *types.Func:
		if len(p.scope) == 2 {
			typ, method := p.scope[0], p.scope[1]
			return []string{"(*" + typ + ")." + method, "." + typ + "." + method}, false
		}
		if o.Pkg().Name() == "main" {
			return []string{path.Base(o.Pkg().Path()) + "." + o.Name(), "main." + o.Name()}, false
		}
		return []string{path.Base(o.Pkg().Path()) + "." + o.Name()}, false
	}
	return nil, false
}

// stackFrameIn is the first stack frame text holds for a stem (goFrameStems), its text from the stem's start
// (frameAt); "" when it holds none.
func stackFrameIn(text, stem string, anyMethod bool) string {
	for from := 0; ; {
		at := strings.Index(text[from:], stem)
		if at < 0 {
			return ""
		}
		if frame := frameAt(text, from+at, len(stem), anyMethod); frame != "" {
			return frame
		}
		from += at + 1
	}
}

// creatorLine is what a goroutine stack prints before the frame name of the function that created the goroutine, the
// whole package path first, then " in goroutine <N>" (runtime/traceback.go, printcreatedby1).
const creatorLine = "created by "

// frameAt is the stack frame at start in text, a stem of stemLen bytes there: the stem, a method's name after it when
// anyMethod, the compiler's closure and wrapper suffixes (closureSuffixLen), then either the call's "(" (returned
// with it) or, after a creator line and a package path (packagePathRune), the name's end (frameNameEnds); "" when
// neither.
func frameAt(text string, start, stemLen int, anyMethod bool) string {
	end := start + stemLen
	if anyMethod {
		name := identifierLen(text[end:])
		if name == 0 {
			return ""
		}
		end += name
	}
	end += closureSuffixLen(text[end:])
	switch {
	case strings.HasPrefix(text[end:], "("):
		return text[start:end] + "("
	case strings.HasSuffix(strings.TrimRightFunc(text[:start], packagePathRune), creatorLine) &&
		frameNameEnds(text[end:]):
		return text[start:end]
	}
	return ""
}

// packagePathRune reports whether r can be part of a package path as a frame prints it: a letter, a digit, or one of
// "_./-~+%" (an escaped byte prints as %xx).
func packagePathRune(r rune) bool {
	return identifierRune(r) || strings.ContainsRune("./-~+%", r)
}

// frameNameEnds reports whether a frame name ends where rest starts: rest is empty or starts with a byte that cannot
// go on with the name, an identifier's or a "." before one (p.fx and p.f.x are other names than p.f).
func frameNameEnds(rest string) bool {
	return strings.IndexFunc(strings.TrimPrefix(rest, "."), identifierRune) != 0
}

// identifierRune reports whether r can be part of a Go identifier: a letter, a digit or "_".
func identifierRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// identifierLen is the length of the Go identifier at the start of s; 0 when s does not start with one.
func identifierLen(s string) int {
	for i, r := range s {
		if !unicode.IsLetter(r) && r != '_' && (i == 0 || !unicode.IsDigit(r)) {
			return i
		}
	}
	return len(s)
}

// closureSuffixLen is the length of the suffixes at the start of s that the compiler gives the functions it generates
// inside a function (cmd/compile/internal/ir/func.go, closureName): a closure's .func<N>, or .<N> inside a closure or
// an inlined body; a go statement's wrapper .gowrap<N>; a defer statement's .deferwrap<N>; the body of a range over a
// function -range<N>; and a method value's wrapper -fm (cmd/compile/internal/walk/closure.go, methodValueWrapper).
func closureSuffixLen(s string) int {
	n := 0
	for {
		if rest, ok := strings.CutPrefix(s[n:], "-fm"); ok {
			return len(s) - len(rest)
		}
		element := 0
		for _, prefix := range []string{".func", ".gowrap", ".deferwrap", "-range", "."} {
			if rest, ok := strings.CutPrefix(s[n:], prefix); ok {
				if digits := len(rest) - len(strings.TrimLeft(rest, "0123456789")); digits > 0 {
					element = len(prefix) + digits
					break
				}
			}
		}
		if element == 0 {
			return n
		}
		n += element
	}
}

// keptToken is the after-side span of the token a kept entry names: the index-th string token equal to its text on
// the before line, at the same position among the after line's string tokens; when the lines hold different numbers
// of string tokens, or that token's text changed, the entry names nothing (the occurrence is refused).
func keptToken(b, a []leftoverToken, kept keptString) (byteRange, bool) {
	seen := 0
	for i, tok := range b {
		if tok.text != kept.text {
			continue
		}
		if seen == kept.index {
			if len(a) != len(b) || a[i].text != kept.text {
				return byteRange{}, false
			}
			return byteRange{a[i].offset, a[i].offset + len(a[i].text)}, true
		}
		seen++
	}
	return byteRange{}, false
}

// stringTokensOnLine lists the string tokens on a 1-based line: Go STRING tokens or Python string tokens starting
// there (their whole text, on as many lines as it has), else the line's quoted spans (textLineParts).
func stringTokensOnLine(name string, body []byte, line int) []leftoverToken {
	switch {
	case strings.HasSuffix(name, ".go"):
		return slices.DeleteFunc(goTokens(body), func(tok leftoverToken) bool {
			return tok.kind != token.STRING || tok.line != line
		})
	case strings.HasSuffix(name, ".py"):
		return pythonTokensOnLine(body, line)
	}
	lines := strings.Split(string(body), "\n")
	if line < 1 || line > len(lines) {
		return nil
	}
	var toks []leftoverToken
	start := len(strings.Join(lines[:line-1], "\n")) + min(line-1, 1)
	_, spans := textLineParts(lines[line-1])
	for _, s := range spans {
		toks = append(toks, leftoverToken{kind: token.STRING, text: lines[line-1][s.start:s.end], offset: start + s.start})
	}
	return toks
}

// pythonTokensOnLine lists a Python file's string tokens starting on a 1-based line.
func pythonTokensOnLine(body []byte, line int) []leftoverToken {
	var toks []leftoverToken
	for _, str := range pythonStringTokens(body) {
		if str.line == line {
			toks = append(toks, leftoverToken{kind: token.STRING, text: str.text, offset: str.offset, line: line})
		}
	}
	return toks
}

// keptLineMap maps a 1-based before line to its after line: the lines a longest common subsequence of the two
// files' lines keeps, and inside each changed block of equal length on both sides its lines in order.
func keptLineMap(before, after []byte) map[int]int {
	b, a := strings.Split(string(before), "\n"), strings.Split(string(after), "\n")
	lines := map[int]int{}
	prevB, prevA := -1, -1
	for _, p := range append(linePairs(b, a), [2]int{len(b), len(a)}) {
		if gap := p[0] - prevB - 1; gap == p[1]-prevA-1 {
			for k := 1; k <= gap; k++ {
				lines[prevB+k+1] = prevA + k + 1
			}
		}
		if p[0] < len(b) {
			lines[p[0]+1] = p[1] + 1
		}
		prevB, prevA = p[0], p[1]
	}
	return lines
}

// linePairs is a longest common subsequence of the lines b and a as (before, after) index pairs: their common first
// and last lines, and commonLinePairs' between them.
func linePairs(b, a []string) [][2]int {
	pre := 0
	for pre < len(b) && pre < len(a) && b[pre] == a[pre] {
		pre++
	}
	suf := 0
	for suf < len(b)-pre && suf < len(a)-pre && b[len(b)-1-suf] == a[len(a)-1-suf] {
		suf++
	}
	var pairs [][2]int
	for i := range pre {
		pairs = append(pairs, [2]int{i, i})
	}
	pairs = append(pairs, commonLinePairs(b[pre:len(b)-suf], a[pre:len(a)-suf], pre)...)
	for k := suf; k > 0; k-- {
		pairs = append(pairs, [2]int{len(b) - k, len(a) - k})
	}
	return pairs
}

// commonLinePairs is a longest common subsequence of b and a as (before, after) index pairs, offset by base.
func commonLinePairs(b, a []string, base int) [][2]int {
	width := len(a) + 1
	table := make([]int32, (len(b)+1)*width)
	for i := len(b) - 1; i >= 0; i-- {
		for j := len(a) - 1; j >= 0; j-- {
			if b[i] == a[j] {
				table[i*width+j] = table[(i+1)*width+j+1] + 1
			} else {
				table[i*width+j] = max(table[(i+1)*width+j], table[i*width+j+1])
			}
		}
	}
	var pairs [][2]int
	for i, j := 0, 0; i < len(b) && j < len(a); {
		switch {
		case b[i] == a[j]:
			pairs = append(pairs, [2]int{base + i, base + j})
			i, j = i+1, j+1
		case table[(i+1)*width+j] >= table[i*width+j+1]:
			i++
		default:
			j++
		}
	}
	return pairs
}
