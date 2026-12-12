package ergon

import (
	"context"
	"iter"
)

// Model is one configured model.
type Model interface {
	// Ask waits for the whole answer.
	Ask(ctx context.Context, in ModelInput) (Message, error)

	// Stream gives EventText pieces, then one EventDone; an error ends it.
	Stream(ctx context.Context, in ModelInput) iter.Seq2[Event, error]
}
