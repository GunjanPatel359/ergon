package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GunjanPatel359/ergon/model"
	"github.com/GunjanPatel359/ergon/tool"
)

type countArgs struct {
	Text string `json:"text" jsonschema:"the text to count words in"`
}

func wordCount() tool.Tool {
	return tool.New("word_count", "count the words in some text", tool.ClassRead,
		func(_ context.Context, a countArgs) (string, error) {
			return fmt.Sprintf("words: %d", len(strings.Fields(a.Text))), nil
		})
}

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

func TestRunAnswersWithoutCallingAnyTool(t *testing.T) {
	a := New(Config{
		Provider: &model.Fake{Turns: []model.Turn{{Text: "42"}}},
		System:   "be terse",
	})

	evs := collect(a.Run(context.Background(), "what is six times seven?"))

	if evs[0].Kind != RunStarted {
		t.Fatalf("first event = %v, want RunStarted", evs[0].Kind)
	}
	fin := sole(t, evs, RunFinished)
	if fin.Output != "42" {
		t.Fatalf("output = %q, want %q", fin.Output, "42")
	}
	if len(only(t, evs, ToolCallStarted)) != 0 {
		t.Fatal("no tool was offered, so none may be called")
	}
}

func TestRunStreamsTextAsDeltas(t *testing.T) {
	a := New(Config{
		Provider: &model.Fake{Turns: []model.Turn{{Text: "hello"}}, ChunkSize: 2},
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

func TestRunRunsAToolAndSendsTheResultBackToTheModel(t *testing.T) {
	rec := &recorder{inner: &model.Fake{Turns: []model.Turn{
		{ToolCalls: []model.ToolCall{model.Call("c1", "word_count", countArgs{Text: "one two three"})}},
		{Text: "three words"},
	}}}
	a := New(Config{
		Provider: rec,
		Tools:    tool.NewRegistry(tool.AllowAll{}, wordCount()),
	})

	evs := collect(a.Run(context.Background(), "how many words in 'one two three'?"))

	started := sole(t, evs, ToolCallStarted)
	if started.Call.Name != "word_count" {
		t.Fatalf("called %q", started.Call.Name)
	}
	done := sole(t, evs, ToolCallFinished)
	if done.IsError || done.Result != "words: 3" {
		t.Fatalf("tool result = %q (isError=%v), want %q — the real Go function must have run",
			done.Result, done.IsError, "words: 3")
	}
	if got := sole(t, evs, RunFinished).Output; got != "three words" {
		t.Fatalf("final output = %q", got)
	}

	// The second request must carry the assistant's tool_use and our tool_result.
	second := rec.request(1)
	if len(second.Messages) != 3 {
		t.Fatalf("second request had %d messages, want user + assistant + tool result", len(second.Messages))
	}
	assistant := second.Messages[1]
	if assistant.Role != model.RoleAssistant || assistant.Blocks[0].Kind != model.BlockToolUse {
		t.Fatalf("second message = %+v, want the assistant's tool_use", assistant)
	}
	result := second.Messages[2]
	if result.Role != model.RoleTool || result.Blocks[0].Content != "words: 3" || result.Blocks[0].ID != "c1" {
		t.Fatalf("third message = %+v, want the tool result for c1", result)
	}
}

func TestRunAdvertisesItsToolsToTheModel(t *testing.T) {
	rec := &recorder{inner: &model.Fake{Turns: []model.Turn{{Text: "ok"}}}}
	a := New(Config{Provider: rec, Tools: tool.NewRegistry(tool.AllowAll{}, wordCount())})

	collect(a.Run(context.Background(), "hi"))

	tools := rec.request(0).Tools
	if len(tools) != 1 || tools[0].Name != "word_count" {
		t.Fatalf("request tools = %+v", tools)
	}
	if tools[0].Parameters["type"] != "object" {
		t.Fatalf("tool schema not passed through: %#v", tools[0].Parameters)
	}
}

func TestRunReportsAnUnknownToolToTheModelAndKeepsGoing(t *testing.T) {
	a := New(Config{
		Provider: &model.Fake{Turns: []model.Turn{
			{ToolCalls: []model.ToolCall{model.Call("c1", "no_such_tool", countArgs{})}},
			{Text: "sorry, retried"},
		}},
		Tools: tool.NewRegistry(tool.AllowAll{}, wordCount()),
	})

	evs := collect(a.Run(context.Background(), "go"))

	done := sole(t, evs, ToolCallFinished)
	if !done.IsError || !strings.Contains(done.Result, "unknown tool") {
		t.Fatalf("tool result = %q (isError=%v), want an error naming the problem", done.Result, done.IsError)
	}
	if got := sole(t, evs, RunFinished).Output; got != "sorry, retried" {
		t.Fatalf("the run must recover, not abort; output = %q", got)
	}
}

func TestRunReportsAGateDenialToTheModelAndKeepsGoing(t *testing.T) {
	danger := tool.New("delete_everything", "", tool.ClassWrite,
		func(_ context.Context, a countArgs) (string, error) {
			t.Fatal("a denied tool must never run")
			return "", nil
		})
	a := New(Config{
		Provider: &model.Fake{Turns: []model.Turn{
			{ToolCalls: []model.ToolCall{model.Call("c1", "delete_everything", countArgs{})}},
			{Text: "understood, read-only"},
		}},
		Tools: tool.NewRegistry(tool.ReadOnly{}, danger),
	})

	evs := collect(a.Run(context.Background(), "clean up"))

	done := sole(t, evs, ToolCallFinished)
	if !done.IsError || !strings.Contains(done.Result, "read-only") {
		t.Fatalf("tool result = %q (isError=%v)", done.Result, done.IsError)
	}
	if got := sole(t, evs, RunFinished).Output; got != "understood, read-only" {
		t.Fatalf("output = %q", got)
	}
}

func TestRunSurvivesAPanickingTool(t *testing.T) {
	boom := tool.New("boom", "", tool.ClassExec,
		func(_ context.Context, a countArgs) (string, error) { panic("handler exploded") })
	a := New(Config{
		Provider: &model.Fake{Turns: []model.Turn{
			{ToolCalls: []model.ToolCall{model.Call("c1", "boom", countArgs{})}},
			{Text: "that failed"},
		}},
		Tools: tool.NewRegistry(tool.AllowAll{}, boom),
	})

	evs := collect(a.Run(context.Background(), "go"))

	done := sole(t, evs, ToolCallFinished)
	if !done.IsError || !strings.Contains(done.Result, "panicked") {
		t.Fatalf("tool result = %q (isError=%v)", done.Result, done.IsError)
	}
	if got := sole(t, evs, RunFinished).Output; got != "that failed" {
		t.Fatalf("output = %q", got)
	}
}

func TestRunStopsAtTheStepBudget(t *testing.T) {
	// A model that calls a tool forever must not loop forever.
	a := New(Config{
		Provider: &model.Fake{Turns: []model.Turn{
			{ToolCalls: []model.ToolCall{model.Call("c1", "word_count", countArgs{Text: "x"})}},
		}},
		Tools:    tool.NewRegistry(tool.AllowAll{}, wordCount()),
		MaxSteps: 3,
	})

	evs := collect(a.Run(context.Background(), "go"))

	if len(only(t, evs, ToolCallFinished)) != 3 {
		t.Fatalf("ran %d tool calls, want exactly MaxSteps=3", len(only(t, evs, ToolCallFinished)))
	}
	err := sole(t, evs, RunError)
	if !strings.Contains(err.Err.Error(), "step") {
		t.Fatalf("RunError should say the budget ran out: %v", err.Err)
	}
}

func TestRunStopsWhenTheContextIsCancelled(t *testing.T) {
	a := New(Config{
		Provider: &model.Fake{
			Turns:     []model.Turn{{Text: strings.Repeat("x", 500)}},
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
