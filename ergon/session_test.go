package ergon

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
)

// scripted is a fake Model: it answers from a list and records what it was sent.
type scripted struct {
	replies []string // one per question; streamed in two pieces
	fail    error    // every question fails; a stream fails after its first piece
	noDone  bool     // a stream ends without EventDone
	sent    []ModelInput
}

var cost = Usage{Input: 10, Output: 3, CacheRead: 5, CacheWrite: 2} // what every scripted answer costs

func (m *scripted) next(in ModelInput) string {
	m.sent = append(m.sent, in)
	return m.replies[len(m.sent)-1]
}

func (m *scripted) Ask(_ context.Context, in ModelInput) (Message, error) {
	reply := m.next(in)
	if m.fail != nil {
		return Message{}, m.fail
	}
	return Message{Role: RoleAssistant, Text: reply, Usage: cost}, nil
}

func (m *scripted) Stream(_ context.Context, in ModelInput) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		reply := m.next(in)
		half := len(reply) / 2
		if !yield(Event{Kind: EventText, Text: reply[:half]}, nil) {
			return
		}
		if m.fail != nil {
			yield(Event{}, m.fail)
			return
		}
		if !yield(Event{Kind: EventText, Text: reply[half:]}, nil) || m.noDone {
			return
		}
		yield(Event{Kind: EventDone, Usage: cost}, nil)
	}
}

// kinds reads a whole stream and returns the kind of each event.
func kinds(t *testing.T, seq iter.Seq2[Event, error]) []EventKind {
	t.Helper()
	var got []EventKind
	for ev, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ev.Kind)
	}
	return got
}

var (
	q1 = Message{Role: RoleUser, Text: "what is Go?"}
	a1 = Message{Role: RoleAssistant, Text: "A language.", Usage: cost}
	q2 = Message{Role: RoleUser, Text: "who made it?"}
	a2 = Message{Role: RoleAssistant, Text: "Google.", Usage: cost}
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
	if want := a2; got != want {
		t.Fatalf("answer = %+v, want %+v", got, want)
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

	got := kinds(t, s.Stream(context.Background(), q1.Text))
	if want := []EventKind{EventStarted, EventText, EventText, EventDone}; !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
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

// lastOne is a Compactor that sends only the newest message.
type lastOne struct{ fail error }

func (c lastOne) Compact(_ context.Context, messages []Message, old Summary) ([]Message, Summary, error) {
	if c.fail != nil {
		return nil, old, c.fail
	}
	if len(messages) == 0 {
		return nil, old, nil
	}
	messages[0].Text = "scribbled on" // a compactor may not change the session
	return messages[len(messages)-1:], Summary{Text: old.Text + "+", Covers: old.Covers + 1}, nil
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

func TestTheCompactorRunsOnTheFirstQuestion(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m, Compactor: lastOne{fail: errors.New("bad setting")}}

	if _, err := s.Ask(context.Background(), q1.Text); err == nil {
		t.Fatal("want the compactor's error on the first question, got none")
	}
	if len(m.sent) != 0 {
		t.Fatalf("sent %d requests before the compactor failed", len(m.sent))
	}
}

// marker is a Compactor that records what it was given and returns the next Covers.
type marker struct {
	covers []int
	cost   Usage // what writing each summary costs
	got    [][]Message
}

func (c *marker) Compact(_ context.Context, messages []Message, _ Summary) ([]Message, Summary, error) {
	c.got = append(c.got, slices.Clone(messages))
	return messages, Summary{Text: "s", Covers: c.covers[len(c.got)-1], Usage: c.cost}, nil
}

func TestWritingASummaryCountsTowardsTheUsageOnce(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text, "third"}}
	c := &marker{covers: []int{0, 2, 2}, cost: Usage{Input: 100, Output: 7}} // the third call changes nothing
	s := &Session{Model: m, Compactor: c}

	for _, q := range []string{q1.Text, q2.Text, "again"} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}

	want := cost.Add(cost).Add(cost).Add(c.cost).Add(c.cost) // once per changed summary

	if s.Usage() != want {
		t.Fatalf("usage = %+v, want %+v", s.Usage(), want)
	}
}

func TestTheCompactorGetsOnlyTheMessagesAfterTheSummary(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text, "third"}}
	c := &marker{covers: []int{0, 2, 2}}
	s := &Session{Model: m, Compactor: c}

	for _, q := range []string{q1.Text, q2.Text, "again"} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}

	if len(c.got[0]) != 0 {
		t.Errorf("first call got %+v, want no messages yet", c.got[0])
	}
	if !slices.Equal(c.got[1], []Message{q1, a1}) {
		t.Errorf("second call got %+v", c.got[1])
	}
	if !slices.Equal(c.got[2], []Message{q2, a2}) {
		t.Errorf("third call got %+v", c.got[2])
	}
}

func TestASummaryThatDoesNotFitTheHistoryStopsTheQuestion(t *testing.T) {
	tests := []struct {
		name   string
		covers []int
	}{
		{name: "it goes back", covers: []int{0, 2, 1}},
		{name: "it passes the end of the history", covers: []int{0, 2, 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &scripted{replies: []string{a1.Text, a2.Text, "third"}}
			s := &Session{Model: m, Compactor: &marker{covers: tt.covers}}
			for _, q := range []string{q1.Text, q2.Text} {
				if _, err := s.Ask(context.Background(), q); err != nil {
					t.Fatal(err)
				}
			}

			_, err := s.Ask(context.Background(), "again")

			if err == nil || !strings.Contains(err.Error(), "does not fit") {
				t.Fatalf("err = %v, want one containing %q", err, "does not fit")
			}
			if got := s.Summary().Covers; got != 2 || len(m.sent) != 2 {
				t.Errorf("Covers = %d, requests = %d; want the old 2 and no new request", got, len(m.sent))
			}
		})
	}
}

func TestWithoutACompactorTheWholeHistoryIsSentAgain(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text, "third"}}
	s := &Session{Model: m, Compactor: &marker{covers: []int{0, 2}}}
	for _, q := range []string{q1.Text, q2.Text} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}

	s.Compactor = nil
	if _, err := s.Ask(context.Background(), "again"); err != nil {
		t.Fatal(err)
	}
	if got := m.sent[2].Messages; !slices.Equal(got[:4], []Message{q1, a1, q2, a2}) || len(got) != 5 {
		t.Fatalf("third request sent %+v", got)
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
	// The first question brings no messages, so lastOne leaves the summary empty.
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

func TestStreamReportsANewSummaryBeforeTheAnswer(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m, Compactor: lastOne{}}
	kinds(t, s.Stream(context.Background(), q1.Text)) // no history yet, so no summary

	var summarised Event
	var got []EventKind
	for ev, err := range s.Stream(context.Background(), q2.Text) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ev.Kind)
		if ev.Kind == EventSummarised {
			summarised = ev
		}
	}

	if want := []EventKind{EventStarted, EventSummarised, EventText, EventText, EventDone}; !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if summarised.Summary != s.Summary() || summarised.Summary.Covers != 1 {
		t.Fatalf("event summary = %+v, session summary = %+v", summarised.Summary, s.Summary())
	}
}

func TestUsageAddsUpAcrossAskAndStream(t *testing.T) {
	m := &scripted{replies: []string{a1.Text, a2.Text, "x"}, fail: nil}
	s := &Session{Model: m}

	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}
	var done Event
	for ev, err := range s.Stream(context.Background(), q2.Text) {
		if err != nil {
			t.Fatal(err)
		}
		done = ev
	}

	if done.Kind != EventDone || done.Usage != cost {
		t.Fatalf("last event = %+v, want done with %+v", done, cost)
	}
	if want := (Usage{Input: 20, Output: 6, CacheRead: 10, CacheWrite: 4}); s.Usage() != want {
		t.Fatalf("session usage = %+v, want %+v", s.Usage(), want)
	}
}

func TestAStreamThatNeverSaysDoneIsCutOff(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}, noDone: true}
	s := &Session{Model: m}

	var last error
	for _, err := range s.Stream(context.Background(), q1.Text) {
		last = err
	}

	if !errors.Is(last, ErrCutOff) {
		t.Fatalf("err = %v, want ErrCutOff", last)
	}
	if len(s.Messages()) != 0 || s.Usage() != (Usage{}) {
		t.Fatalf("remembered %+v, usage %+v", s.Messages(), s.Usage())
	}
}

func TestStoppingAtAnyEventLeavesNothingRemembered(t *testing.T) {
	for _, stopAt := range []EventKind{EventStarted, EventSummarised, EventText} {
		m := &scripted{replies: []string{a1.Text, a2.Text}}
		s := &Session{Model: m, Compactor: lastOne{}}
		kinds(t, s.Stream(context.Background(), q1.Text))

		seen := 0
		for ev, err := range s.Stream(context.Background(), q2.Text) {
			if err != nil {
				t.Fatal(err)
			}
			seen++
			if ev.Kind == stopAt {
				break
			}
		}

		if len(s.Messages()) != 2 || s.Usage() != cost {
			t.Errorf("stopped at %s after %d events: remembered %d messages, usage %+v", stopAt, seen, len(s.Messages()), s.Usage())
		}
	}
}

// reentrant answers, but first tries to use its own Session again.
type reentrant struct {
	s         *Session
	askErr    error
	streamErr error
}

func (m *reentrant) Ask(ctx context.Context, _ ModelInput) (Message, error) {
	_, m.askErr = m.s.Ask(ctx, "again")
	for _, err := range m.s.Stream(ctx, "again") {
		m.streamErr = err
	}
	return a1, nil
}

func (m *reentrant) Stream(ctx context.Context, in ModelInput) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		msg, _ := m.Ask(ctx, in)
		if !yield(Event{Kind: EventText, Text: msg.Text}, nil) {
			return
		}
		yield(Event{Kind: EventDone, Usage: cost}, nil)
	}
}

func TestASecondQuestionWhileOneRunsIsRefused(t *testing.T) {
	m := &reentrant{}
	s := &Session{Model: m}
	m.s = s
	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(m.askErr, errBusy) || !errors.Is(m.streamErr, errBusy) {
		t.Fatalf("inner Ask %v, inner Stream %v: both must be refused", m.askErr, m.streamErr)
	}
	if _, err := s.Ask(context.Background(), q2.Text); err != nil {
		t.Fatalf("the session must be free again: %v", err)
	}
}

func TestStreamHoldsTheSessionWhileItRuns(t *testing.T) {
	m := &reentrant{}
	s := &Session{Model: m}
	m.s = s
	kinds(t, s.Stream(context.Background(), q1.Text))
	if !errors.Is(m.askErr, errBusy) || !errors.Is(m.streamErr, errBusy) {
		t.Fatalf("inner Ask %v, inner Stream %v: both must be refused", m.askErr, m.streamErr)
	}
}
