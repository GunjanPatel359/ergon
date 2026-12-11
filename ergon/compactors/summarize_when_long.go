package compactors

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/GunjanPatel359/ergon/ergon"
)

// SummarizeWhenLong sends the whole conversation until it is estimated to be
// more than MaxTokens. Then it summarises the old part and sends the summary
// with the last Keep rounds word for word. This is pi's compaction.
type SummarizeWhenLong struct {
	Model     ergon.Model // who writes the summary; can be a cheaper model
	Keep      int         // recent rounds left word for word after summarising
	MaxTokens int         // summarise once what would be sent is estimated above this
}

var _ ergon.Compactor = SummarizeWhenLong{}

const instructions = `You maintain the running summary of a conversation between a user and an assistant.
You are given the summary so far and the newest part of the conversation.
Write the new summary: everything from the summary so far, plus what the newest part adds.
- Never drop a name, fact, decision or earlier question because it is old.
- List the user's questions in the order they were asked, one short line each.
- Record what was answered in a few words, not the full answer.
Reply with the summary text only. No heading, no label, no comments about the conversation.`

// Compact summarises the old part if the conversation has grown long.
func (c SummarizeWhenLong) Compact(ctx context.Context, history []ergon.Message, old ergon.Summary) ([]ergon.Message, ergon.Summary, error) {
	if c.Keep < 0 || c.MaxTokens < 1 {
		return nil, old, errors.New("compactors: SummarizeWhenLong needs Keep of 0 or more and MaxTokens of 1 or more")
	}
	rounds := splitRounds(history)
	if old.Covers < 0 || old.Covers > len(rounds) {
		return nil, old, errors.New("compactors: the summary does not fit this history")
	}

	// The rounds the summary does not cover yet. The oldest of them can be
	// summarised; the last Keep must stay word for word.
	waiting := rounds[old.Covers:]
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

// summarise asks the Model for a new summary: the old one plus these rounds.
func (c SummarizeWhenLong) summarise(ctx context.Context, old ergon.Summary, rounds [][]ergon.Message) (ergon.Summary, error) {
	if c.Model == nil {
		return old, errors.New("compactors: SummarizeWhenLong.Model is not set")
	}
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

// withSummary returns the messages to send: the summary, if there is one,
// then the rounds word for word.
func withSummary(s ergon.Summary, rounds [][]ergon.Message) []ergon.Message {
	msgs := slices.Concat(rounds...)
	if s.Covers == 0 {
		return msgs
	}
	first := ergon.Message{Role: ergon.RoleUser, Text: "Summary of the conversation so far:\n" + s.Text}
	return append([]ergon.Message{first}, msgs...)
}

// estimate guesses the size of msgs in tokens: about 4 characters each.
func estimate(msgs []ergon.Message) int {
	chars := 0
	for _, m := range msgs {
		chars += len(m.Text)
	}
	return chars / 4
}
