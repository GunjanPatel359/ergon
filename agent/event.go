package agent

import (
	"fmt"

	"github.com/GunjanPatel359/ergon/model"
)

// EventKind is what happened.
type EventKind uint8

// The events a turn can emit. Exactly one of RunFinished, RunError or
// RunCancelled is always last.
const (
	RunStarted EventKind = iota
	TextDelta
	RunFinished
	RunError
	RunCancelled
)

var eventKindNames = []string{"run_started", "text_delta", "run_finished", "run_error", "run_cancelled"}

func (k EventKind) String() string {
	if int(k) < len(eventKindNames) {
		return eventKindNames[k]
	}
	return fmt.Sprintf("EventKind(%d)", uint8(k))
}

// Event is one thing that happened during a turn. Which fields are set depends
// on Kind; the rest are zero.
type Event struct {
	Kind   EventKind
	Text   string      // TextDelta: the next piece of the answer
	Output string      // RunFinished: the whole answer
	Usage  model.Usage // RunFinished
	Err    error       // RunError
}
