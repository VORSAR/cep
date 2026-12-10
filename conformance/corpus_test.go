package conformance_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vorsar/cep"
)

// corpus is the language's valid corpus (SPEC's header: normative).
const corpus = "../docs/language/examples"

// wantCorpusFiles is every corpus file: the ten examples and the two torture files. A corpus file added or removed moves
// it (and the differential swap proof's pinned count).
const wantCorpusFiles = 12

// TestCorpus is the conformance runner: every corpus file deploys through the public API with its expect blocks
// passing, or is refused as not built yet with the construct its entry names. It never skips: the gate judges a skip
// red.
func TestCorpus(t *testing.T) {
	notBuilt := loadNotBuilt(t)
	files := corpusFiles(t)
	if len(files) != wantCorpusFiles {
		t.Fatalf("read %d corpus files under %s, want %d: %v", len(files), corpus, wantCorpusFiles, files)
	}
	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join(corpus, name))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // the ceiling: Deploy never waits
			defer cancel()
			r, err := cep.New(cep.Config{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := r.Close(ctx); err != nil {
					t.Errorf("Close: %v", err)
				}
			}()
			_, err = r.Deploy(ctx, name, string(src), cep.WithConnectors(corpusFactory{}))
			want, listed := notBuilt[name]
			switch {
			case listed && err == nil:
				t.Errorf("%s deploys: remove its notBuilt entry (%s, %s)", name, want.Construct, want.Sprint)
			case listed && !errors.Is(err, errors.ErrUnsupported):
				t.Errorf("%s: %v; want a not-built refusal (errors.ErrUnsupported) naming %q", name, err, want.Construct)
			case listed && !strings.Contains(err.Error(), want.Construct):
				t.Errorf("%s: %v; want it to stop on %q: move its notBuilt entry", name, err, want.Construct)
			case listed:
				t.Logf("not built until %s (%s)", want.Sprint, want.Construct)
			case err != nil:
				t.Errorf("%s does not deploy:%s", name, formatRefusal(err))
			}
		})
	}
}

// corpusFiles is every *.cep under corpus and corpus/torture, as paths relative to corpus, sorted.
func corpusFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, dir := range []string{"", "torture"} {
		paths, err := filepath.Glob(filepath.Join(corpus, dir, "*.cep"))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			rel, err := filepath.Rel(corpus, p)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, filepath.ToSlash(rel))
		}
	}
	slices.Sort(out)
	return out
}

// formatRefusal is a refusal as the runner prints it: a *cep.DeployError one diagnostic per line, anything else as is.
func formatRefusal(err error) string {
	var de *cep.DeployError
	if !errors.As(err, &de) {
		return " " + err.Error()
	}
	var b strings.Builder
	for _, d := range de.Diagnostics {
		fmt.Fprintf(&b, "\n  %s %d:%d %s", d.Code, d.Line, d.Col, d.Message)
	}
	return b.String()
}
