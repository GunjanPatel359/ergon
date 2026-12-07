// Package tool turns typed Go functions into tools a model can call, with their
// JSON Schema reflected from the argument struct. Every tool declares what it
// does - read, write or exec - and a Gate decides centrally what may run.
package tool

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/GunjanPatel359/ergon/model"
)

// Class is what a tool does, which is what a Gate decides on. It is set by
// whoever defines the tool, never by the model and never by a remote server.
type Class uint8

// What a tool does, from the Gate's point of view.
const (
	ClassRead Class = iota
	ClassWrite
	ClassExec
)

var classNames = []string{"read", "write", "exec"}

func (c Class) String() string {
	if int(c) < len(classNames) {
		return classNames[c]
	}
	return fmt.Sprintf("Class(%d)", uint8(c))
}

// Handler runs a tool against raw JSON arguments from the model.
type Handler func(ctx context.Context, args json.RawMessage) (string, error)

// Tool is one callable capability offered to a model.
type Tool struct {
	Name        string
	Description string
	Class       Class
	Params      map[string]any
	Handler     Handler
}

// Def is the tool as the model is told about it.
func (t Tool) Def() model.ToolDef {
	return model.ToolDef{Name: t.Name, Description: t.Description, Parameters: t.Params}
}

// New turns a typed Go function into a tool. A is reflected into the schema the
// model sees, and arguments are decoded into A before fn runs.
//
// Bad JSON from the model and a panic inside fn both come back as errors, so a
// misbehaving model or a buggy handler cannot kill the run.
func New[A any](name, description string, class Class, fn func(context.Context, A) (string, error)) Tool {
	return Tool{
		Name:        name,
		Description: description,
		Class:       class,
		Params:      SchemaOf[A](),
		Handler: func(ctx context.Context, raw json.RawMessage) (out string, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("tool %q panicked: %v", name, r)
				}
			}()

			var args A
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &args); err != nil {
					return "", fmt.Errorf("tool %q got arguments that are not valid JSON for its schema: %w", name, err)
				}
			}
			return fn(ctx, args)
		},
	}
}
