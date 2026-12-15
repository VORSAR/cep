package p

import "github.com/alecthomas/participle/v2/lexer"

func (late) Symbols() map[string]lexer.TokenType {
	count++
	return nil
}
