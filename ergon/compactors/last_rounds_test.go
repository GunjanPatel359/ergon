package compactors

import (
	"context"
	"slices"
	"testing"

	"github.com/GunjanPatel359/ergon/ergon"
)

func user(s string) ergon.Message      { return ergon.Message{Role: ergon.RoleUser, Text: s} }
func assistant(s string) ergon.Message { return ergon.Message{Role: ergon.RoleAssistant, Text: s} }

var history = []ergon.Message{
	user("q1"), assistant("a1"),
	user("q2"), assistant("a2"),
	user("q3"), assistant("a3"),
}

func TestLastRoundsKeepsOnlyTheLastN(t *testing.T) {
	got, _, err := LastRounds{N: 2}.Compact(context.Background(), history, ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, history[2:]) {
		t.Fatalf("got %+v", got)
	}
}

func TestLastRoundsAlwaysStartsWithAQuestion(t *testing.T) {
	for n := 1; n <= 4; n++ {
		got, _, err := LastRounds{N: n}.Compact(context.Background(), history, ergon.Summary{})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Role != ergon.RoleUser {
			t.Fatalf("N=%d: starts with %+v", n, got[0])
		}
	}
}

func TestLastRoundsSendsEverythingWhenThereAreFewerRounds(t *testing.T) {
	got, _, err := LastRounds{N: 10}.Compact(context.Background(), history, ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, history) {
		t.Fatalf("got %+v", got)
	}
}

func TestLastRoundsNeedsAtLeastOne(t *testing.T) {
	if _, _, err := (LastRounds{}).Compact(context.Background(), history, ergon.Summary{}); err == nil {
		t.Fatal("want an error for N = 0, got none")
	}
}

func TestLastRoundsHandsTheSummaryBackUnchanged(t *testing.T) {
	old := ergon.Summary{Text: "earlier", Covers: 1}

	_, got, err := LastRounds{N: 1}.Compact(context.Background(), history, old)
	if err != nil {
		t.Fatal(err)
	}
	if got != old {
		t.Fatalf("summary = %+v, want %+v", got, old)
	}
}

func TestAHistoryThatStartsWithAnAnswerIsStillOneRound(t *testing.T) {
	h := []ergon.Message{assistant("hello"), user("q1"), assistant("a1")}

	got, _, err := LastRounds{N: 1}.Compact(context.Background(), h, ergon.Summary{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, h[1:]) {
		t.Fatalf("got %+v", got)
	}
}
