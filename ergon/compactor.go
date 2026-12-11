package ergon

import "context"

// Summary is a short account of the older part of a conversation.
// A Session holds one, and a Compactor is what writes it.
type Summary struct {
	Text   string // the summary itself
	Covers int    // how many rounds, counted from the start, it covers
}

// Compactor chooses which part of a conversation to send to the model.
//
// It is given a copy of the history and the session's current summary. It
// returns the messages to send and the summary the session should now hold.
// A compactor that writes no summaries returns the one it was given.
type Compactor interface {
	Compact(ctx context.Context, history []Message, old Summary) (send []Message, updated Summary, err error)
}
