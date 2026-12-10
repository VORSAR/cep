package parser_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/parser"
)

// corpus is every corpus file pattern; corpusFiles (corpus_helpers_test.go) globs them.
var corpus = []string{
	filepath.Join("..", "..", "docs", "language", "examples", "*.cep"),
	filepath.Join("..", "..", "docs", "language", "examples", "torture", "*.cep"),
	filepath.Join("..", "..", "docs", "language", "eval", "generated", "*.cep"),
	filepath.Join("..", "..", "docs", "language", "eval", "generated", "torture", "*.cep"),
	filepath.Join("..", "..", "docs", "language", "eval", "generated", "rev5", "*.cep"), // SPEC rev 5's grouped-key evaluation
}

// TestTokensAndTriviaReproduceEveryCorpusFile: lexing and re-assembling every corpus file from its
// tokens plus trivia gives the file back byte for byte, comments and all.
func TestTokensAndTriviaReproduceEveryCorpusFile(t *testing.T) {
	for _, path := range corpusFiles(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := strings.TrimPrefix(string(data), "\xEF\xBB\xBF")
		r, err := parser.Parse(path, src)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if got := r.Reassemble(); got != src {
			t.Errorf("%s: the round trip changed the bytes", path)
		}
		comments := 0
		for _, tr := range r.Trivia {
			if strings.HasPrefix(tr.Value, "--") || strings.HasPrefix(tr.Value, "/*") {
				comments++
			}
		}
		if strings.Contains(src, "--") && comments == 0 {
			t.Errorf("%s: no comment was kept as trivia", path)
		}
	}
}
