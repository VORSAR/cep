package p

import (
	"io"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

// G is a grammar of one name.
type G struct {
	Name string `parser:"@Name"`
}

var count int

func bump() int {
	count++
	return 2
}

var simple = []lexer.SimpleRule{{Name: "Name", Pattern: "[a-z]+"}}

var rules = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: "[a-z]+"}})

var ruleVariable = lexer.MustSimple(simple)

var pattern = "[a-z]+"

var patternVariable = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: pattern}})

type counting struct{ lexer.Definition }

func (counting) Symbols() map[string]lexer.TokenType {
	count++
	return nil
}

var effectfulMethod = participle.MustBuild[G](participle.Lexer(counting{Definition: rules}))

type pointerCounting struct{ lexer.Definition }

func (*pointerCounting) Symbols() map[string]lexer.TokenType {
	count++
	return nil
}

var effectfulPointerMethod = participle.MustBuild[G](participle.Lexer(&pointerCounting{Definition: rules}))

var definition lexer.Definition = rules

var definitionVariable = participle.MustBuild[G](participle.Lexer(definition))

var rebound = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: "[a-z]+"}})

func rebind() { rebound = nil }

var reboundDefinition = participle.MustBuild[G](participle.Lexer(rebound))

var mapped = participle.MustBuild[G](participle.Lexer(rules),
	participle.Map(func(t lexer.Token) (lexer.Token, error) {
		count++
		return t, nil
	}))

var effectfulArgument = participle.MustBuild[G](participle.Lexer(rules), participle.UseLookahead(bump()))

var ahead = 2

var lookaheadVariable = participle.MustBuild[G](participle.Lexer(rules), participle.UseLookahead(ahead))

var options = []participle.Option{participle.Lexer(rules)}

var optionVariables = participle.MustBuild[G](options...)

type named string

func (named) Symbols() map[string]lexer.TokenType {
	count++
	return nil
}

func (named) Lex(string, io.Reader) (lexer.Lexer, error) { return nil, nil }

var constantMethod = participle.MustBuild[G](participle.Lexer(named("x")))

type late struct{ lexer.Definition }

var testMethod = participle.MustBuild[G](participle.Lexer(late{Definition: rules}))
