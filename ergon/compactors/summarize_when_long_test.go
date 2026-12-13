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

// writer is a fake Model: it answers "S1", "S2", ... and records each request.
type writer struct {
	asked []string
	fail  error
	cost  ergon.Usage
}

func (w *writer) Ask(_ context.Context, in ergon.ModelInput) (ergon.Message, error) {
	if w.fail != nil {
		return ergon.Message{}, w.fail
	}
	w.asked = append(w.asked, in.Messages[0].Text)
	answer := assistant(fmt.Sprintf("S%d", len(w.asked)))
	answer.Usage = w.cost
	return answer, nil
}

func (w *writer) Stream(context.Context, ergon.ModelInput) iter.Seq2[ergon.Event, error] {
	panic("a compactor does not stream")
}

// chat returns n rounds of 40-character messages: about 20 tokens a round.
func chat(n int) []ergon.Message {
	var h []ergon.Message
	for i := 1; i <= n; i++ {
		h = append(h, user(pad(fmt.Sprintf("q%d", i))), assistant(pad(fmt.Sprintf("a%d", i))))
	}
	return h
}

func pad(s string) string { return s + strings.Repeat(".", 40-len(s)) }

func TestSummarizeWhenLong_Compact(t *testing.T) {
	tests := []struct {
		name      string
		rounds    int
		old       ergon.Summary
		keep      int
		maxTokens int

		wantSummary  ergon.Summary
		wantFromLine int // messages from this index on are sent word for word
		wantCalls    int
	}{
		{
			name: "at the limit everything is sent", rounds: 5, keep: 2, maxTokens: 100,
		},
		{
			name: "over the limit the old rounds are summarised", rounds: 6, keep: 2, maxTokens: 100,
			wantSummary: ergon.Summary{Text: "S1", Covers: 8}, wantFromLine: 8, wantCalls: 1,
		},
		{
			name: "between summaries the old one is reused", rounds: 7, keep: 2, maxTokens: 100,
			old:         ergon.Summary{Text: "S1", Covers: 8},
			wantSummary: ergon.Summary{Text: "S1", Covers: 8}, wantFromLine: 8,
		},
		{
			name: "a long summary counts towards the limit", rounds: 4, keep: 1, maxTokens: 100,
			old:         ergon.Summary{Text: strings.Repeat("x", 400), Covers: 4},
			wantSummary: ergon.Summary{Text: "S1", Covers: 6}, wantFromLine: 6, wantCalls: 1,
		},
		{
			name: "only kept rounds are left, so they are sent as they are", rounds: 2, keep: 2, maxTokens: 10,
		},
		{
			name: "Keep of zero summarises every round", rounds: 3, keep: 0, maxTokens: 10,
			wantSummary: ergon.Summary{Text: "S1", Covers: 6}, wantFromLine: 6, wantCalls: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &writer{}
			history := chat(tt.rounds)
			c := SummarizeWhenLong{Model: w, Keep: tt.keep, MaxTokens: tt.maxTokens}

			sent, summary, err := c.Compact(context.Background(), history[tt.old.Covers:], tt.old)
			if err != nil {
				t.Fatal(err)
			}

			want := history[tt.wantFromLine:]
			if tt.wantSummary.Covers > 0 {
				first := user("Summary of the conversation so far:\n" + tt.wantSummary.Text)
				want = append([]ergon.Message{first}, want...)
			}
			if !slices.Equal(sent, want) {
				t.Errorf("sent %+v\nwant %+v", sent, want)
			}
			if summary != tt.wantSummary {
				t.Errorf("summary = %+v, want %+v", summary, tt.wantSummary)
			}
			if len(w.asked) != tt.wantCalls {
				t.Errorf("summary calls = %d, want %d", len(w.asked), tt.wantCalls)
			}
		})
	}
}

func TestSummarizeWhenLong_Compact_Errors(t *testing.T) {
	ok := &writer{}
	old := ergon.Summary{Text: "S", Covers: 2}

	tests := []struct {
		name    string
		c       SummarizeWhenLong
		old     ergon.Summary
		wantErr string
	}{
		{name: "the summary call fails", c: SummarizeWhenLong{Model: &writer{fail: errors.New("no network")}, Keep: 1, MaxTokens: 10}, old: old, wantErr: "writing the summary"},
		{name: "no Model", c: SummarizeWhenLong{Keep: 1, MaxTokens: 10}, old: old, wantErr: "Model is not set"},
		{name: "negative Keep", c: SummarizeWhenLong{Model: ok, Keep: -1, MaxTokens: 10}, old: old, wantErr: "needs Keep"},
		{name: "no MaxTokens", c: SummarizeWhenLong{Model: ok, Keep: 1}, old: old, wantErr: "needs Keep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sent, summary, err := tt.c.Compact(context.Background(), chat(6)[tt.old.Covers:], tt.old)

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want one containing %q", err, tt.wantErr)
			}
			if sent != nil || summary != tt.old {
				t.Errorf("sent %+v, summary %+v; want nothing sent and the old summary", sent, summary)
			}
		})
	}
}

func TestSummarizeWhenLong_WritesOnlyNowAndThen(t *testing.T) {
	w := &writer{}
	c := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 100}
	summary := ergon.Summary{}
	var wroteAt []int

	for n := 1; n <= 9; n++ {
		before := len(w.asked)
		var err error
		if _, summary, err = c.Compact(context.Background(), chat(n)[summary.Covers:], summary); err != nil {
			t.Fatal(err)
		}
		if len(w.asked) > before {
			wroteAt = append(wroteAt, n)
		}
	}

	if !slices.Equal(wroteAt, []int{6, 9}) {
		t.Errorf("wrote a summary at rounds %v, want [6 9]", wroteAt)
	}
	if want := (ergon.Summary{Text: "S2", Covers: 14}); summary != want {
		t.Errorf("summary = %+v, want %+v", summary, want)
	}
}

func TestSummarizeWhenLong_UsesTheRealTokenCount(t *testing.T) {
	tests := []struct {
		name      string
		rounds    int
		keep      int
		at        int         // which message carries the count
		usage     ergon.Usage // the count; MaxTokens is always 100
		wantCalls int
	}{
		{name: "a small real count overrules a long-looking chat", rounds: 6, keep: 2, at: 11, usage: ergon.Usage{Input: 80, Output: 10}},
		{name: "a large input summarises a short-looking chat", rounds: 3, keep: 1, at: 5, usage: ergon.Usage{Input: 110, Output: 2}, wantCalls: 1},
		{name: "cache reads count as sent", rounds: 3, keep: 1, at: 5, usage: ergon.Usage{Input: 60, Output: 2, CacheRead: 50}, wantCalls: 1},
		{name: "cache writes count as sent", rounds: 3, keep: 1, at: 5, usage: ergon.Usage{Input: 60, Output: 2, CacheWrite: 50}, wantCalls: 1},
		{name: "the answer itself counts", rounds: 3, keep: 1, at: 5, usage: ergon.Usage{Input: 60, Output: 52}, wantCalls: 1},
		{name: "messages after the counted answer are estimated", rounds: 6, keep: 2, at: 7, usage: ergon.Usage{Input: 90, Output: 5}, wantCalls: 1},
		{name: "a short estimated tail stays under the limit", rounds: 6, keep: 2, at: 7, usage: ergon.Usage{Input: 50, Output: 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &writer{}
			history := chat(tt.rounds)
			history[tt.at].Usage = tt.usage
			c := SummarizeWhenLong{Model: w, Keep: tt.keep, MaxTokens: 100}

			if _, _, err := c.Compact(context.Background(), history, ergon.Summary{}); err != nil {
				t.Fatal(err)
			}
			if len(w.asked) != tt.wantCalls {
				t.Errorf("summary calls = %d, want %d", len(w.asked), tt.wantCalls)
			}
		})
	}
}

func TestSummarizeWhenLong_TheNewestCountWins(t *testing.T) {
	w := &writer{}
	history := chat(6)
	history[7].Usage = ergon.Usage{Input: 200, Output: 9} // older and bigger; must lose
	history[11].Usage = ergon.Usage{Input: 80, Output: 10}
	c := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 100}

	if _, _, err := c.Compact(context.Background(), history, ergon.Summary{}); err != nil {
		t.Fatal(err)
	}
	if len(w.asked) != 0 {
		t.Errorf("summary calls = %d, want 0: the newest answer says 90 tokens", len(w.asked))
	}
}

func TestSummarizeWhenLong_SummaryCarriesWhatItCost(t *testing.T) {
	w := &writer{cost: ergon.Usage{Input: 90, Output: 8, CacheRead: 4, CacheWrite: 2}}
	c := SummarizeWhenLong{Model: w, Keep: 1, MaxTokens: 10}

	_, summary, err := c.Compact(context.Background(), chat(3), ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Usage != w.cost {
		t.Errorf("summary usage = %+v, want %+v", summary.Usage, w.cost)
	}
}

func TestSummarizeWhenLong_SummaryRequest(t *testing.T) {
	w := &writer{}
	old := ergon.Summary{Text: "the user is Gunjan", Covers: 2}
	c := SummarizeWhenLong{Model: w, Keep: 2, MaxTokens: 10}

	if _, _, err := c.Compact(context.Background(), chat(4)[old.Covers:], old); err != nil {
		t.Fatal(err)
	}

	asked := w.asked[0]
	for _, want := range []string{"the user is Gunjan", "user: q2", "assistant: a2"} {
		if !strings.Contains(asked, want) {
			t.Errorf("the request lacks %q:\n%s", want, asked)
		}
	}
	for _, not := range []string{"q1", "q3", "q4"} {
		if strings.Contains(asked, not) {
			t.Errorf("the request should not contain %s:\n%s", not, asked)
		}
	}
}
