package model

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

var _ Provider = (*Fake)(nil)

func drain(t *testing.T, p Provider, req Request) []Chunk {
	t.Helper()
	ch, err := p.Stream(context.Background(), req)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	var out []Chunk
	for c := range ch {
		out = append(out, c)
	}
	return out
}

func kindsOf(cs []Chunk) []ChunkKind {
	out := make([]ChunkKind, len(cs))
	for i, c := range cs {
		out[i] = c.Kind
	}
	return out
}

func textOf(cs []Chunk) string {
	var sb strings.Builder
	for _, c := range cs {
		if c.Kind == ChunkText {
			sb.WriteString(c.Text)
		}
	}
	return sb.String()
}

func TestFakeIdentifiesItself(t *testing.T) {
	f := &Fake{}
	if got := f.ID(); got != "fake" {
		t.Fatalf("ID() = %q, want %q", got, "fake")
	}
}

func TestFakeStreamsScriptedRepliesInOrder(t *testing.T) {
	f := &Fake{Replies: []string{"hi", "done"}, ChunkSize: 1}

	first := drain(t, f, Request{})
	wantFirst := []ChunkKind{ChunkText, ChunkText, ChunkDone}
	if got := kindsOf(first); !slices.Equal(got, wantFirst) {
		t.Fatalf("reply 1 chunk kinds = %v, want %v", got, wantFirst)
	}
	if got := textOf(first); got != "hi" {
		t.Fatalf("reply 1 text = %q, want %q", got, "hi")
	}

	if got := textOf(drain(t, f, Request{})); got != "done" {
		t.Fatalf("reply 2 text = %q, want %q", got, "done")
	}
}

func TestFakeRepeatsTheLastReplyPastTheEndOfTheScript(t *testing.T) {
	f := &Fake{Replies: []string{"only"}}

	for i := range 3 {
		if got := textOf(drain(t, f, Request{})); got != "only" {
			t.Fatalf("call %d text = %q, want %q", i+1, got, "only")
		}
	}
}

func TestFakeStopsOnCancelledContext(t *testing.T) {
	const chunks = 200
	f := &Fake{
		Replies:   []string{strings.Repeat("x", chunks)},
		ChunkSize: 1,
		Delay:     func() { time.Sleep(time.Millisecond) },
	}

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := f.Stream(ctx, Request{})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	cancel()

	counted := make(chan int, 1)
	go func() {
		n := 0
		for range ch {
			n++
		}
		counted <- n
	}()

	select {
	case n := <-counted:
		if n >= chunks {
			t.Fatalf("stream ran to completion after cancel: %d chunks", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Stream never closed its channel after the context was cancelled")
	}
}
