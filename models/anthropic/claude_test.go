package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/GunjanPatel359/ergon/ergon"
	sdk "github.com/anthropics/anthropic-sdk-go"
)

const reply = `{"id":"msg_1","type":"message","role":"assistant","model":"m",
"content":[{"type":"text","text":"Go is "},{"type":"text","text":"a language."}],
"stop_reason":"end_turn","usage":{"input_tokens":1,"cache_read_input_tokens":2,"cache_creation_input_tokens":3,"output_tokens":1}}`

// fakeClaude answers every request with status and body, and records what it was sent.
func fakeClaude(t *testing.T, status int, body string) (Claude, *map[string]any) {
	t.Helper()
	sent := map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &sent)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(body, "data: ") {
			w.Header().Set("Content-Type", "text/event-stream")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return Claude{ID: "claude-test", MaxTokens: 100, APIKey: "test", BaseURL: srv.URL}, &sent
}

var request = ergon.ModelInput{
	System: "You are helpful.",
	Messages: []ergon.Message{
		{Role: ergon.RoleUser, Text: "what is Go?"},
		{Role: ergon.RoleAssistant, Text: "A language."},
		{Role: ergon.RoleUser, Text: "who made it?"},
	},
}

func TestAskReturnsTheAnswerAsAnAssistantMessage(t *testing.T) {
	c, _ := fakeClaude(t, 200, reply)

	got, err := c.Ask(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := ergon.Message{
		Role: ergon.RoleAssistant, Text: "Go is a language.",
		Usage: ergon.Usage{Input: 1, Output: 1, CacheRead: 2, CacheWrite: 3},
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAskSendsTheRequestInClaudesShape(t *testing.T) {
	c, sent := fakeClaude(t, 200, reply)

	if _, err := c.Ask(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(*sent)
	want := `{"max_tokens":100,"messages":[` +
		`{"content":[{"text":"what is Go?","type":"text"}],"role":"user"},` +
		`{"content":[{"text":"A language.","type":"text"}],"role":"assistant"},` +
		`{"content":[{"text":"who made it?","type":"text"}],"role":"user"}],` +
		`"model":"claude-test","system":[{"text":"You are helpful.","type":"text"}]}`
	if string(got) != want {
		t.Fatalf("sent\n%s\nwant\n%s", got, want)
	}
}

func TestAskReportsAnAPIError(t *testing.T) {
	c, _ := fakeClaude(t, 401, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`)

	if _, err := c.Ask(context.Background(), request); err == nil {
		t.Fatal("want an error for a 401, got none")
	}
}

func TestAskUsesTheDefaultMaxTokens(t *testing.T) {
	c, sent := fakeClaude(t, 200, reply)
	c.MaxTokens = 0

	if _, err := c.Ask(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if got := (*sent)["max_tokens"]; got != float64(DefaultMaxTokens) {
		t.Fatalf("max_tokens = %v, want %d", got, DefaultMaxTokens)
	}
}

func TestAskNeedsAModelID(t *testing.T) {
	c, sent := fakeClaude(t, 200, reply)
	c.ID = ""

	if _, err := c.Ask(context.Background(), request); err == nil {
		t.Fatal("want an error for an empty ID, got none")
	}
	if len(*sent) != 0 {
		t.Fatal("the request was sent anyway")
	}
}

func TestAskRejectsAnUnknownRole(t *testing.T) {
	c, sent := fakeClaude(t, 200, reply)

	_, err := c.Ask(context.Background(), ergon.ModelInput{Messages: []ergon.Message{{Role: "banana", Text: "hi"}}})
	if err == nil {
		t.Fatal("want an error for role banana, got none")
	}
	if len(*sent) != 0 {
		t.Fatal("the request was sent anyway")
	}
}

func ev(name, data string) string { return "event: " + name + "\ndata: " + data + "\n\n" }

var cutOffStream = ev("message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1,"cache_read_input_tokens":4,"cache_creation_input_tokens":5,"output_tokens":1}}}`) +
	ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`) +
	ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Go is "}}`)

var wholeStream = cutOffStream +
	ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"a language."}}`) +
	ev("content_block_stop", `{"type":"content_block_stop","index":0}`) +
	ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":7}}`) +
	ev("message_stop", `{"type":"message_stop"}`)

// collect reads a whole stream: its text pieces, its usage, and the error that ended it.
func collect(seq iter.Seq2[ergon.Event, error]) (pieces []string, usage ergon.Usage, done bool, err error) {
	for ev, e := range seq {
		if e != nil {
			return pieces, usage, done, e
		}
		switch ev.Kind {
		case ergon.EventText:
			pieces = append(pieces, ev.Text)
		case ergon.EventDone:
			usage, done = ev.Usage, true
		}
	}
	return pieces, usage, done, nil
}

func TestStreamGivesThePiecesInOrder(t *testing.T) {
	c, sent := fakeClaude(t, 200, wholeStream)

	pieces, usage, done, err := collect(c.Stream(context.Background(), request))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pieces, []string{"Go is ", "a language."}) {
		t.Fatalf("pieces = %q", pieces)
	}
	if want := (ergon.Usage{Input: 1, Output: 7, CacheRead: 4, CacheWrite: 5}); !done || usage != want {
		t.Fatalf("done = %v, usage = %+v, want %+v", done, usage, want)
	}
	if (*sent)["stream"] != true {
		t.Fatal("the request did not ask for a stream")
	}
}

func TestStreamReportsAnAPIError(t *testing.T) {
	c, _ := fakeClaude(t, 401, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`)

	pieces, _, _, err := collect(c.Stream(context.Background(), request))
	if err == nil || len(pieces) != 0 {
		t.Fatalf("want only an error for a 401, got pieces %q, err %v", pieces, err)
	}
}

func TestStreamReportsAnAnswerThatWasCutOff(t *testing.T) {
	c, _ := fakeClaude(t, 200, cutOffStream)

	pieces, _, done, err := collect(c.Stream(context.Background(), request))
	if !slices.Equal(pieces, []string{"Go is "}) {
		t.Fatalf("pieces = %q", pieces)
	}
	if !errors.Is(err, ergon.ErrCutOff) || done {
		t.Fatalf("err = %v, done = %v; want ErrCutOff and no done event", err, done)
	}
}

func TestStreamStopsWhenTheCallerStopsReading(t *testing.T) {
	c, _ := fakeClaude(t, 200, wholeStream)

	var got []string
	for ev, err := range c.Stream(context.Background(), request) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ev.Text)
		break
	}
	if !slices.Equal(got, []string{"Go is "}) {
		t.Fatalf("got %q", got)
	}
}

func TestStreamRejectsAnUnknownRole(t *testing.T) {
	c, sent := fakeClaude(t, 200, wholeStream)

	_, _, _, err := collect(c.Stream(context.Background(), ergon.ModelInput{Messages: []ergon.Message{{Role: "banana", Text: "hi"}}}))
	if err == nil {
		t.Fatal("want an error for role banana, got none")
	}
	if len(*sent) != 0 {
		t.Fatal("the request was sent anyway")
	}
}

func TestAskSaysWhenThereIsNoAPIKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")

	_, err := Claude{ID: "claude-test"}.Ask(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "no API key") {
		t.Fatalf("want a no-API-key error, got %v", err)
	}
}

func TestValidateAcceptsAKeyFromTheEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "k")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")

	if err := (Claude{ID: "claude-test"}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		transient bool
	}{
		{name: "rate limited", err: &sdk.Error{StatusCode: 429}, transient: true},
		{name: "request timed out", err: &sdk.Error{StatusCode: 408}, transient: true},
		{name: "server broke", err: &sdk.Error{StatusCode: 500}, transient: true},
		{name: "overloaded", err: &sdk.Error{StatusCode: 529}, transient: true},
		{name: "a bad request is our fault", err: &sdk.Error{StatusCode: 400}},
		{name: "a bad key will not heal", err: &sdk.Error{StatusCode: 401}},
		{name: "an unknown model will not heal", err: &sdk.Error{StatusCode: 404}},
		{name: "giving up is not an outage", err: context.Canceled},
		{name: "a deadline is not an outage", err: context.DeadlineExceeded},
		{name: "the network not answering may heal", err: errors.New("connection refused"), transient: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classify(tt.err)
			if ergon.IsTransient(got) != tt.transient {
				t.Fatalf("IsTransient = %v, want %v", ergon.IsTransient(got), tt.transient)
			}
			if !errors.Is(got, tt.err) {
				t.Fatal("the wrap must not hide the error")
			}
		})
	}
}

func TestAskWithCacheMarksSystemAndTheNewestMessage(t *testing.T) {
	c, sent := fakeClaude(t, 200, reply)
	c.Cache = true
	if _, err := c.Ask(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(*sent)
	want := `{"max_tokens":100,"messages":[` +
		`{"content":[{"text":"what is Go?","type":"text"}],"role":"user"},` +
		`{"content":[{"text":"A language.","type":"text"}],"role":"assistant"},` +
		`{"content":[{"cache_control":{"type":"ephemeral"},"text":"who made it?","type":"text"}],"role":"user"}],` +
		`"model":"claude-test",` +
		`"system":[{"cache_control":{"type":"ephemeral"},"text":"You are helpful.","type":"text"}]}`
	if string(got) != want {
		t.Fatalf("sent\n%s\nwant\n%s", got, want)
	}
}

func TestAskSendsTheTemperatureEvenAtZero(t *testing.T) {
	c, sent := fakeClaude(t, 200, reply)
	temp := 0.0
	c.Temperature = &temp
	if _, err := c.Ask(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if got, ok := (*sent)["temperature"]; !ok || got != 0.0 {
		t.Fatalf("temperature = %v (present %v), want 0", got, ok)
	}
}

func TestValidateRejectsATemperatureOutOfRange(t *testing.T) {
	for _, temp := range []float64{-0.1, 1.1} {
		c := Claude{ID: "m", APIKey: "k", Temperature: &temp}
		if err := c.Validate(); err == nil {
			t.Fatalf("Temperature %v must be refused", temp)
		}
	}
}
