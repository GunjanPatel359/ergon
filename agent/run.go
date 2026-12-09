package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/GunjanPatel359/ergon/model"
)

// Run asks the model one question and streams what happens. Exactly one of
// RunFinished, RunError or RunCancelled is always the last event, then the
// channel closes.
//
// The caller must read until the channel closes. Cancelling ctx stops the run
// promptly but does not release the caller from draining: the terminal event is
// still delivered.
func (a *Agent) Run(ctx context.Context, input string) <-chan Event {
	out := make(chan Event, 32)
	go func() {
		defer close(out)
		e, _ := a.turn(ctx, []model.Message{model.UserText(input)}, out)
		out <- e
	}()
	return out
}

// turn sends the conversation to the model and streams the answer. It returns
// the terminal event, plus the conversation with the answer appended when the
// turn finished. It never sends the terminal event itself, so there is exactly
// one per run and no path can end silently.
func (a *Agent) turn(ctx context.Context, msgs []model.Message, out chan<- Event) (Event, []model.Message) {
	if !send(ctx, out, Event{Kind: RunStarted}) {
		return Event{Kind: RunCancelled}, msgs
	}

	chunks, err := a.cfg.Provider.Stream(ctx, model.Request{
		Model:     a.cfg.Model,
		System:    a.cfg.System,
		Messages:  msgs,
		MaxTokens: a.cfg.MaxTokens,
	})
	if err != nil {
		return a.failed(err), msgs
	}

	var text strings.Builder
	var usage model.Usage
	var streamErr error
	var complete bool

	for c := range chunks {
		switch c.Kind {
		case model.ChunkText:
			text.WriteString(c.Text)
			if !send(ctx, out, Event{Kind: TextDelta, Text: c.Text}) {
				drain(chunks)
				return Event{Kind: RunCancelled}, msgs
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
		return Event{Kind: RunCancelled}, msgs
	}
	if streamErr != nil {
		return a.failed(streamErr), msgs
	}
	if !complete {
		return a.failed(fmt.Errorf("stream ended without finishing the turn")), msgs
	}

	answer := text.String()
	return Event{Kind: RunFinished, Output: answer, Usage: usage}, append(msgs, model.AssistantText(answer))
}

func (a *Agent) failed(err error) Event {
	return Event{Kind: RunError, Err: fmt.Errorf("provider %s: %w", a.cfg.Provider.ID(), err)}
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
