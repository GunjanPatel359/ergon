// Package anthropic lets ergon talk to Claude.
package anthropic

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"strings"

	sdk "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/GunjanPatel359/ergon/ergon"
)

// DefaultMaxTokens is used when Claude.MaxTokens is zero.
const DefaultMaxTokens = 8192

// Claude is one Claude model and its settings.
type Claude struct {
	ID        string // model name
	MaxTokens int    // zero means DefaultMaxTokens
	APIKey    string // empty reads ANTHROPIC_API_KEY
	BaseURL   string // empty means Anthropic's servers
}

var _ ergon.Model = Claude{}

// Validate reports a setting that would make every call fail.
func (c Claude) Validate() error {
	if c.ID == "" {
		return errors.New("anthropic: Claude.ID is empty")
	}
	if c.APIKey == "" && c.BaseURL == "" && os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == "" {
		return errors.New("anthropic: no API key: set ANTHROPIC_API_KEY or Claude.APIKey")
	}
	return nil
}

// Ask waits for the whole answer.
func (c Claude) Ask(ctx context.Context, in ergon.ModelInput) (ergon.Answer, error) {
	p, err := c.params(in)
	if err != nil {
		return ergon.Answer{}, err
	}
	api := c.client()
	reply, err := api.Messages.New(ctx, p)
	if err != nil {
		return ergon.Answer{}, fmt.Errorf("anthropic: %w", err)
	}
	return ergon.Answer{
		Message: ergon.Message{Role: ergon.RoleAssistant, Text: text(reply)},
		Usage:   ergon.Usage{Input: inputTokens(reply.Usage), Output: int(reply.Usage.OutputTokens)},
	}, nil
}

// Stream gives the answer piece by piece.
func (c Claude) Stream(ctx context.Context, in ergon.ModelInput) iter.Seq2[ergon.Event, error] {
	return func(yield func(ergon.Event, error) bool) {
		p, err := c.params(in)
		if err != nil {
			yield(ergon.Event{}, err)
			return
		}
		api := c.client()
		stream := api.Messages.NewStreaming(ctx, p)
		defer func() { _ = stream.Close() }()

		var usage ergon.Usage
		finished := false
		for stream.Next() {
			switch e := stream.Current().AsAny().(type) {
			case sdk.MessageStartEvent:
				usage.Input = inputTokens(e.Message.Usage)
			case sdk.ContentBlockDeltaEvent:
				if d, ok := e.Delta.AsAny().(sdk.TextDelta); ok && d.Text != "" {
					if !yield(ergon.Event{Kind: ergon.EventText, Text: d.Text}, nil) {
						return
					}
				}
			case sdk.MessageDeltaEvent:
				usage.Output = int(e.Usage.OutputTokens)
			case sdk.MessageStopEvent:
				finished = true
			}
		}
		if err := stream.Err(); err != nil {
			yield(ergon.Event{}, fmt.Errorf("anthropic: %w", err))
			return
		}
		if !finished {
			yield(ergon.Event{}, fmt.Errorf("anthropic: %w", ergon.ErrCutOff))
			return
		}
		yield(ergon.Event{Kind: ergon.EventDone, Usage: usage}, nil)
	}
}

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

// params turns a ModelInput into Claude's request.
func (c Claude) params(in ergon.ModelInput) (sdk.MessageNewParams, error) {
	if err := c.Validate(); err != nil {
		return sdk.MessageNewParams{}, err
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

// inputTokens counts everything sent, cached or not.
func inputTokens(u sdk.Usage) int {
	return int(u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens)
}

// text joins the text parts of the reply.
func text(reply *sdk.Message) string {
	var b strings.Builder
	for _, block := range reply.Content {
		if block.Type == "text" {
			b.WriteString(block.Text)
		}
	}
	return b.String()
}
