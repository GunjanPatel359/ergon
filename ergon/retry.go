package ergon

import (
	"context"
	"errors"
	"iter"
	"time"
)

// Transient marks err as worth retrying; nil stays nil.
func Transient(err error) error {
	if err == nil {
		return nil
	}
	return transient{err}
}

// IsTransient reports whether err was marked by Transient.
func IsTransient(err error) bool {
	var t transient
	return errors.As(err, &t)
}

type transient struct{ error }

func (t transient) Unwrap() error { return t.error }

// Defaults for Retry.
const (
	DefaultTries = 3
	DefaultWait  = time.Second
)

// Retry asks the Model again when it fails with a transient error.
type Retry struct {
	Model Model
	Tries int           // answers attempted in all; zero means DefaultTries
	Wait  time.Duration // before the second try, doubling after; zero means DefaultWait
}

var _ Model = Retry{}

// Validate reports a setting that would make every call fail.
func (r Retry) Validate() error {
	if r.Model == nil {
		return errors.New("ergon: Retry.Model is not set")
	}
	if r.Tries < 0 {
		return errors.New("ergon: Retry.Tries must not be negative")
	}
	if r.Wait < 0 {
		return errors.New("ergon: Retry.Wait must not be negative")
	}
	return nil
}

func (r Retry) tries() int {
	if r.Tries == 0 {
		return DefaultTries
	}
	return r.Tries
}

func (r Retry) waiting() time.Duration {
	if r.Wait == 0 {
		return DefaultWait
	}
	return r.Wait
}

// Ask asks up to Tries times.
func (r Retry) Ask(ctx context.Context, in ModelInput) (Message, error) {
	if err := r.Validate(); err != nil {
		return Message{}, err
	}
	wait := r.waiting()
	for try := 1; ; try++ {
		answer, err := r.Model.Ask(ctx, in)
		if err == nil || try == r.tries() || !IsTransient(err) {
			return answer, err
		}
		if err := sleep(ctx, wait); err != nil {
			return Message{}, err
		}
		wait *= 2
	}
}

// Stream retries only while nothing has arrived yet; an answer that
// has started cannot be retried without repeating what was shown.
func (r Retry) Stream(ctx context.Context, in ModelInput) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		if err := r.Validate(); err != nil {
			yield(Event{}, err)
			return
		}
		wait := r.waiting()
		for try := 1; ; try++ {
			retrying, started := false, false
			for ev, err := range r.Model.Stream(ctx, in) {
				if err != nil {
					if !started && try < r.tries() && IsTransient(err) {
						retrying = true
						break
					}
					yield(Event{}, err)
					return
				}
				started = true
				if !yield(ev, nil) {
					return
				}
			}
			if !retrying {
				return // the stream ended on its own
			}
			if err := sleep(ctx, wait); err != nil {
				yield(Event{}, err)
				return
			}
			wait *= 2
		}
	}
}

// sleep waits, or ends early with the context.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
