// Package agent drives the model-tool loop and streams what happens as typed
// events. A run always ends with exactly one of RunFinished, RunError or
// RunCancelled.
package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/GunjanPatel359/ergon/model"
	"github.com/GunjanPatel359/ergon/tool"
)

const defaultMaxSteps = 8

// ErrStepBudget ends a run that kept calling tools without ever answering.
var ErrStepBudget = errors.New("step budget exhausted")

// Config is how an Agent is built. Provider is required; everything else has a
// working default.
type Config struct {
	Provider  model.Provider
	Tools     *tool.Registry
	System    string
	Model     string
	MaxTokens int
	// MaxSteps caps model turns in one run. Zero means defaultMaxSteps.
	MaxSteps int
}

// Agent runs a conversation against a model, using tools when the model asks.
type Agent struct {
	cfg Config
}

// New builds an Agent. MaxSteps defaults when unset.
func New(cfg Config) *Agent {
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = defaultMaxSteps
	}
	return &Agent{cfg: cfg}
}

// Run drives the model-tool loop and streams what happens. Exactly one of
// RunFinished, RunError or RunCancelled is always the last event, then the
// channel closes.
//
// The caller must read until the channel closes. Cancelling ctx stops the run
// promptly but does not release the caller from draining: the terminal event is
// still delivered.
func (a *Agent) Run(ctx context.Context, input string) <-chan Event {
	out := make(chan Event, 32)
	go a.run(ctx, input, out)
	return out
}

func (a *Agent) run(ctx context.Context, input string, out chan<- Event) {
	defer close(out)
	out <- a.loop(ctx, input, out)
}

// loop runs the conversation and returns the run's terminal event. It never
// sends that event itself, so there is exactly one terminal event per run and
// no path can end the run silently.
func (a *Agent) loop(ctx context.Context, input string, out chan<- Event) Event {
	if !send(ctx, out, Event{Kind: RunStarted}) {
		return Event{Kind: RunCancelled}
	}

	msgs := []model.Message{model.UserText(input)}
	var defs []model.ToolDef
	if a.cfg.Tools != nil {
		defs = a.cfg.Tools.Defs()
	}

	for step := 1; step <= a.cfg.MaxSteps; step++ {
		req := model.Request{
			Model:     a.cfg.Model,
			System:    a.cfg.System,
			Messages:  msgs,
			Tools:     defs,
			MaxTokens: a.cfg.MaxTokens,
		}

		chunks, err := a.cfg.Provider.Stream(ctx, req)
		if err != nil {
			return Event{Kind: RunError, Step: step, Err: fmt.Errorf("provider %s: %w", a.cfg.Provider.ID(), err)}
		}

		var text strings.Builder
		var calls []model.ToolCall
		var usage model.Usage
		var streamErr error
		var complete bool

		for c := range chunks {
			switch c.Kind {
			case model.ChunkText:
				text.WriteString(c.Text)
				if !send(ctx, out, Event{Kind: TextDelta, Step: step, Text: c.Text}) {
					drain(chunks)
					return Event{Kind: RunCancelled, Step: step}
				}
			case model.ChunkToolCall:
				if c.ToolCall != nil {
					calls = append(calls, *c.ToolCall)
				}
			case model.ChunkDone:
				usage = c.Usage
				complete = true
			case model.ChunkError:
				streamErr = c.Err
			}
		}

		// Order matters: cancellation also ends a stream early, and it is not a
		// provider failure.
		if ctx.Err() != nil {
			return Event{Kind: RunCancelled, Step: step}
		}
		if streamErr != nil {
			return Event{Kind: RunError, Step: step, Err: fmt.Errorf("provider %s: %w", a.cfg.Provider.ID(), streamErr)}
		}
		if !complete {
			return Event{Kind: RunError, Step: step, Err: fmt.Errorf("provider %s: stream ended without finishing the turn", a.cfg.Provider.ID())}
		}

		msgs = append(msgs, assistantMessage(text.String(), calls))

		if len(calls) == 0 {
			return Event{Kind: RunFinished, Step: step, Output: text.String(), Usage: usage}
		}

		for _, c := range calls {
			if !send(ctx, out, Event{Kind: ToolCallStarted, Step: step, Call: &c}) {
				return Event{Kind: RunCancelled, Step: step}
			}

			result, err := a.call(ctx, c)
			isErr := err != nil
			if isErr {
				// The model gets the error as the tool's result so it can
				// correct itself. A bad call is not a failed run.
				result = err.Error()
			}

			if !send(ctx, out, Event{Kind: ToolCallFinished, Step: step, Call: &c, Result: result, IsError: isErr}) {
				return Event{Kind: RunCancelled, Step: step}
			}
			msgs = append(msgs, model.ToolResult(c.ID, result, isErr))
		}
	}

	return Event{Kind: RunError, Step: a.cfg.MaxSteps, Err: fmt.Errorf("%w after %d steps", ErrStepBudget, a.cfg.MaxSteps)}
}

func (a *Agent) call(ctx context.Context, c model.ToolCall) (string, error) {
	if a.cfg.Tools == nil {
		return "", fmt.Errorf("%w: %q (this agent has no tools)", tool.ErrUnknownTool, c.Name)
	}
	return a.cfg.Tools.Call(ctx, c)
}

// assistantMessage rebuilds the model's turn as blocks, so the next request
// replays it exactly as the model produced it.
func assistantMessage(text string, calls []model.ToolCall) model.Message {
	m := model.Message{Role: model.RoleAssistant}
	if text != "" {
		m.Blocks = append(m.Blocks, model.Block{Kind: model.BlockText, Text: text})
	}
	for _, c := range calls {
		m.Blocks = append(m.Blocks, model.Block{
			Kind: model.BlockToolUse,
			ID:   c.ID,
			Name: c.Name,
			Args: c.Args,
		})
	}
	return m
}

func send(ctx context.Context, out chan<- Event, e Event) bool {
	select {
	case out <- e:
		return true
	case <-ctx.Done():
		return false
	}
}

func drain(ch <-chan model.Chunk) {
	for range ch {
	}
}
