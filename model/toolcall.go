package model

import (
	"encoding/json"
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
