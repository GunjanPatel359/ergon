package anthropic

import (
	sdk "github.com/anthropics/anthropic-sdk-go"

	"github.com/GunjanPatel359/ergon/model"
)

// params maps our Request onto the SDK's.
func params(req model.Request) sdk.MessageNewParams {
	p := sdk.MessageNewParams{
		Model:     req.Model,
		MaxTokens: int64(req.MaxTokens),
	}
	if p.Model == "" {
		p.Model = DefaultModel
	}
	if p.MaxTokens <= 0 {
		p.MaxTokens = DefaultMaxTokens
	}
	if req.System != "" {
		p.System = []sdk.TextBlockParam{{Text: req.System}}
	}

	for _, m := range req.Messages {
		if m.Text == "" {
			continue
		}
		text := sdk.NewTextBlock(m.Text)
		if m.Role == model.RoleAssistant {
			p.Messages = append(p.Messages, sdk.NewAssistantMessage(text))
		} else {
			p.Messages = append(p.Messages, sdk.NewUserMessage(text))
		}
	}
	return p
}
