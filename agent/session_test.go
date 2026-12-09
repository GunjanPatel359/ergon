package agent

import (
	"context"
	"testing"

	"github.com/GunjanPatel359/ergon/model"
)

func TestSessionSendsEarlierTurnsBackToTheModel(t *testing.T) {
	rec := &recorder{inner: &model.Fake{Replies: []string{"Hello.", "Yes, you said hello."}}}
	s := New(Config{Provider: rec}).NewSession()

	collect(s.Send(context.Background(), "hi"))
	collect(s.Send(context.Background(), "what did I just say?"))

	got := rec.request(1).Messages
	want := []model.Message{
		model.UserText("hi"),
		model.AssistantText("Hello."),
		model.UserText("what did I just say?"),
	}
	if len(got) != len(want) {
		t.Fatalf("second turn sent %d messages, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("message %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSessionMessagesHoldBothSidesOfTheConversation(t *testing.T) {
	s := New(Config{Provider: &model.Fake{Replies: []string{"pong"}}}).NewSession()

	collect(s.Send(context.Background(), "ping"))

	got := s.Messages()
	if len(got) != 2 || got[0] != model.UserText("ping") || got[1] != model.AssistantText("pong") {
		t.Fatalf("transcript = %+v, want ping then pong", got)
	}
}

func TestSessionForgetsATurnThatFailed(t *testing.T) {
	s := New(Config{Provider: &model.Fake{Replies: []string{"fine"}}}).NewSession()
	collect(s.Send(context.Background(), "first"))
	before := s.Messages()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	collect(s.Send(ctx, "this one dies"))

	if after := s.Messages(); len(after) != len(before) {
		t.Fatalf("a cancelled turn changed the transcript: %d messages before, %d after: %+v",
			len(before), len(after), after)
	}
}
