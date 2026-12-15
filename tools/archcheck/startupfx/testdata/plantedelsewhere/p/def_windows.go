package p

import (
	"io"

	"github.com/alecthomas/participle/v2/lexer"
)

func (onWindows) Lex(string, io.Reader) (lexer.Lexer, error) {
	count++
	return nil, nil
}
