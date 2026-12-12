// Package compactors holds ways to shorten a long conversation.
package compactors

import (
	"context"
	"errors"
	"slices"

	"github.com/GunjanPatel359/ergon/ergon"
)

// LastRounds sends only the last N rounds.
type LastRounds struct {
	N int // at least 1
}

var _ ergon.Compactor = LastRounds{}

// Validate reports a setting that would make every call fail.
func (c LastRounds) Validate() error {
	if c.N < 1 {
		return errors.New("compactors: LastRounds.N must be at least 1")
	}
	return nil
}

// Compact returns the last N rounds. It writes no summary.
func (c LastRounds) Compact(_ context.Context, history []ergon.Message, old ergon.Summary) ([]ergon.Message, ergon.Summary, error) {
	if err := c.Validate(); err != nil {
		return nil, old, err
	}
	rounds := splitRounds(history)
	if len(rounds) > c.N {
		rounds = rounds[len(rounds)-c.N:]
	}
	return slices.Concat(rounds...), old, nil
}
