// Package model is the provider seam: the vocabulary that every model backend
// and the run loop share. Messages are lists of content blocks so a reasoning
// model's thinking can round-trip with its signature intact, and every call
// streams.
package model

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// ToolCall is the model asking for a tool to run.
type ToolCall struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

// ToolDef is a tool as offered to the model. Parameters is a JSON Schema
// object: no $ref, no union types, or strict providers reject it.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
}

// Request is one call to a provider.
type Request struct {
	Model       string
	System      string
	Messages    []Message
	Tools       []ToolDef
	MaxTokens   int
	Temperature float64
}

// Usage is what a turn cost.
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// ChunkKind is what a streamed Chunk carries.
type ChunkKind uint8

// The kinds of chunk a provider stream can carry.
const (
	ChunkText ChunkKind = iota
	ChunkToolCall
	ChunkDone
	ChunkError
)

var chunkKindNames = []string{"text", "tool_call", "done", "error"}

func (k ChunkKind) String() string {
	if int(k) < len(chunkKindNames) {
		return chunkKindNames[k]
	}
	return fmt.Sprintf("ChunkKind(%d)", uint8(k))
}

// MarshalJSON writes the kind as a snake_case name.
func (k ChunkKind) MarshalJSON() ([]byte, error) {
	if int(k) >= len(chunkKindNames) {
		return nil, fmt.Errorf("model: unknown chunk kind %d", uint8(k))
	}
	return json.Marshal(k.String())
}

// UnmarshalJSON reads a snake_case name and rejects what it does not know.
func (k *ChunkKind) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	i := slices.Index(chunkKindNames, s)
	if i < 0 {
		return fmt.Errorf("model: unknown chunk kind %q", s)
	}
	*k = ChunkKind(i)
	return nil
}

// Chunk is one event in a provider stream. A stream ends with either ChunkDone,
// carrying the stop reason and the turn's usage, or ChunkError, carrying the
// reason it could not finish. A stream that ends with neither is truncated and
// the consumer must treat it as a failure.
type Chunk struct {
	Kind     ChunkKind `json:"kind"`
	Text     string    `json:"text,omitempty"`
	ToolCall *ToolCall `json:"tool_call,omitempty"`
	Usage    Usage     `json:"usage,omitzero"`
	Stop     string    `json:"stop,omitempty"`

	// Err is set on ChunkError. It does not marshal; a transport that needs to
	// carry it across a wire sends its message as text.
	Err error `json:"-"`
}

// Provider is a model backend. Every call streams; a non-streaming backend
// returns a stream of one chunk.
type Provider interface {
	ID() string
	Stream(ctx context.Context, req Request) (<-chan Chunk, error)
}
