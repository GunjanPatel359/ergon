package ergon

import "errors"

// EventKind says what an Event reports.
type EventKind string

// The kinds of event, in the order a Session gives them.
const (
	EventStarted    EventKind = "started"
	EventSummarised EventKind = "summarised" // only when the summary changed
	EventText       EventKind = "text"
	EventDone       EventKind = "done"
)

// Event is one thing that happened while answering a question.
type Event struct {
	Kind    EventKind
	Text    string  // EventText
	Summary Summary // EventSummarised
	Usage   Usage   // EventDone
}

// Usage counts the tokens of one answer, as the model reported them.
type Usage struct {
	Input      int // sent, not from the cache
	Output     int
	CacheRead  int // sent, read from the cache
	CacheWrite int // sent, written to the cache
}

// Add returns the sum of two usages.
func (u Usage) Add(v Usage) Usage {
	return Usage{
		Input:      u.Input + v.Input,
		Output:     u.Output + v.Output,
		CacheRead:  u.CacheRead + v.CacheRead,
		CacheWrite: u.CacheWrite + v.CacheWrite,
	}
}

// ErrCutOff means the answer stopped before the model finished it.
var ErrCutOff = errors.New("the answer was cut off")
