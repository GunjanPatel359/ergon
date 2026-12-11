package ergon

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
)

// Session is one conversation with a Model. It keeps what was said and sends
// it again with every new question, because the model itself remembers nothing.
// Ask one question at a time.
type Session struct {
	Model     Model     // who answers
	System    string    // standing instructions
	Compactor Compactor // chooses what part of the history to send; nil sends all of it

	history []Message // every question and every finished answer, oldest first
	summary Summary   // written by the Compactor, if it is one that summarises
}

// Messages returns a copy of the conversation so far.
func (s *Session) Messages() []Message {
	return slices.Clone(s.history)
}

// Summary returns the session's current summary. It is empty until a Compactor
// writes one.
func (s *Session) Summary() Summary {
	return s.summary
}

// Ask sends the conversation plus this question and waits for the whole answer.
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

// Stream is Ask, but gives the answer piece by piece.
func (s *Session) Stream(ctx context.Context, text string) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		in, err := s.input(ctx, text)
		if err != nil {
			yield("", err)
			return
		}
		var answer strings.Builder
		for piece, err := range s.Model.Stream(ctx, in) {
			if err != nil {
				yield("", err)
				return
			}
			answer.WriteString(piece)
			if !yield(piece, nil) {
				return
			}
		}
		s.remember(text, Message{Role: RoleAssistant, Text: answer.String()})
	}
}

// remember adds a question and its finished answer to the history.
func (s *Session) remember(text string, answer Message) {
	s.history = append(s.history, Message{Role: RoleUser, Text: text}, answer)
}

// input builds what to send: the history, shortened by the Compactor if there
// is one, then the new question. The history is not changed; a summary the
// Compactor wrote is kept straight away, so it is never paid for twice.
func (s *Session) input(ctx context.Context, text string) (ModelInput, error) {
	if s.Model == nil {
		return ModelInput{}, errors.New("ergon: Session.Model is not set")
	}
	toSend := slices.Clone(s.history)
	if s.Compactor != nil && len(toSend) > 0 {
		compacted, summary, err := s.Compactor.Compact(ctx, toSend, s.summary)
		if err != nil {
			return ModelInput{}, err
		}
		toSend, s.summary = compacted, summary
	}
	toSend = append(toSend, Message{Role: RoleUser, Text: text})
	return ModelInput{System: s.System, Messages: toSend}, nil
}
