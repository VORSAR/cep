package cep

import (
	"time"

	"github.com/vorsar/cep/internal/runtime"
)

// Config is the runtime's configuration; zero values take the engine's defaults.
type Config struct {
	Shards      int              // 0: GOMAXPROCS
	Mailbox     int              // per shard, in messages; 0: 1024
	Intake      int              // the router's intake queue; 0: 1024
	SinkQueue   int              // per sink binding; 0: 1024
	RecordQueue int              // each recording's queue; 0: 65,536
	TickEvery   time.Duration    // from a tick the engine has worked off to the next; 0: one second; negative: no ticks
	MaxAhead    time.Duration    // how far past its arrival a live event may be dated, else it is rejected; 0: one hour
	Now         func() time.Time // the wall clock, read by each sender, so by several at once; nil: the engine's default
}

// defaultTickEvery is TickEvery's default. The engine takes a tick, works off the events ahead of it, then the tick,
// and waits this long before it takes the next. Only a tick moves the clock of a live stream that falls quiet, so
// without ticks `idle after` does nothing: an event waits for the stream's next one, and an absence never fires.
const defaultTickEvery = time.Second

// engine converts to the engine's configuration, where a TickEvery of 0 is no ticks; a nil Now stays nil (the engine's
// default).
func (c Config) engine() runtime.Config {
	tickEvery := max(c.TickEvery, 0)
	if c.TickEvery == 0 {
		tickEvery = defaultTickEvery
	}
	rc := runtime.Config{Shards: c.Shards, Mailbox: c.Mailbox, Intake: c.Intake, SinkQueue: c.SinkQueue,
		TickEvery: tickEvery, RecordQueue: c.RecordQueue, MaxAhead: c.MaxAhead}
	if c.Now != nil {
		now := c.Now
		rc.Now = func() int64 { return now().UnixMilli() }
	}
	return rc
}
