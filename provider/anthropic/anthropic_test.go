package anthropic

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	if last.Kind != model.ChunkDone {
		t.Fatalf("last chunk = %+v, want ChunkDone", last)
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
