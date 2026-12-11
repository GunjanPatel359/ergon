// Package compactors holds ready-made ways to shorten a long conversation.
package compactors

import (
	"context"
	"errors"
	"slices"

	"github.com/GunjanPatel359/ergon/ergon"
)

// LastRounds sends only the last N rounds. A round is one question and the
// answer to it, so what is sent always starts with a question.
type LastRounds struct {
	N int // how many rounds to send; must be at least 1
}

var _ ergon.Compactor = LastRounds{}

// Compact returns the last N rounds of history. It writes no summary.
func (c LastRounds) Compact(_ context.Context, history []ergon.Message, old ergon.Summary) ([]ergon.Message, ergon.Summary, error) {
	if c.N < 1 {
		return nil, old, errors.New("compactors: LastRounds.N must be at least 1")
	}
	rounds := splitRounds(history)
	if len(rounds) > c.N {
		rounds = rounds[len(rounds)-c.N:]
	}
	return slices.Concat(rounds...), old, nil
}
