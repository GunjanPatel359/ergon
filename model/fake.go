package model

import (
	"context"
	"encoding/json"
	"sync/atomic"
)

// Turn is one scripted reply from a Fake.
type Turn struct {
	Text      string
	ToolCalls []ToolCall
}

// Fake is a deterministic Provider that replays a script. Each Stream call
// takes the next Turn; past the end of the script the last Turn repeats.
type Fake struct {
	Turns     []Turn
	ChunkSize int    // runes per text chunk; 0 means one chunk
	Delay     func() // called before each send, for pacing in tests

	n atomic.Int64
}

// ID identifies this provider in events and stored runs.
func (f *Fake) ID() string { return "fake" }

// Reset rewinds the script to the first turn.
func (f *Fake) Reset() { f.n.Store(0) }

// Stream replays the next scripted turn, ignoring the request entirely.
func (f *Fake) Stream(ctx context.Context, _ Request) (<-chan Chunk, error) {
	turn := f.turn(int(f.n.Add(1) - 1))
	out := make(chan Chunk, 8)
	go f.play(ctx, turn, out)
	return out, nil
}

func (f *Fake) turn(i int) Turn {
	if len(f.Turns) == 0 {
		return Turn{}
	}
	return f.Turns[min(i, len(f.Turns)-1)]
}

func (f *Fake) play(ctx context.Context, turn Turn, out chan<- Chunk) {
	defer close(out)

	for _, part := range splitText(turn.Text, f.ChunkSize) {
		if !f.send(ctx, out, Chunk{Kind: ChunkText, Text: part}) {
			return
		}
	}
	for _, call := range turn.ToolCalls {
		if !f.send(ctx, out, Chunk{Kind: ChunkToolCall, ToolCall: &call}) {
			return
		}
	}

	stop := "end_turn"
	if len(turn.ToolCalls) > 0 {
		stop = "tool_use"
	}
	f.send(ctx, out, Chunk{Kind: ChunkDone, Stop: stop})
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

// Call builds a scripted ToolCall. It panics if args will not marshal, which
// in a test script means the script itself is wrong.
func Call(id, name string, args any) ToolCall {
	raw, err := json.Marshal(args)
	if err != nil {
		panic("model: Call: " + err.Error())
	}
	return ToolCall{ID: id, Name: name, Args: raw}
}
