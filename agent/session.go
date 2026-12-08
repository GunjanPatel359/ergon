package agent

import (
	"context"
	"slices"

	"github.com/GunjanPatel359/ergon/model"
)

// Session is a conversation that remembers. Each Send continues where the last
// one left off, so the model sees the whole exchange.
//
// A Session is not safe for concurrent use, and one Send must be drained to the
// close of its channel before the next: that read is what publishes the turn to
// the transcript.
type Session struct {
	a    *Agent
	msgs []model.Message
}

// NewSession starts an empty conversation on this agent.
func (a *Agent) NewSession() *Session { return &Session{a: a} }

// Messages is the conversation so far, oldest first.
func (s *Session) Messages() []model.Message { return slices.Clone(s.msgs) }

// Send adds input to the conversation and streams the run it causes. A run that
// does not finish leaves the transcript untouched, so a failed turn can be
// retyped rather than poisoning the history.
func (s *Session) Send(ctx context.Context, input string) <-chan Event {
	out := make(chan Event, 32)
	next := append(slices.Clone(s.msgs), model.UserText(input))

	go func() {
		defer close(out)
		e, transcript := s.a.loop(ctx, next, out)
		if e.Kind == RunFinished {
			s.msgs = transcript
		}
		out <- e
	}()

	return out
}
