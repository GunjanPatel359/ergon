// Package anthropic implements model.Provider against the Claude Messages API,
// using Anthropic's official Go SDK so the wire format stays their problem.
package anthropic

import (
	"context"
	"encoding/json"
	"fmt"

	sdk "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/anthropics/anthropic-sdk-go/packages/ssestream"

	"github.com/GunjanPatel359/ergon/model"
)

// DefaultModel is used when a Request does not name one.
const DefaultModel = "claude-opus-5"

// DefaultMaxTokens is used when a Request does not set a limit. The API
// requires max_tokens, and streaming has no HTTP timeout pressure, so the
// default is generous rather than cautious.
const DefaultMaxTokens = 64000

// Client is a model.Provider backed by the Claude Messages API.
type Client struct {
	api sdk.Client
}

// New builds a provider. With no options the SDK resolves credentials itself,
// from ANTHROPIC_API_KEY or a logged-in profile.
func New(opts ...option.RequestOption) *Client {
	return &Client{api: sdk.NewClient(opts...)}
}

// ID identifies this provider in events and stored runs.
func (c *Client) ID() string { return "anthropic" }

// Stream sends one turn and streams the reply. An HTTP-level failure such as a
// 401 or 429 is returned as an error here; a failure after the stream has
// started arrives as a ChunkError.
func (c *Client) Stream(ctx context.Context, req model.Request) (<-chan model.Chunk, error) {
	params, err := params(req)
	if err != nil {
		return nil, err
	}

	stream := c.api.Messages.NewStreaming(ctx, params)

	// Pull the first event here, not in the goroutine, so an auth failure or a
	// 429 is returned as an error instead of becoming a stream that closes
	// with nothing in it.
	first := stream.Next()
	if !first {
		if err := stream.Err(); err != nil {
			return nil, fmt.Errorf("anthropic: %w", err)
		}
	}

	out := make(chan model.Chunk, 16)
	go c.pump(ctx, stream, first, out)
	return out, nil
}

type eventStream = ssestream.Stream[sdk.MessageStreamEventUnion]

func (c *Client) pump(ctx context.Context, stream *eventStream, haveFirst bool, out chan<- model.Chunk) {
	defer close(out)

	var msg sdk.Message

	handle := func() bool {
		event := stream.Current()
		if err := msg.Accumulate(event); err != nil {
			return send(ctx, out, model.Chunk{Kind: model.ChunkError, Err: fmt.Errorf("anthropic: %w", err)})
		}

		switch e := event.AsAny().(type) {
		case sdk.ContentBlockDeltaEvent:
			if d, ok := e.Delta.AsAny().(sdk.TextDelta); ok && d.Text != "" {
				return send(ctx, out, model.Chunk{Kind: model.ChunkText, Text: d.Text})
			}

		case sdk.ContentBlockStopEvent:
			// A tool call is only usable once its arguments have fully
			// arrived, which is what closing the block means.
			if call, ok := toolCallAt(msg, int(e.Index)); ok {
				return send(ctx, out, model.Chunk{Kind: model.ChunkToolCall, ToolCall: &call})
			}

		case sdk.MessageStopEvent:
			return send(ctx, out, model.Chunk{
				Kind:  model.ChunkDone,
				Stop:  string(msg.StopReason),
				Usage: model.Usage{InputTokens: int(msg.Usage.InputTokens), OutputTokens: int(msg.Usage.OutputTokens)},
			})
		}
		return true
	}

	if haveFirst && !handle() {
		return
	}
	for stream.Next() {
		if !handle() {
			return
		}
	}

	if err := stream.Err(); err != nil {
		send(ctx, out, model.Chunk{Kind: model.ChunkError, Err: fmt.Errorf("anthropic: %w", err)})
	}
}

func toolCallAt(msg sdk.Message, i int) (model.ToolCall, bool) {
	if i < 0 || i >= len(msg.Content) {
		return model.ToolCall{}, false
	}
	use, ok := msg.Content[i].AsAny().(sdk.ToolUseBlock)
	if !ok {
		return model.ToolCall{}, false
	}

	args := json.RawMessage(use.JSON.Input.Raw())
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	return model.ToolCall{ID: use.ID, Name: use.Name, Args: args}, true
}

func params(req model.Request) (sdk.MessageNewParams, error) {
	p := sdk.MessageNewParams{
		Model:     or(req.Model, DefaultModel),
		MaxTokens: int64(orInt(req.MaxTokens, DefaultMaxTokens)),
	}

	if req.System != "" {
		p.System = []sdk.TextBlockParam{{Text: req.System}}
	}
	if req.Temperature != 0 {
		p.Temperature = sdk.Float(req.Temperature)
	}

	for _, m := range req.Messages {
		if m.Role == model.RoleSystem {
			continue // the system prompt is a separate field, not a turn
		}
		blocks, err := blocks(m)
		if err != nil {
			return p, err
		}
		if len(blocks) == 0 {
			continue
		}
		// A tool result is not its own role on the wire: it rides on a user turn.
		if m.Role == model.RoleAssistant {
			p.Messages = append(p.Messages, sdk.NewAssistantMessage(blocks...))
		} else {
			p.Messages = append(p.Messages, sdk.NewUserMessage(blocks...))
		}
	}

	for _, t := range req.Tools {
		tool, err := toolParam(t)
		if err != nil {
			return p, err
		}
		p.Tools = append(p.Tools, sdk.ToolUnionParam{OfTool: &tool})
	}

	return p, nil
}

func blocks(m model.Message) ([]sdk.ContentBlockParamUnion, error) {
	var out []sdk.ContentBlockParamUnion
	for _, b := range m.Blocks {
		switch b.Kind {
		case model.BlockText:
			if b.Text != "" {
				out = append(out, sdk.NewTextBlock(b.Text))
			}
		case model.BlockThinking:
			// Signature goes back exactly as it arrived or the turn is rejected.
			out = append(out, sdk.NewThinkingBlock(b.Signature, b.Text))
		case model.BlockToolUse:
			args := any(json.RawMessage(`{}`))
			if len(b.Args) > 0 {
				args = b.Args
			}
			out = append(out, sdk.NewToolUseBlock(b.ID, args, b.Name))
		case model.BlockToolResult:
			out = append(out, sdk.NewToolResultBlock(b.ID, b.Content, b.IsError))
		case model.BlockImage:
			return nil, fmt.Errorf("anthropic: image blocks are not implemented yet")
		default:
			return nil, fmt.Errorf("anthropic: unknown block kind %v", b.Kind)
		}
	}
	return out, nil
}

func toolParam(t model.ToolDef) (sdk.ToolParam, error) {
	p := sdk.ToolParam{Name: t.Name}
	if t.Description != "" {
		p.Description = sdk.String(t.Description)
	}

	schema := sdk.ToolInputSchemaParam{ExtraFields: map[string]any{}}
	for k, v := range t.Parameters {
		switch k {
		case "type":
			// always "object"; the SDK supplies it
		case "properties":
			schema.Properties = v
		case "required":
			req, err := stringList(v)
			if err != nil {
				return p, fmt.Errorf("anthropic: tool %q: required: %w", t.Name, err)
			}
			schema.Required = req
		default:
			schema.ExtraFields[k] = v
		}
	}
	p.InputSchema = schema
	return p, nil
}

// stringList coerces a schema's "required" list, which arrives as []any after a
// JSON round trip and as []string when built in Go.
func stringList(v any) ([]string, error) {
	switch list := v.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%#v is not a string", item)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%#v is not a list", v)
	}
}

func send(ctx context.Context, out chan<- model.Chunk, c model.Chunk) bool {
	select {
	case out <- c:
		return true
	case <-ctx.Done():
		return false
	}
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func orInt(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return v
}
