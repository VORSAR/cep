package p

import (
	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

// G is a grammar of one name.
type G struct {
	Name string `parser:"@Name"`
}

var rules = lexer.MustSimple([]lexer.SimpleRule{{Name: "Name", Pattern: "[a-z]+"}})

type onWindows struct{ lexer.Definition }

var platformMethod = participle.MustBuild[G](participle.Lexer(onWindows{Definition: rules}))
