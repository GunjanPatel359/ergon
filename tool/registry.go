package tool

import (
	"context"
	"errors"
	"fmt"

	"github.com/GunjanPatel359/ergon/model"
)

// Errors a Call can fail with. Both are reported back to the model as a tool
// result so it can correct itself.
var (
	ErrUnknownTool = errors.New("unknown tool")
	ErrDenied      = errors.New("denied")
)

// Gate decides whether a call may run. It sees the tool's name and class, so a
// policy can be as coarse as "no writes" or as fine as one name at a time.
type Gate interface {
	Allow(name string, class Class) error
}

// AllowAll permits every tool. Suitable for tests and trusted scripts.
type AllowAll struct{}

// Allow permits everything.
func (AllowAll) Allow(string, Class) error { return nil }

// ReadOnly permits reads and refuses everything else.
type ReadOnly struct{}

// Allow permits reads and refuses everything else.
func (ReadOnly) Allow(name string, class Class) error {
	if class == ClassRead {
		return nil
	}
	return fmt.Errorf("%w: %q is a %s tool and this run is read-only", ErrDenied, name, class)
}

// Registry is the set of tools a run may use, behind a Gate. Every call goes
// through Call, so nothing can reach a handler without passing the gate.
type Registry struct {
	gate  Gate
	tools map[string]Tool
	order []string
}

// NewRegistry collects tools behind a gate. A nil gate means ReadOnly, so a
// forgotten gate fails closed. It panics on a duplicate tool name.
func NewRegistry(gate Gate, tools ...Tool) *Registry {
	if gate == nil {
		gate = ReadOnly{}
	}
	r := &Registry{gate: gate, tools: make(map[string]Tool, len(tools))}
	for _, t := range tools {
		if _, dup := r.tools[t.Name]; dup {
			panic(fmt.Sprintf("tool: %q registered twice", t.Name))
		}
		r.tools[t.Name] = t
		r.order = append(r.order, t.Name)
	}
	return r
}

// Defs is what the model is told exists, in registration order. Denied tools
// are still advertised: the gate decides what runs, not what the model knows.
func (r *Registry) Defs() []model.ToolDef {
	defs := make([]model.ToolDef, 0, len(r.order))
	for _, name := range r.order {
		defs = append(defs, r.tools[name].Def())
	}
	return defs
}

// Lookup finds a tool by name without running it or consulting the gate.
func (r *Registry) Lookup(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Len is how many tools are registered.
func (r *Registry) Len() int { return len(r.order) }

// Call runs one tool call, after the gate allows it. This is the only path to
// a handler.
func (r *Registry) Call(ctx context.Context, c model.ToolCall) (string, error) {
	t, ok := r.tools[c.Name]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownTool, c.Name)
	}
	if err := r.gate.Allow(t.Name, t.Class); err != nil {
		return "", err
	}
	return t.Handler(ctx, c.Args)
}
