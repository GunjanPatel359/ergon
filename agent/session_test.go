package agent

import (
	"context"
	"testing"

	"github.com/GunjanPatel359/ergon/model"
	"github.com/GunjanPatel359/ergon/tool"
)

func TestSessionSendsEarlierTurnsBackToTheModel(t *testing.T) {
	rec := &recorder{inner: &model.Fake{Turns: []model.Turn{
		{Text: "Hello."},
		{Text: "Yes, you said hello."},
	}}}
	s := New(Config{Provider: rec}).NewSession()

	collect(s.Send(context.Background(), "hi"))
	collect(s.Send(context.Background(), "what did I just say?"))

	got := rec.request(1).Messages
	if len(got) != 3 {
		t.Fatalf("second turn sent %d messages, want 3 (user, assistant, user): %+v", len(got), got)
	}
	if got[0].Role != model.RoleUser || got[0].Text() != "hi" {
		t.Errorf("message 0 = %v %q, want user %q", got[0].Role, got[0].Text(), "hi")
	}
	if got[1].Role != model.RoleAssistant || got[1].Text() != "Hello." {
		t.Errorf("message 1 = %v %q, want assistant %q", got[1].Role, got[1].Text(), "Hello.")
	}
	if got[2].Role != model.RoleUser || got[2].Text() != "what did I just say?" {
		t.Errorf("message 2 = %v %q, want the new question", got[2].Role, got[2].Text())
	}
}

func TestSessionMessagesHoldBothSidesOfTheConversation(t *testing.T) {
	s := New(Config{Provider: &model.Fake{Turns: []model.Turn{{Text: "pong"}}}}).NewSession()

	collect(s.Send(context.Background(), "ping"))

	got := s.Messages()
	if len(got) != 2 {
		t.Fatalf("transcript has %d messages, want 2: %+v", len(got), got)
	}
	if got[0].Text() != "ping" || got[1].Text() != "pong" {
		t.Errorf("transcript = %q then %q, want %q then %q",
			got[0].Text(), got[1].Text(), "ping", "pong")
	}
}

func TestSessionKeepsToolCallsAndResultsInHistory(t *testing.T) {
	rec := &recorder{inner: &model.Fake{Turns: []model.Turn{
		{ToolCalls: []model.ToolCall{model.Call("c1", "word_count", countArgs{Text: "one two"})}},
		{Text: "Two words."},
		{Text: "Still two."},
	}}}
	s := New(Config{
		Provider: rec,
		Tools:    tool.NewRegistry(tool.AllowAll{}, wordCount()),
	}).NewSession()

	collect(s.Send(context.Background(), "count 'one two'"))
	collect(s.Send(context.Background(), "and again?"))

	// user, assistant(tool_use), tool result, assistant(text), user
	got := rec.request(2).Messages
	if len(got) != 5 {
		t.Fatalf("third request sent %d messages, want 5: %+v", len(got), got)
	}
	if got[2].Role != model.RoleTool {
		t.Fatalf("message 2 = %v, want the tool result to survive into the next turn", got[2].Role)
	}
	if got[2].Blocks[0].Content != "words: 2" {
		t.Errorf("tool result = %q, want %q", got[2].Blocks[0].Content, "words: 2")
	}
}

func TestSessionForgetsATurnThatFailed(t *testing.T) {
	s := New(Config{Provider: &model.Fake{Turns: []model.Turn{{Text: "fine"}}}}).NewSession()
	collect(s.Send(context.Background(), "first"))
	before := s.Messages()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	collect(s.Send(ctx, "this one dies"))

	after := s.Messages()
	if len(after) != len(before) {
		t.Fatalf("a cancelled turn changed the transcript: %d messages before, %d after: %+v",
			len(before), len(after), after)
	}
}
