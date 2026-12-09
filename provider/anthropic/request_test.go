package anthropic

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/GunjanPatel359/ergon/model"
)

func TestRequestSendsTheConversationAndSystemPrompt(t *testing.T) {
	c, sent := serve(t, http.StatusOK, textStream())

	drain(t, c, model.Request{
		System: "be terse",
		Messages: []model.Message{
			model.UserText("hi"),
			model.AssistantText("hello"),
			model.UserText("again"),
		},
	})

	var got struct {
		System []struct {
			Text string `json:"text"`
		} `json:"system"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(*sent, &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, *sent)
	}
	if len(got.System) != 1 || got.System[0].Text != "be terse" {
		t.Fatalf("system = %+v, want the system prompt", got.System)
	}
	want := []struct{ role, text string }{{"user", "hi"}, {"assistant", "hello"}, {"user", "again"}}
	if len(got.Messages) != len(want) {
		t.Fatalf("sent %d messages, want %d: %s", len(got.Messages), len(want), *sent)
	}
	for i, w := range want {
		m := got.Messages[i]
		if m.Role != w.role || len(m.Content) != 1 || m.Content[0].Text != w.text {
			t.Errorf("message %d = %+v, want %s %q", i, m, w.role, w.text)
		}
	}
}

func TestDefaultModelIsUsedWhenTheRequestNamesNone(t *testing.T) {
	c, sent := serve(t, http.StatusOK, textStream())
	drain(t, c, model.Request{Messages: []model.Message{model.UserText("hi")}})

	var got struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
	}
	if err := json.Unmarshal(*sent, &got); err != nil {
		t.Fatal(err)
	}
	if got.Model != DefaultModel {
		t.Fatalf("model = %q, want %q", got.Model, DefaultModel)
	}
	if got.MaxTokens == 0 {
		t.Fatal("max_tokens must always be sent; the API requires it")
	}
}
