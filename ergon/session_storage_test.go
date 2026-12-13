package ergon

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// fakeStorage is a scripted Storage: it hands back one Loaded and records every call.
type fakeStorage struct {
	loaded                         Loaded
	failLoad, failAppend, failSave error

	loads    []int // the tail asked of each Load
	appended []appendedRound
	saved    []savedSummary
}

type appendedRound struct {
	first int
	msgs  []Message
}

type savedSummary struct {
	summary Summary
	total   Usage
}

func (f *fakeStorage) Load(_ context.Context, _ string, tail int) (Loaded, error) {
	f.loads = append(f.loads, tail)
	return f.loaded, f.failLoad
}

func (f *fakeStorage) AppendRound(_ context.Context, _ string, first int, msgs []Message) error {
	if f.failAppend != nil {
		return f.failAppend
	}
	f.appended = append(f.appended, appendedRound{first, slices.Clone(msgs)})
	return nil
}

func (f *fakeStorage) SaveSummary(_ context.Context, _ string, s Summary, total Usage) error {
	if f.failSave != nil {
		return f.failSave
	}
	f.saved = append(f.saved, savedSummary{s, total})
	return nil
}

// tailed is lastOne plus a Tail, like LastRounds has.
type tailed struct {
	lastOne
	n int
}

func (t tailed) Tail() int { return t.n }

func TestTheFirstQuestionLoadsTheStoredSession(t *testing.T) {
	was := Usage{Input: 100, Output: 40}
	st := &fakeStorage{loaded: Loaded{Messages: []Message{q1, a1}, Usage: was}}
	m := &scripted{replies: []string{a2.Text, a2.Text}}
	s := &Session{Model: m, Storage: st, ID: "chat-1"}

	if _, err := s.Ask(context.Background(), q2.Text); err != nil {
		t.Fatal(err)
	}
	if want := []Message{q1, a1, q2}; !slices.Equal(m.sent[0].Messages, want) {
		t.Fatalf("sent %v, want %v", m.sent[0].Messages, want)
	}
	if want := was.Add(cost); s.Usage() != want {
		t.Fatalf("usage %+v, want the stored total plus the answer %+v", s.Usage(), want)
	}
	if _, err := s.Ask(context.Background(), q2.Text); err != nil {
		t.Fatal(err)
	}
	if len(st.loads) != 1 {
		t.Fatalf("loaded %d times, want once", len(st.loads))
	}
}

func TestEveryAnswerIsAppendedToStorage(t *testing.T) {
	st := &fakeStorage{}
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m, Storage: st, ID: "chat-1"}

	for _, q := range []string{q1.Text, q2.Text} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	want := []appendedRound{{0, []Message{q1, a1}}, {2, []Message{q2, a2}}}
	if len(st.appended) != 2 || st.appended[0].first != 0 || st.appended[1].first != 2 {
		t.Fatalf("appended %+v, want %+v", st.appended, want)
	}
	for i := range want {
		if !slices.Equal(st.appended[i].msgs, want[i].msgs) {
			t.Fatalf("round %d is %v, want %v", i, st.appended[i].msgs, want[i].msgs)
		}
	}
}

func TestAppendsContinueFromTheLoadedStart(t *testing.T) {
	st := &fakeStorage{loaded: Loaded{Start: 4, Messages: []Message{q1, a1}}}
	m := &scripted{replies: []string{a2.Text}}
	s := &Session{Model: m, Storage: st, ID: "chat-1"}

	if _, err := s.Ask(context.Background(), q2.Text); err != nil {
		t.Fatal(err)
	}
	if st.appended[0].first != 6 {
		t.Fatalf("the round was appended at %d, want 6", st.appended[0].first)
	}
}

func TestAChangedSummaryIsSavedWithTheTotal(t *testing.T) {
	st := &fakeStorage{loaded: Loaded{Usage: Usage{Input: 50}}}
	c := &marker{covers: []int{0, 0}, cost: Usage{Input: 7, Output: 1}}
	m := &scripted{replies: []string{a1.Text, a2.Text}}
	s := &Session{Model: m, Compactor: c, Storage: st, ID: "chat-1"}

	for _, q := range []string{q1.Text, q2.Text} {
		if _, err := s.Ask(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	if len(st.saved) != 1 {
		t.Fatalf("saved %d summaries, want 1: the second question changed nothing", len(st.saved))
	}
	got := st.saved[0]
	if got.summary != (Summary{Text: "s", Covers: 0, Usage: c.cost}) {
		t.Fatalf("saved summary %+v", got.summary)
	}
	if want := (Usage{Input: 57, Output: 1}); got.total != want {
		t.Fatalf("saved total %+v, want the loaded total plus the summary %+v", got.total, want)
	}
}

func TestTheLoadedSummaryIsHandedToTheCompactor(t *testing.T) {
	st := &fakeStorage{loaded: Loaded{
		Start:    1,
		Messages: []Message{a1, q2, a2},
		Summary:  Summary{Text: "old", Covers: 2},
	}}
	c := &marker{covers: []int{2}}
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m, Compactor: c, Storage: st, ID: "chat-1"}

	if _, err := s.Ask(context.Background(), q1.Text); err != nil {
		t.Fatal(err)
	}
	if want := []Message{q2, a2}; !slices.Equal(c.got[0], want) {
		t.Fatalf("the compactor got %v, want only what the summary does not cover %v", c.got[0], want)
	}
}

func TestATailCompactorLoadsOnlyItsTail(t *testing.T) {
	tests := []struct {
		name      string
		compactor Compactor
		want      int
	}{
		{name: "a Tailer asks for its tail", compactor: tailed{n: 5}, want: 5},
		{name: "any other compactor asks for everything", compactor: lastOne{}, want: -1},
		{name: "no compactor asks for everything", compactor: nil, want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStorage{}
			m := &scripted{replies: []string{a1.Text}}
			s := &Session{Model: m, Compactor: tt.compactor, Storage: st, ID: "chat-1"}
			if _, err := s.Ask(context.Background(), q1.Text); err != nil {
				t.Fatal(err)
			}
			if st.loads[0] != tt.want {
				t.Fatalf("asked for a tail of %d, want %d", st.loads[0], tt.want)
			}
		})
	}
}

func TestATailLoadedHistoryCanStartPastCovers(t *testing.T) {
	st := &fakeStorage{loaded: Loaded{Start: 6, Messages: []Message{q1, a1}}}
	m := &scripted{replies: []string{a2.Text}}
	s := &Session{Model: m, Compactor: tailed{n: 2}, Storage: st, ID: "chat-1"}

	if _, err := s.Ask(context.Background(), q2.Text); err != nil {
		t.Fatal(err)
	}
	if want := []Message{a1, q2}; !slices.Equal(m.sent[0].Messages, want) {
		t.Fatalf("sent %v, want %v", m.sent[0].Messages, want)
	}
}

func TestStorageFailingStopsTheQuestion(t *testing.T) {
	bad := errors.New("disk is gone")
	tests := []struct {
		name       string
		storage    *fakeStorage
		compactor  Compactor
		modelAsked bool
	}{
		{name: "failing to load", storage: &fakeStorage{failLoad: bad}},
		{name: "failing to append drops the round", storage: &fakeStorage{failAppend: bad}, modelAsked: true},
		{name: "failing to save the summary", storage: &fakeStorage{failSave: bad},
			compactor: &marker{covers: []int{0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &scripted{replies: []string{a1.Text}}
			s := &Session{Model: m, Compactor: tt.compactor, Storage: tt.storage, ID: "chat-1"}
			if _, err := s.Ask(context.Background(), q1.Text); !errors.Is(err, bad) {
				t.Fatalf("err = %v, want %v", err, bad)
			}
			if asked := len(m.sent) > 0; asked != tt.modelAsked {
				t.Fatalf("model asked = %v, want %v", asked, tt.modelAsked)
			}
			if len(s.Messages()) != 0 || s.Usage() != (Usage{}) || s.Summary() != (Summary{}) {
				t.Fatal("a failed question must leave nothing behind")
			}
		})
	}
}

func TestStorageNeedsAnID(t *testing.T) {
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m, Storage: &fakeStorage{}}
	if _, err := s.Ask(context.Background(), q1.Text); err == nil {
		t.Fatal("want an error: Storage is set but ID is not")
	}
	if len(m.sent) != 0 {
		t.Fatal("the model must not be asked")
	}
}

func TestStreamAppendsTheRoundToo(t *testing.T) {
	st := &fakeStorage{}
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m, Storage: st, ID: "chat-1"}

	kinds(t, s.Stream(context.Background(), q1.Text))
	if len(st.appended) != 1 || !slices.Equal(st.appended[0].msgs, []Message{q1, a1}) {
		t.Fatalf("appended %+v, want the one round", st.appended)
	}
}

func TestAStreamWhoseAppendFailsReportsIt(t *testing.T) {
	bad := errors.New("disk is gone")
	st := &fakeStorage{failAppend: bad}
	m := &scripted{replies: []string{a1.Text}}
	s := &Session{Model: m, Storage: st, ID: "chat-1"}

	var got error
	for _, err := range s.Stream(context.Background(), q1.Text) {
		got = err
	}
	if !errors.Is(got, bad) {
		t.Fatalf("the stream ended with %v, want %v", got, bad)
	}
	if len(s.Messages()) != 0 {
		t.Fatal("the dropped round must not be remembered")
	}
}
