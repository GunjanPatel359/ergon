package ergon

import (
	"context"
	"iter"
)

// Answer is a model's reply and what it cost.
type Answer struct {
	Message
	Usage Usage
}

// Model is one configured model.
type Model interface {
	// Ask waits for the whole answer.
	Ask(ctx context.Context, in ModelInput) (Answer, error)

	// Stream gives EventText pieces, then one EventDone; an error ends it.
	Stream(ctx context.Context, in ModelInput) iter.Seq2[Event, error]
}
