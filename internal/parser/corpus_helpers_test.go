package parser_test

import (
	"path/filepath"
	"testing"
)

// minCorpusFiles is the corpus's file count when the floor was set: fewer files means a corpus directory moved
// or emptied.
const minCorpusFiles = 21

func corpusFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, pattern := range corpus {
		m, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) < minCorpusFiles {
		t.Fatalf("expected the corpus, found %d files", len(files))
	}
	return files
}
