package p

import (
	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

// G is a grammar of one name.
type G struct {
	Name string `parser:"@Name"`
}

const pattern = "[a-z]+"

var rules = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: pattern}, {Name: "Space", Pattern: `\s`}})

type definition struct{ lexer.Definition }

// Symbols adds a token type to the rules'.
func (definition) Symbols() map[string]lexer.TokenType {
	symbols := map[string]lexer.TokenType{"Keyword": -9}
	for name, t := range rules.Symbols() {
		symbols[name] = t
	}
	return symbols
}

var grammar = participle.MustBuild[G](participle.Lexer(definition{Definition: rules}), participle.UseLookahead(2))

var lookahead = participle.UseLookahead(2)

var second = participle.MustBuild[G](participle.Lexer(rules), lookahead)
