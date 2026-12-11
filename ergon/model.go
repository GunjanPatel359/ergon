package ergon

import (
	"context"
	"iter"
)

// Model is one configured model that can answer a ModelInput.
// anthropic.Claude and openai.Chat both implement it.
type Model interface {
	// Ask waits for the whole answer.
	Ask(ctx context.Context, in ModelInput) (Message, error)

	// Stream gives the answer piece by piece, as the model writes it.
	// An error ends the stream and arrives as the last pair.
	Stream(ctx context.Context, in ModelInput) iter.Seq2[string, error]
}
