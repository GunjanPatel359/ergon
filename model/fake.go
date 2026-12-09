package model

import (
	"context"
	"sync/atomic"
)

// Fake is a deterministic Provider that replays a script. Each Stream call
// takes the next reply; past the end of the script the last reply repeats.
type Fake struct {
	Replies   []string
	ChunkSize int    // runes per text chunk; 0 means one chunk
	Delay     func() // called before each send, for pacing in tests

	n atomic.Int64
}

// ID identifies this provider in errors.
func (f *Fake) ID() string { return "fake" }

// Stream replays the next scripted reply, ignoring the request entirely.
func (f *Fake) Stream(ctx context.Context, _ Request) (<-chan Chunk, error) {
	reply := f.reply(int(f.n.Add(1) - 1))
	out := make(chan Chunk, 8)
	go f.play(ctx, reply, out)
	return out, nil
}

func (f *Fake) reply(i int) string {
	if len(f.Replies) == 0 {
		return ""
	}
	return f.Replies[min(i, len(f.Replies)-1)]
}

func (f *Fake) play(ctx context.Context, reply string, out chan<- Chunk) {
	defer close(out)

	for _, part := range splitText(reply, f.ChunkSize) {
		if !f.send(ctx, out, Chunk{Kind: ChunkText, Text: part}) {
			return
		}
	}
	f.send(ctx, out, Chunk{Kind: ChunkDone})
}

func (f *Fake) send(ctx context.Context, out chan<- Chunk, c Chunk) bool {
	if f.Delay != nil {
		f.Delay()
	}
	if ctx.Err() != nil {
		return false
	}
	select {
	case out <- c:
		return true
	case <-ctx.Done():
		return false
	}
}

func splitText(s string, size int) []string {
	if s == "" {
		return nil
	}
	if size <= 0 {
		return []string{s}
	}
	r := []rune(s)
	out := make([]string, 0, (len(r)+size-1)/size)
	for i := 0; i < len(r); i += size {
		out = append(out, string(r[i:min(i+size, len(r))]))
	}
	return out
}
