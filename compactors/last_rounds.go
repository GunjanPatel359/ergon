// Package compactors holds ways to shorten a long conversation.
package compactors

import (
	"context"
	"errors"

	"github.com/GunjanPatel359/ergon/ergon"
)

// LastRounds sends only the last N rounds.
type LastRounds struct {
	N int // at least 1
}

var _ ergon.Compactor = LastRounds{}
var _ ergon.Tailer = LastRounds{}

// Validate reports a setting that would make every call fail.
func (c LastRounds) Validate() error {
	if c.N < 1 {
		return errors.New("compactors: LastRounds.N must be at least 1")
	}
	return nil
}

// Tail reports the most messages Compact can send: N rounds of two,
// and one spare so a round cut by the window is seen whole.
func (c LastRounds) Tail() int {
	return 2*c.N + 1
}

// Compact returns the last N rounds. It writes no summary.
func (c LastRounds) Compact(_ context.Context, messages []ergon.Message, old ergon.Summary) ([]ergon.Message, ergon.Summary, error) {
	if err := c.Validate(); err != nil {
		return nil, old, err
	}
	return messages[lastRoundsStart(messages, c.N):], old, nil
}

// lastRoundsStart returns where the last n rounds begin; a question starts a round.
func lastRoundsStart(msgs []ergon.Message, n int) int {
	start := len(msgs)
	for n > 0 && start > 0 {
		start--
		if msgs[start].Role == ergon.RoleUser {
			n--
		}
	}
	return start
}
