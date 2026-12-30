package expr

import "github.com/vorsar/cep/internal/event"

// maxChainBuffer is the most memory, in bytes, a chain keeps between two matches.
const maxChainBuffer = 64 << 10

// chain is chain(a, b, …), the evidence of a match (SEMANTICS §6.6): an object whose text is a JSON list, one entry
// per argument in the written order, separated by a comma and no space. An entry is the whole captured event as
// event.AppendCapture writes it, its original values untouched, under the name the argument gives it.
//
// buf is written by Eval with no lock: an expression belongs to the one body, and so to the one shard, it was built
// for, and is never evaluated by two goroutines at a time.
type chain struct {
	entries []chainEntry
	buf     []byte // the list being written, its memory kept for the next match
}

// chainEntry is one argument of a chain: a capture, and what its event is written with.
type chainEntry struct {
	step   string // the capture's name
	slot   int
	schema event.Schema // of the capture's stream
}

func (c *chain) Type() event.Type { return event.TObject }

// Eval writes the list into buf and gives a copy of it, which the next evaluation leaves alone. A capture that
// cannot be written fails the whole list, naming its step.
func (c *chain) Eval(row Row) (event.Value, error) {
	defer c.trimBuffer()
	c.buf = append(c.buf[:0], '[')
	for i := range c.entries {
		entry := &c.entries[i]
		if i > 0 {
			c.buf = append(c.buf, ',')
		}
		var err error
		c.buf, err = event.AppendCapture(c.buf, entry.schema, row.Event(entry.slot), entry.step)
		if err != nil {
			return event.Value{Kind: event.TObject, Null: true}, runtimeErr("chain: step %q: %v", entry.step, err)
		}
	}
	c.buf = append(c.buf, ']')
	return event.Value{Kind: event.TObject, Obj: string(c.buf)}, nil
}

// trimBuffer lets go of a buffer that grew past maxChainBuffer, so one large alert does not hold its size for the
// life of the shard.
func (c *chain) trimBuffer() {
	if cap(c.buf) > maxChainBuffer {
		c.buf = nil
	}
}
