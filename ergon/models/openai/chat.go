// Package openai lets ergon talk to OpenAI models.
package openai

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"github.com/GunjanPatel359/ergon/ergon"
)

// Chat is one OpenAI chat model and its settings.
type Chat struct {
	ID        string // the model name, as OpenAI spells it
	MaxTokens int    // the longest answer allowed; zero means OpenAI's default
	APIKey    string // empty means read OPENAI_API_KEY
	BaseURL   string // empty means OpenAI's own servers
}

var _ ergon.Model = Chat{}

// Ask sends the request to OpenAI and waits for the whole answer.
func (c Chat) Ask(ctx context.Context, in ergon.ModelInput) (ergon.Message, error) {
	p, err := c.params(in)
	if err != nil {
		return ergon.Message{}, err
	}
	api := c.client()
	reply, err := api.Chat.Completions.New(ctx, p)
	if err != nil {
		return ergon.Message{}, fmt.Errorf("openai: %w", err)
	}
	if len(reply.Choices) == 0 {
		return ergon.Message{}, errors.New("openai: the reply had no answer in it")
	}
	return ergon.Message{Role: ergon.RoleAssistant, Text: reply.Choices[0].Message.Content}, nil
}

// Stream sends the request to OpenAI and gives the answer piece by piece.
func (c Chat) Stream(ctx context.Context, in ergon.ModelInput) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		p, err := c.params(in)
		if err != nil {
			yield("", err)
			return
		}
		api := c.client()
		stream := api.Chat.Completions.NewStreaming(ctx, p)
		defer func() { _ = stream.Close() }()

		finished := false
		for stream.Next() {
			chunk := stream.Current()
			if len(chunk.Choices) == 0 {
				continue
			}
			choice := chunk.Choices[0]
			if choice.Delta.Content != "" {
				if !yield(choice.Delta.Content, nil) {
					return
				}
			}
			if choice.FinishReason != "" {
				finished = true
			}
		}
		if err := stream.Err(); err != nil {
			yield("", fmt.Errorf("openai: %w", err))
			return
		}
		if !finished {
			yield("", errors.New("openai: the answer was cut off"))
		}
	}
}

// client builds the SDK client from the settings.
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

// params turns our ModelInput into the shape OpenAI expects.
func (c Chat) params(in ergon.ModelInput) (sdk.ChatCompletionNewParams, error) {
	if c.ID == "" {
		return sdk.ChatCompletionNewParams{}, errors.New("openai: Chat.ID is empty")
	}
	if c.APIKey == "" && c.BaseURL == "" && os.Getenv("OPENAI_API_KEY") == "" {
		return sdk.ChatCompletionNewParams{}, errors.New("openai: no API key: set OPENAI_API_KEY or Chat.APIKey")
	}
	p := sdk.ChatCompletionNewParams{Model: c.ID}
	if c.MaxTokens > 0 {
		p.MaxCompletionTokens = sdk.Int(int64(c.MaxTokens))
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
