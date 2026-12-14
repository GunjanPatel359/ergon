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
	MaxTokens int         // real counts where the history has them, else ~4 characters a token
}

var _ ergon.Compactor = SummarizeWhenLong{}

const instructions = `You maintain the running summary of a conversation between a user and an assistant.
You are given the summary so far and the newest part of the conversation.
Write the new summary: everything from the summary so far, plus what the newest part adds.
- Never drop a name, fact, decision or earlier question because it is old.
- List the user's questions in the order they were asked, one short line each.
- Record what was answered in a few words, not the full answer.
Reply with the summary text only, starting straight with the first fact.
Never write a heading or a label line such as "Summary:", "User's questions:" or "Answered:".`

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
func (c SummarizeWhenLong) Compact(ctx context.Context, messages []ergon.Message, old ergon.Summary) ([]ergon.Message, ergon.Summary, error) {
	if err := c.Validate(); err != nil {
		return nil, old, err
	}
	cut := lastRoundsStart(messages, c.Keep) // the kept rounds start here

	toSend := withSummary(old, messages)
	if size(old, messages) <= c.MaxTokens || cut == 0 {
		return toSend, old, nil
	}

	updated, err := c.summarise(ctx, old, messages[:cut])
	if err != nil {
		return nil, old, err
	}
	return withSummary(updated, messages[cut:]), updated, nil
}

// summarise folds these messages into the old summary.
func (c SummarizeWhenLong) summarise(ctx context.Context, old ergon.Summary, msgs []ergon.Message) (ergon.Summary, error) {
	soFar := old.Text
	if soFar == "" {
		soFar = "(none yet)"
	}

	var request strings.Builder
	fmt.Fprintf(&request, "<summary_so_far>\n%s\n</summary_so_far>\n\n<newest_part>\n", soFar)
	for _, m := range msgs {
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
	return ergon.Summary{Text: answer.Text, Covers: old.Covers + len(msgs), Usage: answer.Usage}, nil
}

// withSummary puts the summary, if any, before the messages.
func withSummary(s ergon.Summary, msgs []ergon.Message) []ergon.Message {
	if s.Covers == 0 {
		return msgs
	}
	first := ergon.Message{Role: ergon.RoleUser, Text: "Summary of the conversation so far:\n" + s.Text}
	return append([]ergon.Message{first}, msgs...)
}

// size counts the next request: the last answer's real count, plus a
// guess for what came after it.
func size(old ergon.Summary, messages []ergon.Message) int {
	for i, message := range slices.Backward(messages) {
		u := message.Usage
		if u == (ergon.Usage{}) {
			continue
		}
		return u.Input + u.CacheRead + u.CacheWrite + u.Output + estimate(messages[i+1:])
	}
	return estimate(withSummary(old, messages))
}

// estimate guesses tokens: about 4 characters each.
func estimate(msgs []ergon.Message) int {
	chars := 0
	for _, m := range msgs {
		chars += len(m.Text)
	}
	return chars / 4
}
