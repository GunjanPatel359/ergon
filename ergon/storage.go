package ergon

import "context"

// Storage keeps a session's history across runs.
type Storage interface {
	// AppendRound writes a finished round; first is the index of its
	// first message in the full history.
	AppendRound(ctx context.Context, session string, first int, msgs []Message) error

	// SaveSummary also keeps the session's running usage total.
	SaveSummary(ctx context.Context, session string, s Summary, total Usage) error

	// Load brings the summary, the usage total, and the newest
	// messages: everything after the summary, or the last tail
	// messages when tail is not negative.
	Load(ctx context.Context, session string, tail int) (Loaded, error)
}

// Loaded is what Storage.Load brings back.
type Loaded struct {
	Start    int // index of Messages[0] in the full history
	Messages []Message
	Summary  Summary
	Usage    Usage // the running total
}

// A Tailer is a Compactor that never sends more than the newest Tail
// messages; the Session then loads only that many.
type Tailer interface {
	Tail() int
}
