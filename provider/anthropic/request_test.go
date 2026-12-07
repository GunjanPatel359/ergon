package anthropic

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/GunjanPatel359/ergon/model"
)

func TestRequestSendsThinkingSignatureVerbatim(t *testing.T) {
	c, sent := serve(t, http.StatusOK, textStream())

	req := model.Request{Messages: []model.Message{
		model.UserText("first"),
		{Role: model.RoleAssistant, Blocks: []model.Block{
			{Kind: model.BlockThinking, Text: "weighing it up", Signature: "EqQBCgIYAhoksig"},
			{Kind: model.BlockText, Text: "an answer"},
		}},
		model.UserText("second"),
	}}
	drain(t, c, req)

	body := string(*sent)
	if !strings.Contains(body, "EqQBCgIYAhoksig") {
		t.Fatalf("the thinking signature was not sent back verbatim; reasoning models reject that.\nbody: %s", body)
	}
	if !strings.Contains(body, `"thinking"`) {
		t.Fatalf("no thinking block in the request body: %s", body)
	}
}

func TestRequestSendsToolsWithTheirFullSchema(t *testing.T) {
	c, sent := serve(t, http.StatusOK, textStream())

	req := model.Request{
		Messages: []model.Message{model.UserText("hi")},
		Tools: []model.ToolDef{{
			Name:        "word_count",
			Description: "count words",
			Parameters: map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"text": map[string]any{"type": "string"}},
				"required":             []any{"text"},
				"additionalProperties": false,
			},
		}},
	}
	drain(t, c, req)

	var got struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"input_schema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(*sent, &got); err != nil {
		t.Fatalf("unmarshal request: %v\n%s", err, *sent)
	}
	if len(got.Tools) != 1 {
		t.Fatalf("tools = %+v", got.Tools)
	}
	tl := got.Tools[0]
	if tl.Name != "word_count" || tl.Description != "count words" {
		t.Fatalf("tool = %+v", tl)
	}
	if tl.InputSchema["additionalProperties"] != false {
		t.Fatalf("additionalProperties lost in translation: %#v", tl.InputSchema)
	}
	req0, _ := json.Marshal(tl.InputSchema["required"])
	if string(req0) != `["text"]` {
		t.Fatalf("required lost in translation: %s", req0)
	}
}

func TestRequestMapsToolResultsOntoAUserTurn(t *testing.T) {
	c, sent := serve(t, http.StatusOK, textStream())

	req := model.Request{Messages: []model.Message{
		model.UserText("count"),
		{Role: model.RoleAssistant, Blocks: []model.Block{
			{Kind: model.BlockToolUse, ID: "toolu_1", Name: "word_count", Args: json.RawMessage(`{"text":"a b"}`)},
		}},
		model.ToolResult("toolu_1", "2 words", false),
	}}
	drain(t, c, req)

	var got struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type      string `json:"type"`
				ToolUseID string `json:"tool_use_id"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(*sent, &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, *sent)
	}
	if len(got.Messages) != 3 {
		t.Fatalf("got %d messages, want 3", len(got.Messages))
	}
	last := got.Messages[2]
	if last.Role != "user" {
		t.Fatalf("a tool result must ride on a user turn, got role %q", last.Role)
	}
	if last.Content[0].Type != "tool_result" || last.Content[0].ToolUseID != "toolu_1" {
		t.Fatalf("tool result block = %+v", last.Content[0])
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
