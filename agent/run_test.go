package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GunjanPatel359/ergon/model"
)

// recorder captures what the agent actually sent to the provider.
type recorder struct {
	inner model.Provider
	mu    sync.Mutex
	reqs  []model.Request
}

func (r *recorder) ID() string { return "recorder" }

func (r *recorder) Stream(ctx context.Context, req model.Request) (<-chan model.Chunk, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
	return r.inner.Stream(ctx, req)
}

func (r *recorder) request(i int) model.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reqs[i]
}

func collect(ch <-chan Event) []Event {
	var out []Event
	for e := range ch {
		out = append(out, e)
	}
	return out
}

func kinds(evs []Event) []EventKind {
	out := make([]EventKind, len(evs))
	for i, e := range evs {
		out[i] = e.Kind
	}
	return out
}

func only(t *testing.T, evs []Event, k EventKind) []Event {
	t.Helper()
	var out []Event
	for _, e := range evs {
		if e.Kind == k {
			out = append(out, e)
		}
	}
	return out
}

func sole(t *testing.T, evs []Event, k EventKind) Event {
	t.Helper()
	got := only(t, evs, k)
	if len(got) != 1 {
		t.Fatalf("got %d %v events, want exactly 1 (all: %v)", len(got), k, kinds(evs))
	}
	return got[0]
}

func TestRunAnswersTheQuestion(t *testing.T) {
	a := New(Config{Provider: &model.Fake{Replies: []string{"42"}}})

	evs := collect(a.Run(context.Background(), "what is six times seven?"))

	if evs[0].Kind != RunStarted {
		t.Fatalf("first event = %v, want RunStarted", evs[0].Kind)
	}
	fin := sole(t, evs, RunFinished)
	if fin.Output != "42" {
		t.Fatalf("output = %q, want %q", fin.Output, "42")
	}
}

func TestRunStreamsTextAsDeltas(t *testing.T) {
	a := New(Config{
		Provider: &model.Fake{Replies: []string{"hello"}, ChunkSize: 2},
	})

	evs := collect(a.Run(context.Background(), "greet me"))

	deltas := only(t, evs, TextDelta)
	if len(deltas) < 2 {
		t.Fatalf("got %d text deltas, want the text streamed in pieces", len(deltas))
	}
	var sb strings.Builder
	for _, d := range deltas {
		sb.WriteString(d.Text)
	}
	if sb.String() != "hello" {
		t.Fatalf("deltas joined = %q, want %q", sb.String(), "hello")
	}
}

func TestRunStopsWhenTheContextIsCancelled(t *testing.T) {
	a := New(Config{
		Provider: &model.Fake{
			Replies:   []string{strings.Repeat("x", 500)},
			ChunkSize: 1,
			Delay:     func() { time.Sleep(time.Millisecond) },
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	ch := a.Run(ctx, "go")
	cancel()

	evs := collect(ch)
	if len(only(t, evs, RunCancelled)) != 1 {
		t.Fatalf("want exactly one RunCancelled, got events %v", kinds(evs))
	}
	if len(only(t, evs, RunFinished)) != 0 {
		t.Fatal("a cancelled run must not also report finishing")
	}
}

// errorAfter streams some text, then fails mid-flight.
type errorAfter struct {
	text string
	err  error
}

func (errorAfter) ID() string { return "error-after" }

func (e errorAfter) Stream(ctx context.Context, _ model.Request) (<-chan model.Chunk, error) {
	out := make(chan model.Chunk, 4)
	go func() {
		defer close(out)
		out <- model.Chunk{Kind: model.ChunkText, Text: e.text}
		out <- model.Chunk{Kind: model.ChunkError, Err: e.err}
	}()
	return out, nil
}

func TestRunReportsAStreamThatFailsMidFlight(t *testing.T) {
	boom := errors.New("upstream closed the connection")
	a := New(Config{Provider: errorAfter{text: "partial ans", err: boom}})

	evs := collect(a.Run(context.Background(), "go"))

	if len(only(t, evs, RunFinished)) != 0 {
		t.Fatal("a failed stream must not report success with a truncated answer")
	}
	got := sole(t, evs, RunError)
	if !errors.Is(got.Err, boom) {
		t.Fatalf("RunError.Err = %v, want the provider's cause", got.Err)
	}
}

func TestRunSendsTheSystemPromptAndModelToTheProvider(t *testing.T) {
	rec := &recorder{inner: &model.Fake{Replies: []string{"ok"}}}
	a := New(Config{Provider: rec, System: "be terse", Model: "some-model", MaxTokens: 99})

	collect(a.Run(context.Background(), "hi"))

	got := rec.request(0)
	if got.System != "be terse" || got.Model != "some-model" || got.MaxTokens != 99 {
		t.Fatalf("request = %+v, want the agent's config passed through", got)
	}
	if len(got.Messages) != 1 || got.Messages[0] != model.UserText("hi") {
		t.Fatalf("messages = %+v, want just the question", got.Messages)
	}
}

func TestRunReportsUsage(t *testing.T) {
	a := New(Config{Provider: priced{}})

	fin := sole(t, collect(a.Run(context.Background(), "hi")), RunFinished)

	if fin.Usage != (model.Usage{InputTokens: 12, OutputTokens: 3}) {
		t.Fatalf("usage = %+v, want what the provider reported", fin.Usage)
	}
}

// priced answers "ok" and reports a fixed cost.
type priced struct{}

func (priced) ID() string { return "priced" }

func (priced) Stream(context.Context, model.Request) (<-chan model.Chunk, error) {
	out := make(chan model.Chunk, 2)
	out <- model.Chunk{Kind: model.ChunkText, Text: "ok"}
	out <- model.Chunk{Kind: model.ChunkDone, Usage: model.Usage{InputTokens: 12, OutputTokens: 3}}
	close(out)
	return out, nil
}

// silent closes its stream without ever finishing the turn.
type silent struct{}

func (silent) ID() string { return "silent" }

func (silent) Stream(context.Context, model.Request) (<-chan model.Chunk, error) {
	out := make(chan model.Chunk, 1)
	out <- model.Chunk{Kind: model.ChunkText, Text: "half an ans"}
	close(out)
	return out, nil
}

func TestRunTreatsAStreamThatJustStopsAsAFailure(t *testing.T) {
	evs := collect(New(Config{Provider: silent{}}).Run(context.Background(), "go"))

	if len(only(t, evs, RunFinished)) != 0 {
		t.Fatal("a truncated answer must not be reported as finished")
	}
	sole(t, evs, RunError)
}
