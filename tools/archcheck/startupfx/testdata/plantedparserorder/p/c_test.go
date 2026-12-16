package p

import (
	"io"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

type definition struct{}

func (definition) Symbols() map[string]lexer.TokenType { return symbols() }

func (definition) Lex(string, io.Reader) (lexer.Lexer, error) { return nil, nil }

func symbols() map[string]lexer.TokenType {
	all := map[string]lexer.TokenType{"EOF": lexer.EOF}
	for name, t := range extra {
		all[name] = t
	}
	return all
}

type grammar struct {
	Name string `parser:"@Name"`
}

var parser = participle.MustBuild[grammar](participle.Lexer(definition{}))

type direct struct{ lexer.Definition }

func (direct) Symbols() map[string]lexer.TokenType { return extra }

var embedding = participle.MustBuild[grammar](participle.Lexer(direct{Definition: rules}))

var rules = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: "[a-z]+"}})
