package ergon

import "context"

// Summary stands in for the oldest messages of a conversation.
type Summary struct {
	Text   string
	Covers int   // messages, counted from the start
	Usage  Usage // what writing it cost
}

// Compactor chooses what part of a conversation is sent.
type Compactor interface {
	// Compact gets the messages not yet in the summary; it returns what to send.
	// It runs on every question, even while there are no messages yet.
	Compact(ctx context.Context, messages []Message, old Summary) (send []Message, updated Summary, err error)
}
