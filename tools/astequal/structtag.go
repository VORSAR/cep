package main

import (
	"strconv"
	"strings"
)

// lookupStructTag returns the value tag holds for key, and whether it holds one, by the rules of the standard
// library's reflect.StructTag.Lookup: space-separated key:"quoted value" pairs, the first pair for key wins, and
// the scan stops at the first malformed pair or a value strconv.Unquote refuses. The proof keeps its own copy so
// that it imports no reflective package itself.
func lookupStructTag(tag, key string) (string, bool) {
	for {
		name, quoted, rest, ok := nextStructTagPair(tag)
		if !ok {
			return "", false
		}
		if name == key {
			value, err := strconv.Unquote(quoted)
			if err != nil {
				return "", false
			}
			return value, true
		}
		tag = rest
	}
}

// nextStructTagPair splits the first key:"quoted value" pair off tag after its leading spaces, returning the key,
// the quoted value with its quotes, and the rest of tag; ok is false when tag holds no further well-formed pair.
func nextStructTagPair(tag string) (name, quoted, rest string, ok bool) {
	tag = strings.TrimLeft(tag, " ")
	i := structTagKeyLength(tag)
	if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
		return "", "", "", false
	}
	name, tag = tag[:i], tag[i+1:]
	end := closingQuoteIndex(tag)
	if end >= len(tag) {
		return "", "", "", false
	}
	return name, tag[:end+1], tag[end+1:], true
}

// structTagKeyLength returns how many leading bytes of tag form a key: bytes above space other than a colon, a
// quote or DEL.
func structTagKeyLength(tag string) int {
	i := 0
	for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
		i++
	}
	return i
}

// closingQuoteIndex returns the index of the quote that closes the quoted string tag opens, a backslash escaping
// the byte after it, or len(tag) or more when no quote closes it.
func closingQuoteIndex(tag string) int {
	i := 1
	for i < len(tag) && tag[i] != '"' {
		if tag[i] == '\\' {
			i++
		}
		i++
	}
	return i
}
