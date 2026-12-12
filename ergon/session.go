package ergon

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
)

// Session is one conversation with a Model. Ask one question at a time.
type Session struct {
	Model     Model
	System    string
	Compactor Compactor // nil sends the whole history

	history []Message // finished rounds only, oldest first
	summary Summary
	usage   Usage
}

// Messages returns a copy of the conversation so far.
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
	in, err := s.input(ctx, text)
	if err != nil {
		return Message{}, err
	}
	answer, err := s.Model.Ask(ctx, in)
	if err != nil {
		return Message{}, err
	}
	s.remember(text, answer)
	return answer, nil
}

// Stream is Ask, but reports events as they happen.
func (s *Session) Stream(ctx context.Context, text string) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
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
				s.remember(text, Message{
					Role:  RoleAssistant,
					Text:  answer.String(),
					Usage: ev.Usage,
				})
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

func (s *Session) remember(text string, answer Message) {
	s.history = append(s.history, Message{Role: RoleUser, Text: text}, answer)
	s.usage = s.usage.Add(answer.Usage)
}

func (s *Session) input(ctx context.Context, text string) (ModelInput, error) {
	if s.Model == nil {
		return ModelInput{}, errors.New("ergon: Session.Model is not set")
	}
	toSend, err := s.compact(ctx)
	if err != nil {
		return ModelInput{}, err
	}
	toSend = append(toSend, Message{Role: RoleUser, Text: text})
	return ModelInput{System: s.System, Messages: toSend}, nil
}

// compact picks what to send. A new summary is kept even if the answer fails.
func (s *Session) compact(ctx context.Context) ([]Message, error) {
	if s.Compactor == nil || len(s.history) == 0 {
		return slices.Clone(s.history), nil
	}
	messages := slices.Clone(s.history[s.summary.Covers:])
	toSend, summary, err := s.Compactor.Compact(ctx, messages, s.summary)
	if err != nil {
		return nil, err
	}
	if summary.Covers < s.summary.Covers || summary.Covers > len(s.history) {
		return nil, errors.New("ergon: the Compactor returned a summary that does not fit the history")
	}
	if summary != s.summary {
		s.usage = s.usage.Add(summary.Usage) // a new summary was written
		s.summary = summary
	}
	return toSend, nil
}
