package p_test

import (
	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"

	"example.com/m/p"
)

type definition struct{ lexer.Definition }

func (definition) Symbols() map[string]lexer.TokenType { return p.Extra }

type grammar struct {
	Name string `parser:"@Extra"`
}

var parser = participle.MustBuild[grammar](participle.Lexer(definition{Definition: p.Definition{}}))
