package openai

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
	sdk "github.com/openai/openai-go/v3"
)

const reply = `{"id":"c1","object":"chat.completion","created":1,"model":"m",
"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Go is a language."}}],
"usage":{"prompt_tokens":9,"completion_tokens":4,"total_tokens":13,"prompt_tokens_details":{"cached_tokens":3,"cache_write_tokens":2}}}`

// fakeOpenAI answers every request with status and body, and records what it was sent.
func fakeOpenAI(t *testing.T, status int, body string) (Chat, *map[string]any) {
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
	return Chat{ID: "gpt-test", MaxTokens: 100, APIKey: "test", BaseURL: srv.URL}, &sent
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
	c, _ := fakeOpenAI(t, 200, reply)

	got, err := c.Ask(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := ergon.Message{
		Role: ergon.RoleAssistant, Text: "Go is a language.",
		Usage: ergon.Usage{Input: 4, Output: 4, CacheRead: 3, CacheWrite: 2},
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAskSendsTheRequestInOpenAIsShape(t *testing.T) {
	c, sent := fakeOpenAI(t, 200, reply)

	if _, err := c.Ask(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(*sent)
	want := `{"max_completion_tokens":100,"messages":[` +
		`{"content":"You are helpful.","role":"system"},` +
		`{"content":"what is Go?","role":"user"},` +
		`{"content":"A language.","role":"assistant"},` +
		`{"content":"who made it?","role":"user"}],` +
		`"model":"gpt-test"}`
	if string(got) != want {
		t.Fatalf("sent\n%s\nwant\n%s", got, want)
	}
}

func TestAskReportsAnAPIError(t *testing.T) {
	c, _ := fakeOpenAI(t, 401, `{"error":{"message":"bad key","type":"invalid_request_error"}}`)

	if _, err := c.Ask(context.Background(), request); err == nil {
		t.Fatal("want an error for a 401, got none")
	}
}

func TestAskReportsAReplyWithNoAnswer(t *testing.T) {
	c, _ := fakeOpenAI(t, 200, `{"id":"c1","object":"chat.completion","created":1,"model":"m","choices":[]}`)

	if _, err := c.Ask(context.Background(), request); err == nil {
		t.Fatal("want an error for a reply with no choices, got none")
	}
}

func TestAskNeedsAModelID(t *testing.T) {
	c, sent := fakeOpenAI(t, 200, reply)
	c.ID = ""

	if _, err := c.Ask(context.Background(), request); err == nil {
		t.Fatal("want an error for an empty ID, got none")
	}
	if len(*sent) != 0 {
		t.Fatal("the request was sent anyway")
	}
}

func TestAskRejectsAnUnknownRole(t *testing.T) {
	c, sent := fakeOpenAI(t, 200, reply)

	_, err := c.Ask(context.Background(), ergon.ModelInput{Messages: []ergon.Message{{Role: "banana", Text: "hi"}}})
	if err == nil {
		t.Fatal("want an error for role banana, got none")
	}
	if len(*sent) != 0 {
		t.Fatal("the request was sent anyway")
	}
}

func chunk(delta, finish string) string {
	return `data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":` + delta + `,"finish_reason":` + finish + `}]}` + "\n\n"
}

var cutOffStream = chunk(`{"role":"assistant","content":""}`, "null") +
	chunk(`{"content":"Go is "}`, "null")

var wholeStream = cutOffStream +
	chunk(`{"content":"a language."}`, "null") +
	chunk(`{}`, `"stop"`) +
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17,"prompt_tokens_details":{"cached_tokens":6}}}` + "\n\n" +
	"data: [DONE]\n\n"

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
	c, sent := fakeOpenAI(t, 200, wholeStream)

	pieces, usage, done, err := collect(c.Stream(context.Background(), request))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pieces, []string{"Go is ", "a language."}) {
		t.Fatalf("pieces = %q", pieces)
	}
	if want := (ergon.Usage{Input: 6, Output: 5, CacheRead: 6}); !done || usage != want {
		t.Fatalf("done = %v, usage = %+v, want %+v", done, usage, want)
	}
	if (*sent)["stream"] != true {
		t.Fatal("the request did not ask for a stream")
	}
	if opts, _ := (*sent)["stream_options"].(map[string]any); opts["include_usage"] != true {
		t.Fatal("the request did not ask for usage")
	}
}

func TestStreamReportsAnAPIError(t *testing.T) {
	c, _ := fakeOpenAI(t, 401, `{"error":{"message":"bad key","type":"invalid_request_error"}}`)

	pieces, _, _, err := collect(c.Stream(context.Background(), request))
	if err == nil || len(pieces) != 0 {
		t.Fatalf("want only an error for a 401, got pieces %q, err %v", pieces, err)
	}
}

func TestStreamReportsAnAnswerThatWasCutOff(t *testing.T) {
	c, _ := fakeOpenAI(t, 200, cutOffStream)

	pieces, _, done, err := collect(c.Stream(context.Background(), request))
	if !slices.Equal(pieces, []string{"Go is "}) {
		t.Fatalf("pieces = %q", pieces)
	}
	if !errors.Is(err, ergon.ErrCutOff) || done {
		t.Fatalf("err = %v, done = %v; want ErrCutOff and no done event", err, done)
	}
}

func TestStreamStopsWhenTheCallerStopsReading(t *testing.T) {
	c, _ := fakeOpenAI(t, 200, wholeStream)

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
	c, sent := fakeOpenAI(t, 200, wholeStream)

	_, _, _, err := collect(c.Stream(context.Background(), ergon.ModelInput{Messages: []ergon.Message{{Role: "banana", Text: "hi"}}}))
	if err == nil {
		t.Fatal("want an error for role banana, got none")
	}
	if len(*sent) != 0 {
		t.Fatal("the request was sent anyway")
	}
}

func TestAskSaysWhenThereIsNoAPIKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")

	_, err := Chat{ID: "gpt-test"}.Ask(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "no API key") {
		t.Fatalf("want a no-API-key error, got %v", err)
	}
}

func TestValidateAcceptsAKeyFromTheEnvironment(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "k")

	if err := (Chat{ID: "gpt-test"}).Validate(); err != nil {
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

func TestAskSendsTheTemperatureEvenAtZero(t *testing.T) {
	c, sent := fakeOpenAI(t, 200, reply)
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
	for _, temp := range []float64{-0.1, 2.1} {
		c := Chat{ID: "m", APIKey: "k", Temperature: &temp}
		if err := c.Validate(); err == nil {
			t.Fatalf("Temperature %v must be refused", temp)
		}
	}
}
