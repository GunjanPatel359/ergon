package compactors

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/GunjanPatel359/ergon/ergon"
)

// writer is a Model that writes summaries "S1", "S2", ... and records what it was asked.
type writer struct {
	asked []string
	fail  error
}

func (w *writer) Ask(_ context.Context, in ergon.ModelInput) (ergon.Message, error) {
	if w.fail != nil {
		return ergon.Message{}, w.fail
	}
	w.asked = append(w.asked, in.Messages[0].Text)
	return assistant(fmt.Sprintf("S%d", len(w.asked))), nil
}

func (w *writer) Stream(context.Context, ergon.ModelInput) iter.Seq2[string, error] {
	panic("a compactor does not stream")
}

// chat returns n rounds. Every message is 40 characters, so a round is about 20 tokens.
func chat(n int) []ergon.Message {
	var h []ergon.Message
	for i := 1; i <= n; i++ {
		h = append(h, user(pad(fmt.Sprintf("q%d", i))), assistant(pad(fmt.Sprintf("a%d", i))))
	}
	return h
}

func pad(s string) string { return s + strings.Repeat(".", 40-len(s)) }

func summaryMessage(text string) ergon.Message {
	return user("Summary of the conversation so far:\n" + text)
}

func TestItSendsEverythingWhileTheChatIsSmall(t *testing.T) {
	w := &writer{}

	// 5 rounds are about 100 tokens: at the limit, not over it.
	sent, sum, err := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 100}.Compact(context.Background(), chat(5), ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sent, chat(5)) || sum != (ergon.Summary{}) || len(w.asked) != 0 {
		t.Fatalf("sent %d messages, summary %+v, calls %d", len(sent), sum, len(w.asked))
	}
}

func TestOverTheLimitItSendsASummaryAndTheLastRounds(t *testing.T) {
	w := &writer{}
	h := chat(6)

	sent, sum, err := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 100}.Compact(context.Background(), h, ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if want := append([]ergon.Message{summaryMessage("S1")}, h[8:]...); !slices.Equal(sent, want) {
		t.Fatalf("sent %+v", sent)
	}
	if want := (ergon.Summary{Text: "S1", Covers: 4}); sum != want {
		t.Fatalf("summary = %+v, want %+v", sum, want)
	}
}

func TestItOnlyWritesASummaryNowAndThen(t *testing.T) {
	w := &writer{}
	c := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 100}
	sum := ergon.Summary{}
	var wroteAt []int

	for n := 1; n <= 9; n++ {
		before := len(w.asked)
		var err error
		if _, sum, err = c.Compact(context.Background(), chat(n), sum); err != nil {
			t.Fatal(err)
		}
		if len(w.asked) > before {
			wroteAt = append(wroteAt, n)
		}
	}
	if !slices.Equal(wroteAt, []int{6, 9}) {
		t.Fatalf("wrote a summary at rounds %v, want [6 9]", wroteAt)
	}
	if want := (ergon.Summary{Text: "S2", Covers: 7}); sum != want {
		t.Fatalf("summary = %+v, want %+v", sum, want)
	}
}

func TestBetweenSummariesItSendsTheOldSummaryAndWhatItDoesNotCover(t *testing.T) {
	w := &writer{}
	h := chat(7)
	old := ergon.Summary{Text: "S1", Covers: 4}

	sent, sum, err := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 100}.Compact(context.Background(), h, old)
	if err != nil {
		t.Fatal(err)
	}
	if want := append([]ergon.Message{summaryMessage("S1")}, h[8:]...); !slices.Equal(sent, want) || sum != old || len(w.asked) != 0 {
		t.Fatalf("sent %+v, summary %+v, calls %d", sent, sum, len(w.asked))
	}
}

func TestANewSummaryBuildsOnTheOldOneAndReadsOnlyTheNewRounds(t *testing.T) {
	w := &writer{}
	old := ergon.Summary{Text: "the user is Gunjan", Covers: 1}

	_, sum, err := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 10}.Compact(context.Background(), chat(4), old)
	if err != nil {
		t.Fatal(err)
	}
	asked := w.asked[0]
	if !strings.Contains(asked, "the user is Gunjan") || !strings.Contains(asked, "user: q2") || !strings.Contains(asked, "assistant: a2") {
		t.Fatalf("the summary request lacks the old summary or round 2:\n%s", asked)
	}
	for _, not := range []string{"q1", "q3", "q4"} {
		if strings.Contains(asked, not) {
			t.Fatalf("the summary request should not contain %s:\n%s", not, asked)
		}
	}
	if sum.Covers != 2 {
		t.Fatalf("covers = %d, want 2", sum.Covers)
	}
}

func TestTheSizeOfTheSummaryCountsToo(t *testing.T) {
	w := &writer{}
	// 2 rounds not covered are about 40 tokens; the long summary pushes it over 100.
	old := ergon.Summary{Text: strings.Repeat("x", 400), Covers: 2}

	_, sum, err := SummarizeWhenLong{Model: w, Keep: 1, MaxTokens: 100}.Compact(context.Background(), chat(4), old)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.asked) != 1 || sum.Covers != 3 {
		t.Fatalf("calls %d, covers %d; want 1 and 3", len(w.asked), sum.Covers)
	}
}

func TestWhenOnlyTheKeptRoundsAreLeftItSendsThemAsTheyAre(t *testing.T) {
	w := &writer{}
	h := chat(2)

	sent, _, err := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 10}.Compact(context.Background(), h, ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sent, h) || len(w.asked) != 0 {
		t.Fatalf("sent %d messages, calls %d", len(sent), len(w.asked))
	}
}

func TestKeepZeroSummarisesEveryRound(t *testing.T) {
	w := &writer{}

	sent, sum, err := SummarizeWhenLong{Model: w, MaxTokens: 10}.Compact(context.Background(), chat(3), ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sent, []ergon.Message{summaryMessage("S1")}) || sum.Covers != 3 {
		t.Fatalf("sent %+v, summary %+v", sent, sum)
	}
	if !strings.Contains(w.asked[0], "assistant: a3") {
		t.Fatalf("the last round was not summarised:\n%s", w.asked[0])
	}
}

func TestAFailedSummaryIsAnErrorAndKeepsTheOldSummary(t *testing.T) {
	old := ergon.Summary{Text: "S", Covers: 1}
	w := &writer{fail: errors.New("no network")}

	_, sum, err := SummarizeWhenLong{Model: w, Keep: 1, MaxTokens: 10}.Compact(context.Background(), chat(6), old)
	if err == nil || sum != old {
		t.Fatalf("err %v, summary %+v", err, sum)
	}
}

func TestSummarisingNeedsAModel(t *testing.T) {
	_, _, err := SummarizeWhenLong{Keep: 1, MaxTokens: 10}.Compact(context.Background(), chat(6), ergon.Summary{})
	if err == nil || !strings.Contains(err.Error(), "Model") {
		t.Fatalf("want an error about Model, got %v", err)
	}
}

func TestBadSettingsAreErrors(t *testing.T) {
	w := &writer{}
	for name, c := range map[string]SummarizeWhenLong{
		"negative Keep": {Model: w, Keep: -1, MaxTokens: 10},
		"no MaxTokens":  {Model: w, Keep: 1},
	} {
		_, _, err := c.Compact(context.Background(), chat(6), ergon.Summary{})
		if err == nil || !strings.Contains(err.Error(), "needs Keep") {
			t.Fatalf("%s: want an error about the settings, got %v", name, err)
		}
	}
}

func TestASummaryThatDoesNotFitTheHistory(t *testing.T) {
	w := &writer{}
	c := SummarizeWhenLong{Model: w, Keep: 1, MaxTokens: 10}

	if _, _, err := c.Compact(context.Background(), chat(6), ergon.Summary{Text: "S", Covers: -1}); err == nil {
		t.Fatal("want an error for a negative Covers, got none")
	}
	if _, _, err := c.Compact(context.Background(), chat(3), ergon.Summary{Text: "S", Covers: 9}); err == nil {
		t.Fatal("want an error for a summary of more rounds than there are, got none")
	}
}
