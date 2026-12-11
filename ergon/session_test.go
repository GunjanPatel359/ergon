package ergon

import (
	"context"
	"errors"
	"iter"
	"slices"
	"testing"
)

// scripted is a Model that answers from a list and records what it was sent.
type scripted struct {
	replies []string // one per question; each is given in two pieces when streamed
	fail    error    // if set, every question fails (a stream fails after its first piece)
	sent    []ModelInput
}

func (m *scripted) next(in ModelInput) string {
	m.sent = append(m.sent, in)
	return m.replies[len(m.sent)-1]
}

func (m *scripted) Ask(_ context.Context, in ModelInput) (Message, error) {
	reply := m.next(in)
	if m.fail != nil {
		return Message{}, m.fail
	}
	return Message{Role: RoleAssistant, Text: reply}, nil
}

func (m *scripted) Stream(_ context.Context, in ModelInput) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		reply := m.next(in)
		half := len(reply) / 2
		if !yield(reply[:half], nil) {
			return
		}
		if m.fail != nil {
			yield("", m.fail)
			return
		}
		yield(reply[half:], nil)
	}
}

var (
	q1 = Message{Role: RoleUser, Text: "what is Go?"}
	a1 = Message{Role: RoleAssistant, Text: "A language."}
	q2 = Message{Role: RoleUser, Text: "who made it?"}
	a2 = Message{Role: RoleAssistant, Text: "Google."}
)

func TestTheSecondQuestionCarriesTheFirstAndItsAnswer(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m, System: "Be brief."}

	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}
	got, err := s.Ask(context.Background(), q2.Text)
	if err != nil {
		t.Fatal(err)
	}
	if got != a2 {
		t.Fatalf("answer = %+v, want %+v", got, a2)
	}
	if !slices.Equal(m.sent[0].Messages, []Message{q1}) {
		t.Fatalf("first request sent %+v", m.sent[0].Messages)
	}
	if !slices.Equal(m.sent[1].Messages, []Message{q1, a1, q2}) {
		t.Fatalf("second request sent %+v", m.sent[1].Messages)
	}
	if m.sent[1].System != "Be brief." {
		t.Fatalf("system = %q", m.sent[1].System)
	}
	if !slices.Equal(s.Messages(), []Message{q1, a1, q2, a2}) {
		t.Fatalf("remembered %+v", s.Messages())
	}
}

func TestAFailedQuestionIsNotRemembered(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}, fail: errors.New("no network")}
	s := &Session{Model: m}

	if _, err := s.Ask(context.Background(), q1.Text); err == nil {
		t.Fatal("want the model's error, got none")
	}
	if len(s.Messages()) != 0 {
		t.Fatalf("remembered %+v after a failure", s.Messages())
	}
}

func TestStreamRemembersTheWholeAnswer(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m}

	var pieces []string
	for piece, err := range s.Stream(context.Background(), q1.Text) {
		if err != nil {
			t.Fatal(err)
		}
		pieces = append(pieces, piece)
	}
	if len(pieces) != 2 {
		t.Fatalf("pieces = %q, want two", pieces)
	}
	if !slices.Equal(s.Messages(), []Message{q1, a1}) {
		t.Fatalf("remembered %+v", s.Messages())
	}

	for _, err := range s.Stream(context.Background(), q2.Text) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(m.sent[1].Messages, []Message{q1, a1, q2}) {
		t.Fatalf("second request sent %+v", m.sent[1].Messages)
	}
}

func TestAStreamThatFailsIsNotRemembered(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}, fail: errors.New("cut off")}
	s := &Session{Model: m}

	var last error
	for _, err := range s.Stream(context.Background(), q1.Text) {
		last = err
	}
	if last == nil {
		t.Fatal("want the stream's error, got none")
	}
	if len(s.Messages()) != 0 {
		t.Fatalf("remembered %+v after a failure", s.Messages())
	}
}

func TestAStreamYouStopReadingIsNotRemembered(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m}

	for _, err := range s.Stream(context.Background(), q1.Text) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if len(s.Messages()) != 0 {
		t.Fatalf("remembered %+v after stopping early", s.Messages())
	}
}

func TestMessagesGivesACopy(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m}
	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}

	s.Messages()[0].Text = "changed"

	if s.Messages()[0] != q1 {
		t.Fatal("changing the copy changed the session")
	}
}

func TestASessionNeedsAModel(t *testing.T) {
	s := &Session{}

	if _, err := s.Ask(context.Background(), "hi"); err == nil {
		t.Fatal("Ask: want an error with no Model, got none")
	}
	var last error
	for _, err := range s.Stream(context.Background(), "hi") {
		last = err
	}
	if last == nil {
		t.Fatal("Stream: want an error with no Model, got none")
	}
}

// lastOne is a Compactor that sends only the newest message of the history.
type lastOne struct{ fail error }

func (c lastOne) Compact(_ context.Context, history []Message, old Summary) ([]Message, Summary, error) {
	if c.fail != nil {
		return nil, old, c.fail
	}
	history[0].Text = "scribbled on" // a compactor may not change the session
	return history[len(history)-1:], Summary{Text: old.Text + "+", Covers: old.Covers + 1}, nil
}

func TestTheCompactorChoosesWhatIsSentButNotWhatIsRemembered(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m, Compactor: lastOne{}}

	for _, q := range []Message{q1, q2} {
		if _, err := s.Ask(context.Background(), q.Text); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(m.sent[1].Messages, []Message{a1, q2}) {
		t.Fatalf("second request sent %+v", m.sent[1].Messages)
	}
	if !slices.Equal(s.Messages(), []Message{q1, a1, q2, a2}) {
		t.Fatalf("remembered %+v", s.Messages())
	}
}

func TestTheCompactorCanBeChangedBetweenQuestions(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m}
	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}

	s.Compactor = lastOne{}
	if _, err := s.Ask(context.Background(), q2.Text); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.sent[1].Messages, []Message{a1, q2}) {
		t.Fatalf("second request sent %+v", m.sent[1].Messages)
	}
}

func TestACompactorThatFailsStopsTheQuestion(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m}
	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}

	s.Compactor = lastOne{fail: errors.New("no summary")}
	if _, err := s.Ask(context.Background(), q2.Text); err == nil {
		t.Fatal("want the compactor's error, got none")
	}
	if len(m.sent) != 1 || len(s.Messages()) != 2 {
		t.Fatalf("sent %d requests, remembered %+v", len(m.sent), s.Messages())
	}
}

func TestTheSessionKeepsTheSummaryAndHandsItBackNextTime(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text, "third"}}
	s := &Session{Model: m, Compactor: lastOne{}}

	if got := s.Summary(); got != (Summary{}) {
		t.Fatalf("a new session has summary %+v", got)
	}
	for _, q := range []string{q1.Text, q2.Text, "again"} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	// The compactor is not called for the first question: there is no history yet.
	if got, want := s.Summary(), (Summary{Text: "++", Covers: 2}); got != want {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
}

func TestAFailedCompactorLeavesTheSummaryAlone(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m, Compactor: lastOne{}}
	for _, q := range []string{q1.Text, q2.Text} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	before := s.Summary()

	s.Compactor = lastOne{fail: errors.New("no summary")}
	if _, err := s.Ask(context.Background(), "again"); err == nil {
		t.Fatal("want the compactor's error, got none")
	}
	if s.Summary() != before {
		t.Fatalf("summary changed to %+v", s.Summary())
	}
}
