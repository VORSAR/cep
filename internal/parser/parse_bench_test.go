package parser_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vorsar/cep/internal/parser"
)

// BenchmarkParseExamples parses every rule file of docs/language/examples once per iteration: what a deploy pays for
// reading its program, the count of its levels included.
func BenchmarkParseExamples(b *testing.B) {
	files, err := filepath.Glob(filepath.Join(corpusRoot, "examples", "*.cep"))
	if err != nil || len(files) == 0 {
		b.Fatalf("no examples found: %v", err)
	}
	srcs := make([]string, len(files))
	size := 0
	for i, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		srcs[i] = string(data)
		size += len(data)
	}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		for i, src := range srcs {
			if _, err := parser.Parse(files[i], src); err != nil {
				b.Fatal(err)
			}
		}
	}
}
