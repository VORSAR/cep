package p

import (
	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

type grammar struct {
	Name string `parser:"@Name"`
}

var parser = participle.MustBuild[grammar](participle.Lexer(Definition{}))

// Extra is a variable another package's definition reads: this package has started before that one.
var Extra = map[string]lexer.TokenType{"Extra": -101}
