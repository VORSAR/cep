package cep_test

// The lines of package cep the other tests leave uncovered (the coverage row's 90% floor). Prefix: cv.

import (
	cepio "github.com/vorsar/cep/io"
	"github.com/vorsar/cep/io/inmemory"
)

const cvTypesSrc = `language cep/0.1;

stream S (b bool, d duration, o object optional, ts timestamp)
  time ts watermark bounded 1 min;

stream O (b bool, d duration, o object optional, ts timestamp);

rule Fwd
  intent 'Forward every row.'
  from S
  select b, d, o
  insert into O;
`

// cvFactory binds every annotation to an inmemory connector; cvRefusing refuses.
type cvFactory struct{ src *inmemory.Source }

func (f cvFactory) Source(typ string, keys map[string]string) (cepio.Source, error) {
	if f.src == nil {
		return inmemory.NewSource(0), nil
	}
	return f.src, nil
}
func (cvFactory) Sink(typ string, keys map[string]string) (cepio.Sink, error) {
	return &inmemory.Sink{}, nil
}
