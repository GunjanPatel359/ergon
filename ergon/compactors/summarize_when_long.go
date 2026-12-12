package compactors

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/GunjanPatel359/ergon/ergon"
)

// SummarizeWhenLong sends everything until it passes MaxTokens, then a
// summary and the last Keep rounds.
type SummarizeWhenLong struct {
	Model     ergon.Model // writes the summary
	Keep      int         // recent rounds left word for word
	MaxTokens int         // estimated, about 4 characters a token
}

var _ ergon.Compactor = SummarizeWhenLong{}

const instructions = `You maintain the running summary of a conversation between a user and an assistant.
You are given the summary so far and the newest part of the conversation.
Write the new summary: everything from the summary so far, plus what the newest part adds.
- Never drop a name, fact, decision or earlier question because it is old.
- List the user's questions in the order they were asked, one short line each.
- Record what was answered in a few words, not the full answer.
Reply with the summary text only. No heading, no label, no comments about the conversation.`

// Validate reports a setting that would make every call fail.
func (c SummarizeWhenLong) Validate() error {
	if c.Keep < 0 || c.MaxTokens < 1 {
		return errors.New("compactors: SummarizeWhenLong needs Keep of 0 or more and MaxTokens of 1 or more")
	}
	if c.Model == nil {
		return errors.New("compactors: SummarizeWhenLong.Model is not set")
	}
	return nil
}

// Compact summarises old rounds once the estimate passes MaxTokens.
func (c SummarizeWhenLong) Compact(ctx context.Context, history []ergon.Message, old ergon.Summary) ([]ergon.Message, ergon.Summary, error) {
	if err := c.Validate(); err != nil {
		return nil, old, err
	}
	rounds := splitRounds(history)
	if old.Covers < 0 || old.Covers > len(rounds) {
		return nil, old, errors.New("compactors: the summary does not fit this history")
	}

	waiting := rounds[old.Covers:] // not in the summary yet
	canSummarise := len(waiting) - c.Keep

	toSend := withSummary(old, waiting)
	if estimate(toSend) <= c.MaxTokens || canSummarise <= 0 {
		return toSend, old, nil
	}

	updated, err := c.summarise(ctx, old, waiting[:canSummarise])
	if err != nil {
		return nil, old, err
	}
	return withSummary(updated, waiting[canSummarise:]), updated, nil
}

// summarise folds these rounds into the old summary.
func (c SummarizeWhenLong) summarise(ctx context.Context, old ergon.Summary, rounds [][]ergon.Message) (ergon.Summary, error) {
	soFar := old.Text
	if soFar == "" {
		soFar = "(none yet)"
	}

	var request strings.Builder
	fmt.Fprintf(&request, "<summary_so_far>\n%s\n</summary_so_far>\n\n<newest_part>\n", soFar)
	for _, m := range slices.Concat(rounds...) {
		fmt.Fprintf(&request, "%s: %s\n", m.Role, m.Text)
	}
	request.WriteString("</newest_part>")

	answer, err := c.Model.Ask(ctx, ergon.ModelInput{
		System:   instructions,
		Messages: []ergon.Message{{Role: ergon.RoleUser, Text: request.String()}},
	})
	if err != nil {
		return old, fmt.Errorf("compactors: writing the summary: %w", err)
	}
	return ergon.Summary{Text: answer.Text, Covers: old.Covers + len(rounds)}, nil
}

// withSummary puts the summary, if any, before the rounds.
func withSummary(s ergon.Summary, rounds [][]ergon.Message) []ergon.Message {
	msgs := slices.Concat(rounds...)
	if s.Covers == 0 {
		return msgs
	}
	first := ergon.Message{Role: ergon.RoleUser, Text: "Summary of the conversation so far:\n" + s.Text}
	return append([]ergon.Message{first}, msgs...)
}

// estimate guesses tokens: about 4 characters each.
func estimate(msgs []ergon.Message) int {
	chars := 0
	for _, m := range msgs {
		chars += len(m.Text)
	}
	return chars / 4
}
