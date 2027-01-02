package inmemory

// Push's speed, with the pump running and an emitter that does nothing: one pusher and four, unbuffered, with a buffer
// of 1,024 and of one, with and without a batch id. The names stay fixed, so that a run before a change and one after
// it compare by name.

import (
	"context"
	"sync"
	"testing"

	cepio "github.com/vorsar/cep/io"
)

// benchEmitter takes every entry and does nothing with it.
type benchEmitter struct{}

func (benchEmitter) Emit(context.Context, string, func(cepio.RowWriter) error) error { return nil }
func (benchEmitter) EndBatch(context.Context, string) error                          { return nil }

// benchPush times b.N pushes by pushers goroutines into a source with that buffer, each entry with the batch id.
func benchPush(b *testing.B, pushers, buffer int, id string) {
	src := NewSource(buffer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); _ = src.Open(context.Background(), benchEmitter{}) }()
	fill := func(cepio.RowWriter) error { return nil }
	b.ReportAllocs()
	b.ResetTimer()
	var wg sync.WaitGroup
	for p := 0; p < pushers; p++ {
		n := b.N / pushers
		if p == 0 {
			n += b.N % pushers
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < n; i++ {
				if err := src.Push(ctx, id, fill); err != nil {
					b.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	b.StopTimer()
	src.Close()
	<-done
}

func BenchmarkPush1(b *testing.B)         { benchPush(b, 1, 0, "") }
func BenchmarkPush4(b *testing.B)         { benchPush(b, 4, 0, "") }
func BenchmarkPush1Buffer(b *testing.B)   { benchPush(b, 1, 1024, "") }
func BenchmarkPush4Buffer(b *testing.B)   { benchPush(b, 4, 1024, "") }
func BenchmarkPush1BufferID(b *testing.B) { benchPush(b, 1, 1024, "request-00042") }
func BenchmarkPush1ID(b *testing.B)       { benchPush(b, 1, 0, "request-00042") }
func BenchmarkPush4ID(b *testing.B)       { benchPush(b, 4, 0, "request-00042") }
func BenchmarkPush4BufferID(b *testing.B) { benchPush(b, 4, 1024, "request-00042") }
func BenchmarkPush1Small(b *testing.B)    { benchPush(b, 1, 1, "") }
func BenchmarkPush4Small(b *testing.B)    { benchPush(b, 4, 1, "") }
