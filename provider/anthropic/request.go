package anthropic

import (
	"encoding/json"
	"fmt"

	sdk "github.com/anthropics/anthropic-sdk-go"

	"github.com/GunjanPatel359/ergon/model"
)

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
