package parser_test

import (
	"path/filepath"
	"testing"
)

// minCorpusFiles is the corpus's file count (docs/language's examples, examples/torture, eval/generated,
// eval/generated/torture and eval/generated/rev5): fewer files means a corpus file was removed or moved out of those
// directories. A new file passes; a commit that removes one lowers the floor with it.
const minCorpusFiles = 45

// corpusFiles returns every file the corpus patterns match. It fails when a pattern matches no file, so a corpus
// directory moved or emptied is red whatever the other directories hold, and when the corpus holds fewer than
// minCorpusFiles files.
func corpusFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, pattern := range corpus {
		m, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(m) == 0 {
			t.Fatalf("no corpus files match %s", pattern)
		}
		files = append(files, m...)
	}
	if len(files) < minCorpusFiles {
		t.Fatalf("expected the corpus, found %d files", len(files))
	}
	return files
}
