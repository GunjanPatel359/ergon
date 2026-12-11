package openai

import (
	"context"
	"encoding/json"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/GunjanPatel359/ergon/ergon"
)

const reply = `{"id":"c1","object":"chat.completion","created":1,"model":"m",
"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Go is a language."}}]}`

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
	want := ergon.Message{Role: ergon.RoleAssistant, Text: "Go is a language."}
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
	"data: [DONE]\n\n"

// collect reads a whole stream: the pieces it gave, and the error that ended it, if any.
func collect(seq iter.Seq2[string, error]) (pieces []string, err error) {
	for piece, e := range seq {
		if e != nil {
			return pieces, e
		}
		pieces = append(pieces, piece)
	}
	return pieces, nil
}

func TestStreamGivesThePiecesInOrder(t *testing.T) {
	c, sent := fakeOpenAI(t, 200, wholeStream)

	pieces, err := collect(c.Stream(context.Background(), request))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pieces, []string{"Go is ", "a language."}) {
		t.Fatalf("pieces = %q", pieces)
	}
	if (*sent)["stream"] != true {
		t.Fatal("the request did not ask for a stream")
	}
}

func TestStreamReportsAnAPIError(t *testing.T) {
	c, _ := fakeOpenAI(t, 401, `{"error":{"message":"bad key","type":"invalid_request_error"}}`)

	pieces, err := collect(c.Stream(context.Background(), request))
	if err == nil || len(pieces) != 0 {
		t.Fatalf("want only an error for a 401, got pieces %q, err %v", pieces, err)
	}
}

func TestStreamReportsAnAnswerThatWasCutOff(t *testing.T) {
	c, _ := fakeOpenAI(t, 200, cutOffStream)

	pieces, err := collect(c.Stream(context.Background(), request))
	if !slices.Equal(pieces, []string{"Go is "}) {
		t.Fatalf("pieces = %q", pieces)
	}
	if err == nil {
		t.Fatal("a cut-off answer must end with an error")
	}
}

func TestStreamStopsWhenTheCallerStopsReading(t *testing.T) {
	c, _ := fakeOpenAI(t, 200, wholeStream)

	var got []string
	for piece, err := range c.Stream(context.Background(), request) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, piece)
		break
	}
	if !slices.Equal(got, []string{"Go is "}) {
		t.Fatalf("got %q", got)
	}
}

func TestStreamRejectsAnUnknownRole(t *testing.T) {
	c, sent := fakeOpenAI(t, 200, wholeStream)

	_, err := collect(c.Stream(context.Background(), ergon.ModelInput{Messages: []ergon.Message{{Role: "banana", Text: "hi"}}}))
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
