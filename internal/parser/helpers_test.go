package parser

// Helpers the package's lexer and join-pragma tests share.

// tokenShapes renders each token as its type name and its text, "Type:Value".
func tokenShapes(toks []Token) []string {
	out := make([]string, 0, len(toks))
	for _, t := range toks {
		out = append(out, tokenTypeName(t.Type)+":"+t.Value)
	}
	return out
}
