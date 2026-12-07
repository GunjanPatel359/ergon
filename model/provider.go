package model

import (
	"context"
)

// Request is one call to a provider.
type Request struct {
	Model       string
	System      string
	Messages    []Message
	Tools       []ToolDef
	MaxTokens   int
	Temperature float64
}

// Provider is a model backend. Every call streams; a non-streaming backend
// returns a stream of one chunk.
type Provider interface {
	ID() string
	Stream(ctx context.Context, req Request) (<-chan Chunk, error)
}
