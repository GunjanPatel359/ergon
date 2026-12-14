package ergon

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"sync/atomic"
)

var errBusy = errors.New("ergon: the Session is already answering a question")

// Session is one conversation with a Model. Ask one question at a time.
type Session struct {
	Model     Model
	System    string
	Compactor Compactor // nil sends the whole history
	Storage   Storage   // nil keeps the conversation in memory only
	ID        string    // names the session in the Storage

	history []Message // finished rounds only, oldest first
	start   int       // index of history[0] in the full history
	summary Summary
	usage   Usage
	loaded  bool
	busy    atomic.Bool // one question at a time
}

// Messages returns a copy of the loaded part of the conversation.
func (s *Session) Messages() []Message {
	return slices.Clone(s.history)
}

// Summary returns the current summary; empty until a Compactor writes one.
func (s *Session) Summary() Summary {
	return s.summary
}

// Usage returns the tokens used so far, by answers and summaries.
func (s *Session) Usage() Usage {
	return s.usage
}

// Ask sends the question and waits for the whole answer.
func (s *Session) Ask(ctx context.Context, text string) (Message, error) {
	if !s.busy.CompareAndSwap(false, true) {
		return Message{}, errBusy
	}
	defer s.busy.Store(false)
	in, err := s.input(ctx, text)
	if err != nil {
		return Message{}, err
	}
	answer, err := s.Model.Ask(ctx, in)
	if err != nil {
		return Message{}, err
	}
	if err := s.remember(ctx, text, answer); err != nil {
		return Message{}, err
	}
	return answer, nil
}

// Stream is Ask, but reports events as they happen.
func (s *Session) Stream(ctx context.Context, text string) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		if !s.busy.CompareAndSwap(false, true) {
			yield(Event{}, errBusy)
			return
		}
		defer s.busy.Store(false)
		if !yield(Event{Kind: EventStarted}, nil) {
			return
		}
		before := s.summary
		in, err := s.input(ctx, text)
		if err != nil {
			yield(Event{}, err)
			return
		}
		if s.summary != before && !yield(Event{Kind: EventSummarised, Summary: s.summary}, nil) {
			return
		}

		var answer strings.Builder
		for ev, err := range s.Model.Stream(ctx, in) {
			if err != nil {
				yield(Event{}, err)
				return
			}
			switch ev.Kind {
			case EventText:
				answer.WriteString(ev.Text)
			case EventDone:
				err := s.remember(ctx, text, Message{
					Role:  RoleAssistant,
					Text:  answer.String(),
					Usage: ev.Usage,
				})
				if err != nil {
					yield(Event{}, err)
					return
				}
				yield(ev, nil)
				return
			}
			if !yield(ev, nil) {
				return
			}
		}
		yield(Event{}, ErrCutOff) // the Model never said it was done
	}
}

// remember keeps the round, in the Storage first: a round the Storage
// refused is dropped, so the two never disagree about what was said.
func (s *Session) remember(ctx context.Context, text string, answer Message) error {
	round := []Message{{Role: RoleUser, Text: text}, answer}
	if s.Storage != nil {
		if err := s.Storage.AppendRound(ctx, s.ID, s.start+len(s.history), round); err != nil {
			return err
		}
	}
	s.history = append(s.history, round...)
	s.usage = s.usage.Add(answer.Usage)
	return nil
}

func (s *Session) input(ctx context.Context, text string) (ModelInput, error) {
	if s.Model == nil {
		return ModelInput{}, errors.New("ergon: Session.Model is not set")
	}
	if err := s.load(ctx); err != nil {
		return ModelInput{}, err
	}
	toSend, err := s.compact(ctx)
	if err != nil {
		return ModelInput{}, err
	}
	toSend = append(toSend, Message{Role: RoleUser, Text: text})
	return ModelInput{System: s.System, Messages: toSend}, nil
}

// load brings the stored session into memory, once, before the first question.
func (s *Session) load(ctx context.Context) error {
	if s.Storage == nil || s.loaded {
		return nil
	}
	if s.ID == "" {
		return errors.New("ergon: Session.Storage is set but Session.ID is not")
	}
	tail := -1 // everything the summary does not cover
	if t, ok := s.Compactor.(Tailer); ok {
		tail = t.Tail()
	}
	got, err := s.Storage.Load(ctx, s.ID, tail)
	if err != nil {
		return err
	}
	s.history, s.start = got.Messages, got.Start
	s.summary, s.usage = got.Summary, got.Usage
	s.loaded = true
	return nil
}

// compact picks what to send. A new summary is kept even if the answer fails.
func (s *Session) compact(ctx context.Context) ([]Message, error) {
	if s.Compactor == nil {
		return slices.Clone(s.history), nil
	}
	// a tail-loaded history can start past Covers; nothing before it is sent
	messages := slices.Clone(s.history[max(0, s.summary.Covers-s.start):])
	toSend, summary, err := s.Compactor.Compact(ctx, messages, s.summary)
	if err != nil {
		return nil, err
	}
	if summary.Covers < s.summary.Covers || summary.Covers > s.start+len(s.history) {
		return nil, errors.New("ergon: the Compactor returned a summary that does not fit the history")
	}
	if summary != s.summary {
		total := s.usage.Add(summary.Usage) // a new summary was written
		if s.Storage != nil {
			if err := s.Storage.SaveSummary(ctx, s.ID, summary, total); err != nil {
				return nil, err
			}
		}
		s.usage, s.summary = total, summary
	}
	return toSend, nil
}
