package anthropic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/GunjanPatel359/ergon/model"
)

var _ model.Provider = (*Client)(nil)

// serve stands up a fake Messages endpoint returning body, and records the
// request the provider sent.
func serve(t *testing.T, status int, body string) (*Client, *[]byte) {
	t.Helper()
	var sent []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ = io.ReadAll(r.Body)
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return New(
		option.WithBaseURL(srv.URL),
		option.WithAPIKey("test-key"),
		option.WithMaxRetries(0),
	), &sent
}

func drain(t *testing.T, c *Client, req model.Request) []model.Chunk {
	t.Helper()
	ch, err := c.Stream(context.Background(), req)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	var out []model.Chunk
	for k := range ch {
		out = append(out, k)
	}
	return out
}

func ev(name, data string) string { return "event: " + name + "\ndata: " + data + "\n\n" }

const msgStart = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":11,"output_tokens":1}}}`

func textStream() string {
	return ev("message_start", msgStart) +
		ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`) +
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`) +
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}`) +
		ev("content_block_stop", `{"type":"content_block_stop","index":0}`) +
		ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":7}}`) +
		ev("message_stop", `{"type":"message_stop"}`)
}

func TestStreamDecodesTextDeltas(t *testing.T) {
	c, _ := serve(t, http.StatusOK, textStream())

	chunks := drain(t, c, model.Request{Messages: []model.Message{model.UserText("hi")}})

	var text strings.Builder
	for _, k := range chunks {
		if k.Kind == model.ChunkText {
			text.WriteString(k.Text)
		}
	}
	if text.String() != "Hello" {
		t.Fatalf("text = %q, want %q", text.String(), "Hello")
	}

	last := chunks[len(chunks)-1]
	if last.Kind != model.ChunkDone || last.Stop != "end_turn" {
		t.Fatalf("last chunk = %+v, want ChunkDone with end_turn", last)
	}
}

func TestStreamReportsUsage(t *testing.T) {
	c, _ := serve(t, http.StatusOK, textStream())

	chunks := drain(t, c, model.Request{Messages: []model.Message{model.UserText("hi")}})

	last := chunks[len(chunks)-1]
	if last.Usage.InputTokens != 11 || last.Usage.OutputTokens != 7 {
		t.Fatalf("usage = %+v, want {11 7}", last.Usage)
	}
}

func TestStreamAccumulatesAToolCallFromInputJSONDeltas(t *testing.T) {
	body := ev("message_start", msgStart) +
		ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_9","name":"word_count","input":{}}}`) +
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"text\""}}`) +
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":":\"one two"}}`) +
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":" three\"}"}}`) +
		ev("content_block_stop", `{"type":"content_block_stop","index":0}`) +
		ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":20}}`) +
		ev("message_stop", `{"type":"message_stop"}`)

	c, _ := serve(t, http.StatusOK, body)
	chunks := drain(t, c, model.Request{Messages: []model.Message{model.UserText("count")}})

	var calls []model.ToolCall
	for _, k := range chunks {
		if k.Kind == model.ChunkToolCall {
			calls = append(calls, *k.ToolCall)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("got %d tool calls, want exactly 1 emitted when the block closes", len(calls))
	}
	if calls[0].ID != "toolu_9" || calls[0].Name != "word_count" {
		t.Fatalf("call = %+v", calls[0])
	}

	var args struct{ Text string }
	if err := json.Unmarshal(calls[0].Args, &args); err != nil {
		t.Fatalf("the fragments did not reassemble into valid JSON: %v (%s)", err, calls[0].Args)
	}
	if args.Text != "one two three" {
		t.Fatalf("args.Text = %q, want %q", args.Text, "one two three")
	}
}

func TestToolCallWithNoInputDeltasGetsAnEmptyObject(t *testing.T) {
	body := ev("message_start", msgStart) +
		ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"now","input":{}}}`) +
		ev("content_block_stop", `{"type":"content_block_stop","index":0}`) +
		ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":5}}`) +
		ev("message_stop", `{"type":"message_stop"}`)

	c, _ := serve(t, http.StatusOK, body)
	chunks := drain(t, c, model.Request{Messages: []model.Message{model.UserText("when")}})

	for _, k := range chunks {
		if k.Kind != model.ChunkToolCall {
			continue
		}
		var into map[string]any
		if err := json.Unmarshal(k.ToolCall.Args, &into); err != nil {
			t.Fatalf("Args must be valid JSON even with no fragments, got %q: %v", k.ToolCall.Args, err)
		}
		return
	}
	t.Fatal("no tool call emitted")
}

func TestStreamReturnsAnErrorForANon200(t *testing.T) {
	c, _ := serve(t, http.StatusTooManyRequests, "")

	_, err := c.Stream(context.Background(), model.Request{Messages: []model.Message{model.UserText("hi")}})
	if err == nil {
		t.Fatal("a 429 must come back as an error from Stream, not a channel that closes silently")
	}
	if !strings.Contains(err.Error(), "429") && !strings.Contains(strings.ToLower(err.Error()), "rate") {
		t.Fatalf("error should identify the failure: %v", err)
	}
}

func TestStreamReportsATruncatedBodyRatherThanFinishing(t *testing.T) {
	// Text starts, then the body stops. No message_delta, no message_stop.
	body := ev("message_start", msgStart) +
		ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`) +
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"half"}}`)

	c, _ := serve(t, http.StatusOK, body)
	chunks := drain(t, c, model.Request{Messages: []model.Message{model.UserText("hi")}})

	for _, k := range chunks {
		if k.Kind == model.ChunkDone {
			t.Fatal("a truncated stream must not report ChunkDone")
		}
	}
}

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
	_ = sdk.Model("")
}
