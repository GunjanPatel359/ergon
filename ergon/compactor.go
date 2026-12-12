package ergon

import "context"

// Summary stands in for the older rounds of a conversation.
type Summary struct {
	Text   string
	Covers int // rounds, counted from the start
}

// Compactor chooses what part of a conversation is sent.
type Compactor interface {
	// Compact returns the messages to send and the summary to keep.
	Compact(ctx context.Context, history []Message, old Summary) (send []Message, updated Summary, err error)
}
