package compactors

import (
	"context"
	"slices"
	"testing"

	"github.com/GunjanPatel359/ergon/ergon"
)

func user(s string) ergon.Message      { return ergon.Message{Role: ergon.RoleUser, Text: s} }
func assistant(s string) ergon.Message { return ergon.Message{Role: ergon.RoleAssistant, Text: s} }

func TestLastRounds_Compact(t *testing.T) {
	three := []ergon.Message{
		user("q1"), assistant("a1"),
		user("q2"), assistant("a2"),
		user("q3"), assistant("a3"),
	}
	greeted := []ergon.Message{assistant("hello"), user("q1"), assistant("a1")}

	tests := []struct {
		name    string
		n       int
		history []ergon.Message
		want    []ergon.Message
		wantErr bool
	}{
		{name: "keeps the last round", n: 1, history: three, want: three[4:]},
		{name: "keeps the last two rounds", n: 2, history: three, want: three[2:]},
		{name: "fewer rounds than N sends everything", n: 10, history: three, want: three},
		{name: "a leading answer is dropped with its round", n: 1, history: greeted, want: greeted[1:]},
		{name: "N of zero is an error", n: 0, history: three, wantErr: true},
		{name: "N of zero is an error even before any history", n: 0, wantErr: true},
		{name: "an empty history is sent as it is", n: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old := ergon.Summary{Text: "earlier", Covers: 1}

			got, summary, err := LastRounds{N: tt.n}.Compact(context.Background(), tt.history, old)

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("sent %+v, want %+v", got, tt.want)
			}
			if summary != old {
				t.Errorf("summary = %+v, want it unchanged", summary)
			}
		})
	}
}

func TestLastRounds_TailIsTwoMessagesARoundAndOneSpare(t *testing.T) {
	if got := (LastRounds{N: 2}).Tail(); got != 5 {
		t.Fatalf("Tail() = %d, want 5", got)
	}
}
