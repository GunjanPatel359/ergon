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

func TestFakeStreamsScriptedTurnsInOrder(t *testing.T) {
	f := &Fake{
		Turns: []Turn{
			{Text: "hi", ToolCalls: []ToolCall{Call("c1", "probe", map[string]any{"host": "x"})}},
			{Text: "done"},
		},
		ChunkSize: 1,
	}

	first := drain(t, f, Request{})
	wantFirst := []ChunkKind{ChunkText, ChunkText, ChunkToolCall, ChunkDone}
	if got := kindsOf(first); !slices.Equal(got, wantFirst) {
		t.Fatalf("turn 1 chunk kinds = %v, want %v", got, wantFirst)
	}
	if got := textOf(first); got != "hi" {
		t.Fatalf("turn 1 text = %q, want %q", got, "hi")
	}
	call := first[2].ToolCall
	if call == nil || call.ID != "c1" || call.Name != "probe" || string(call.Args) != `{"host":"x"}` {
		t.Fatalf("turn 1 tool call = %+v", call)
	}
	if first[3].Stop != "tool_use" {
		t.Fatalf("turn 1 stop = %q, want %q", first[3].Stop, "tool_use")
	}

	second := drain(t, f, Request{})
	wantSecond := []ChunkKind{ChunkText, ChunkText, ChunkText, ChunkText, ChunkDone}
	if got := kindsOf(second); !slices.Equal(got, wantSecond) {
		t.Fatalf("turn 2 chunk kinds = %v, want %v", got, wantSecond)
	}
	if got := textOf(second); got != "done" {
		t.Fatalf("turn 2 text = %q, want %q", got, "done")
	}
	if second[4].Stop != "end_turn" {
		t.Fatalf("turn 2 stop = %q, want %q", second[4].Stop, "end_turn")
	}
}

func TestFakeRepeatsTheLastTurnPastTheEndOfTheScript(t *testing.T) {
	f := &Fake{Turns: []Turn{{Text: "only"}}}

	for i := range 3 {
		if got := textOf(drain(t, f, Request{})); got != "only" {
			t.Fatalf("call %d text = %q, want %q", i+1, got, "only")
		}
	}
}

func TestFakeResetRewindsTheScript(t *testing.T) {
	f := &Fake{Turns: []Turn{{Text: "first"}, {Text: "second"}}}

	drain(t, f, Request{})
	f.Reset()

	if got := textOf(drain(t, f, Request{})); got != "first" {
		t.Fatalf("after Reset text = %q, want %q", got, "first")
	}
}

func TestFakeStopsOnCancelledContext(t *testing.T) {
	const chunks = 200
	f := &Fake{
		Turns:     []Turn{{Text: strings.Repeat("x", chunks)}},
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
