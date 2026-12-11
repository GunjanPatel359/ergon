// Package anthropic lets ergon talk to Claude.
package anthropic

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"

	sdk "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/GunjanPatel359/ergon/ergon"
)

// DefaultMaxTokens is used when Claude.MaxTokens is zero.
const DefaultMaxTokens = 8192

// Claude is one Claude model and its settings.
type Claude struct {
	ID        string // the model name, e.g. "claude-opus-5"
	MaxTokens int    // the longest answer allowed; zero means DefaultMaxTokens
	APIKey    string // empty means read ANTHROPIC_API_KEY
	BaseURL   string // empty means Anthropic's own servers
}

var _ ergon.Model = Claude{}

// Ask sends the request to Claude and waits for the whole answer.
func (c Claude) Ask(ctx context.Context, in ergon.ModelInput) (ergon.Message, error) {
	p, err := c.params(in)
	if err != nil {
		return ergon.Message{}, err
	}
	api := c.client()
	reply, err := api.Messages.New(ctx, p)
	if err != nil {
		return ergon.Message{}, fmt.Errorf("anthropic: %w", err)
	}
	return ergon.Message{Role: ergon.RoleAssistant, Text: text(reply)}, nil
}

// Stream sends the request to Claude and gives the answer piece by piece.
func (c Claude) Stream(ctx context.Context, in ergon.ModelInput) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		p, err := c.params(in)
		if err != nil {
			yield("", err)
			return
		}
		api := c.client()
		stream := api.Messages.NewStreaming(ctx, p)
		defer func() { _ = stream.Close() }()

		finished := false
		for stream.Next() {
			switch e := stream.Current().AsAny().(type) {
			case sdk.ContentBlockDeltaEvent:
				if d, ok := e.Delta.AsAny().(sdk.TextDelta); ok && d.Text != "" {
					if !yield(d.Text, nil) {
						return
					}
				}
			case sdk.MessageStopEvent:
				finished = true
			}
		}
		if err := stream.Err(); err != nil {
			yield("", fmt.Errorf("anthropic: %w", err))
			return
		}
		if !finished {
			yield("", errors.New("anthropic: the answer was cut off"))
		}
	}
}

// client builds the SDK client from the settings.
func (c Claude) client() sdk.Client {
	var opts []option.RequestOption
	if c.APIKey != "" {
		opts = append(opts, option.WithAPIKey(c.APIKey))
	}
	if c.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(c.BaseURL))
	}
	return sdk.NewClient(opts...)
}

// params turns our ModelInput into the shape Claude expects.
func (c Claude) params(in ergon.ModelInput) (sdk.MessageNewParams, error) {
	if c.ID == "" {
		return sdk.MessageNewParams{}, errors.New("anthropic: Claude.ID is empty")
	}
	p := sdk.MessageNewParams{Model: c.ID, MaxTokens: DefaultMaxTokens}
	if c.MaxTokens > 0 {
		p.MaxTokens = int64(c.MaxTokens)
	}
	if in.System != "" {
		p.System = []sdk.TextBlockParam{{Text: in.System}}
	}
	for _, m := range in.Messages {
		block := sdk.NewTextBlock(m.Text)
		switch m.Role {
		case ergon.RoleUser:
			p.Messages = append(p.Messages, sdk.NewUserMessage(block))
		case ergon.RoleAssistant:
			p.Messages = append(p.Messages, sdk.NewAssistantMessage(block))
		default:
			return p, fmt.Errorf("anthropic: unknown role %q", m.Role)
		}
	}
	return p, nil
}

// text joins the text parts of Claude's reply.
func text(reply *sdk.Message) string {
	var b strings.Builder
	for _, block := range reply.Content {
		if block.Type == "text" {
			b.WriteString(block.Text)
		}
	}
	return b.String()
}
