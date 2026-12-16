// Package p declares a lexer definition whose method reads a variable of a file no test build reorders.
package p

import "github.com/alecthomas/participle/v2/lexer"

var rules = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: "[a-z]+"}})

// Definition is the rules with a token type of its own.
type Definition struct{ lexer.Definition }

// Symbols are the rules' token types and Keyword.
func (Definition) Symbols() map[string]lexer.TokenType {
	symbols := map[string]lexer.TokenType{"Keyword": -100}
	for name, t := range rules.Symbols() {
		symbols[name] = t
	}
	return symbols
}
