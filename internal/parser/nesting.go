package parser

import (
	"bytes"
	"strconv"
	"strings"
)

// maxNesting is how many levels deep one statement may nest (SPEC §2.5): far more than a rule a person reads, and
// far less than any stack holds.
const maxNesting = 100

// tooDeep is the index of the first token that opens one level more than maxNesting, or -1. The grammar, the
// lowering, the checks and the compiled expressions all call themselves once per level, and a goroutine's stack that
// overflows ends the process, which nothing can recover from. So the levels are counted here first, in one loop over
// the tokens.
//
// open holds the levels open before the token at hand, outermost first, each as the first byte of the token that
// opened it: a bracket, the n of a `not`, or a minus sign.
func tooDeep(toks []Token) int {
	open := make([]byte, 0, maxNesting)
	var prev Token
	for i, t := range toks {
		opens := opensLevel(prev, t)
		open = bytes.TrimRight(open, endedBy(t, opens))
		switch t.Value {
		case ")", "]", "}":
			open = open[:max(len(open)-1, 0)]
		case ";": // no bracket reaches past its statement
			open = open[:0]
		}
		if opens {
			if len(open) == maxNesting {
				return i
			}
			open = append(open, t.Value[0])
		}
		prev = t
	}
	return -1
}

// opensLevel reports whether t, which stands straight after prev, opens a level: a bracket, a `not` in front of a
// condition, or a minus sign in front of a value. The `not` of `is not null` and of `not in`, and the minus sign of a
// subtraction, open none.
func opensLevel(prev, t Token) bool {
	switch t.Value {
	case "(", "[", "{":
		return true
	case "not":
		return prev.Value != "is" && !endsValue(prev)
	case "-":
		return !endsValue(prev)
	}
	return false
}

// endedBy is which of the innermost open levels end where t begins, as a cutset over tooDeep's open: a minus sign's
// value ends at the next operator, a `not`'s condition only at what can follow a whole condition. opens says that t
// opens a level itself.
func endedBy(t Token, opens bool) string {
	const none, minus, both = "", "-", "n-"
	switch t.Value {
	case "+", "-", "*", "/", "%", "==", "!=", ">=", "<=", ">", "<", "is", "in", "not":
		if opens {
			return none
		}
		return minus
	case ",", ";", "=", "@", "->", ")", "[", "]", "{", "}":
		return both
	case "raw", "timestamp":
		return none
	}
	switch {
	case t.Type != tokKeyword || endsValue(t):
		return none
	case strings.HasSuffix(t.Value, "_ci") || strings.HasSuffix(t.Value, "_cs"): // the text operators
		return minus
	}
	return both
}

// endsValue reports whether a value can end with t: a name, a literal, a unit or a closing bracket. The zero Token,
// which stands before a file's first one, ends none.
func endsValue(t Token) bool {
	switch {
	case t.Value == "":
		return false
	case t.Type == tokKeyword:
		return t.Value == "true" || t.Value == "false" || t.Value == "null" || unitMillis[t.Value] > 0
	}
	return strings.IndexByte("-(,;:.@=+*/%[{<>!", t.Value[0]) < 0
}

// nestingMessage names the token that opens the level too many.
func nestingMessage(t Token) string {
	return "this " + t.Value + " opens one level too many: a statement nests at most " + strconv.Itoa(maxNesting) +
		" levels deep"
}
