// Package openai lets ergon talk to OpenAI models.
package openai

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"os"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"github.com/GunjanPatel359/ergon/ergon"
)

// Chat is one OpenAI chat model and its settings.
type Chat struct {
	ID          string   // model name
	MaxTokens   int      // zero means OpenAI's default
	Temperature *float64 // nil means OpenAI's default; 0 to 2
	APIKey      string   // empty reads OPENAI_API_KEY
	BaseURL     string   // empty means OpenAI's servers
}

var _ ergon.Model = Chat{}

// Validate reports a setting that would make every call fail.
func (c Chat) Validate() error {
	if c.ID == "" {
		return errors.New("openai: Chat.ID is empty")
	}
	if c.APIKey == "" && c.BaseURL == "" && os.Getenv("OPENAI_API_KEY") == "" {
		return errors.New("openai: no API key: set OPENAI_API_KEY or Chat.APIKey")
	}
	if c.Temperature != nil && (*c.Temperature < 0 || *c.Temperature > 2) {
		return errors.New("openai: Chat.Temperature must be between 0 and 2")
	}
	return nil
}

// Ask waits for the whole answer.
func (c Chat) Ask(ctx context.Context, in ergon.ModelInput) (ergon.Message, error) {
	p, err := c.params(in)
	if err != nil {
		return ergon.Message{}, err
	}
	api := c.client()
	reply, err := api.Chat.Completions.New(ctx, p)
	if err != nil {
		return ergon.Message{}, classify(err)
	}
	if len(reply.Choices) == 0 {
		return ergon.Message{}, errors.New("openai: the reply had no answer in it")
	}
	return ergon.Message{Role: ergon.RoleAssistant, Text: reply.Choices[0].Message.Content, Usage: usage(reply.Usage)}, nil
}

// Stream gives the answer piece by piece.
func (c Chat) Stream(ctx context.Context, in ergon.ModelInput) iter.Seq2[ergon.Event, error] {
	return func(yield func(ergon.Event, error) bool) {
		p, err := c.params(in)
		if err != nil {
			yield(ergon.Event{}, err)
			return
		}
		p.StreamOptions.IncludeUsage = sdk.Bool(true) // usage comes in a last chunk
		api := c.client()
		stream := api.Chat.Completions.NewStreaming(ctx, p)
		defer func() { _ = stream.Close() }()

		var used ergon.Usage
		finished := false
		for stream.Next() {
			chunk := stream.Current()
			if chunk.Usage.TotalTokens > 0 {
				used = usage(chunk.Usage)
			}
			if len(chunk.Choices) == 0 {
				continue
			}
			choice := chunk.Choices[0]
			if choice.Delta.Content != "" {
				if !yield(ergon.Event{Kind: ergon.EventText, Text: choice.Delta.Content}, nil) {
					return
				}
			}
			if choice.FinishReason != "" {
				finished = true
			}
		}
		if err := stream.Err(); err != nil {
			yield(ergon.Event{}, classify(err))
			return
		}
		if !finished {
			yield(ergon.Event{}, fmt.Errorf("openai: %w", ergon.ErrCutOff))
			return
		}
		yield(ergon.Event{Kind: ergon.EventDone, Usage: used}, nil)
	}
}

func (c Chat) client() sdk.Client {
	var opts []option.RequestOption
	if c.APIKey != "" {
		opts = append(opts, option.WithAPIKey(c.APIKey))
	}
	if c.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(c.BaseURL))
	}
	return sdk.NewClient(opts...)
}

// params turns a ModelInput into OpenAI's request.
func (c Chat) params(in ergon.ModelInput) (sdk.ChatCompletionNewParams, error) {
	if err := c.Validate(); err != nil {
		return sdk.ChatCompletionNewParams{}, err
	}
	p := sdk.ChatCompletionNewParams{Model: c.ID}
	if c.MaxTokens > 0 {
		p.MaxCompletionTokens = sdk.Int(int64(c.MaxTokens))
	}
	if c.Temperature != nil {
		p.Temperature = sdk.Float(*c.Temperature)
	}
	if in.System != "" {
		p.Messages = append(p.Messages, sdk.SystemMessage(in.System))
	}
	for _, m := range in.Messages {
		switch m.Role {
		case ergon.RoleUser:
			p.Messages = append(p.Messages, sdk.UserMessage(m.Text))
		case ergon.RoleAssistant:
			p.Messages = append(p.Messages, sdk.AssistantMessage(m.Text))
		default:
			return p, fmt.Errorf("openai: unknown role %q", m.Role)
		}
	}
	return p, nil
}

// usage turns OpenAI's token counts into ergon's.
func usage(u sdk.CompletionUsage) ergon.Usage {
	read := int(u.PromptTokensDetails.CachedTokens)
	written := int(u.PromptTokensDetails.CacheWriteTokens)
	return ergon.Usage{
		Input:      int(u.PromptTokens) - read - written, // OpenAI counts both inside the prompt
		Output:     int(u.CompletionTokens),
		CacheRead:  read,
		CacheWrite: written,
	}
}

// classify wraps an API failure, marking it transient when a retry could work.
func classify(err error) error {
	err = fmt.Errorf("openai: %w", err)
	var api *sdk.Error
	if errors.As(err, &api) {
		if api.StatusCode == http.StatusRequestTimeout || api.StatusCode == http.StatusTooManyRequests || api.StatusCode >= http.StatusInternalServerError {
			return ergon.Transient(err)
		}
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return ergon.Transient(err) // the request never got an answer
}
