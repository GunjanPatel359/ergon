package ergon

import (
	"context"
	"errors"
	"iter"
	"testing"
	"time"
)

// flaky is a fake Model that fails the first n calls, then answers.
type flaky struct {
	failures  int
	err       error
	afterText bool // a stream fails only after its first piece
	asks      int
	streams   int
}

func (f *flaky) Ask(_ context.Context, _ ModelInput) (Message, error) {
	f.asks++
	if f.asks <= f.failures {
		return Message{}, f.err
	}
	return a1, nil
}

func (f *flaky) Stream(_ context.Context, _ ModelInput) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		f.streams++
		if f.streams <= f.failures {
			if f.afterText && !yield(Event{Kind: EventText, Text: "so"}, nil) {
				return
			}
			yield(Event{}, f.err)
			return
		}
		if !yield(Event{Kind: EventText, Text: a1.Text}, nil) {
			return
		}
		yield(Event{Kind: EventDone, Usage: cost}, nil)
	}
}

func TestTransientMarksAndUnwraps(t *testing.T) {
	base := errors.New("too many requests")
	marked := Transient(base)
	if !IsTransient(marked) {
		t.Fatal("a marked error must be transient")
	}
	if !errors.Is(marked, base) {
		t.Fatal("the mark must not hide the error")
	}
	if IsTransient(base) {
		t.Fatal("a plain error must not be transient")
	}
	if Transient(nil) != nil {
		t.Fatal("nil must stay nil")
	}
}

func TestRetry_Ask(t *testing.T) {
	transientErr := Transient(errors.New("overloaded"))
	tests := []struct {
		name     string
		failures int
		err      error
		tries    int
		wantErr  bool
		wantAsks int
	}{
		{name: "the second try answers", failures: 1, err: transientErr, tries: 3, wantAsks: 2},
		{name: "it gives up after Tries", failures: 9, err: transientErr, tries: 2, wantErr: true, wantAsks: 2},
		{name: "a plain error is not retried", failures: 9, err: errors.New("bad key"), tries: 3, wantErr: true, wantAsks: 1},
		{name: "zero Tries means three", failures: 2, err: transientErr, wantAsks: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &flaky{failures: tt.failures, err: tt.err}
			r := Retry{Model: m, Tries: tt.tries, Wait: time.Millisecond}
			got, err := r.Ask(context.Background(), ModelInput{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != a1 {
				t.Fatalf("got %+v", got)
			}
			if m.asks != tt.wantAsks {
				t.Fatalf("asked %d times, want %d", m.asks, tt.wantAsks)
			}
		})
	}
}

func TestRetry_AskKeepsTheLastError(t *testing.T) {
	m := &flaky{failures: 9, err: Transient(errors.New("overloaded"))}
	r := Retry{Model: m, Tries: 2, Wait: time.Millisecond}
	_, err := r.Ask(context.Background(), ModelInput{})
	if !errors.Is(err, m.err) {
		t.Fatalf("err = %v, want the model's own error", err)
	}
}

func TestRetry_StreamRetriesAFailureBeforeTheFirstPiece(t *testing.T) {
	m := &flaky{failures: 1, err: Transient(errors.New("overloaded"))}
	r := Retry{Model: m, Wait: time.Millisecond}
	got := kinds(t, r.Stream(context.Background(), ModelInput{}))
	want := []EventKind{EventText, EventDone}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events %v, want %v", got, want)
	}
	if m.streams != 2 {
		t.Fatalf("streamed %d times, want 2", m.streams)
	}
}

func TestRetry_StreamNeverRetriesAStartedAnswer(t *testing.T) {
	m := &flaky{failures: 1, err: Transient(errors.New("overloaded")), afterText: true}
	r := Retry{Model: m, Wait: time.Millisecond}
	var got error
	for _, err := range r.Stream(context.Background(), ModelInput{}) {
		got = err
	}
	if !errors.Is(got, m.err) {
		t.Fatalf("the stream ended with %v, want the model's error", got)
	}
	if m.streams != 1 {
		t.Fatalf("streamed %d times, want 1: the answer had started", m.streams)
	}
}

func TestRetry_StreamGivesUpAfterTries(t *testing.T) {
	m := &flaky{failures: 9, err: Transient(errors.New("overloaded"))}
	r := Retry{Model: m, Tries: 2, Wait: time.Millisecond}
	var got error
	for _, err := range r.Stream(context.Background(), ModelInput{}) {
		got = err
	}
	if !errors.Is(got, m.err) || m.streams != 2 {
		t.Fatalf("err %v after %d streams, want the error after 2", got, m.streams)
	}
}

func TestRetry_TheContextEndsTheWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m := &flaky{failures: 9, err: Transient(errors.New("overloaded"))}
	r := Retry{Model: m, Wait: time.Hour}
	if _, err := r.Ask(ctx, ModelInput{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the context's", err)
	}
	var got error
	for _, err := range r.Stream(ctx, ModelInput{}) {
		got = err
	}
	if !errors.Is(got, context.Canceled) {
		t.Fatalf("stream err = %v, want the context's", got)
	}
}

func TestRetry_ZeroMeansTheDefaults(t *testing.T) {
	if got := (Retry{}).tries(); got != DefaultTries {
		t.Fatalf("tries() = %d, want %d", got, DefaultTries)
	}
	if got := (Retry{}).waiting(); got != DefaultWait {
		t.Fatalf("waiting() = %v, want %v", got, DefaultWait)
	}
}

func TestRetry_AStreamYouStopReadingStops(t *testing.T) {
	m := &flaky{}
	r := Retry{Model: m, Wait: time.Millisecond}
	for ev, err := range r.Stream(context.Background(), ModelInput{}) {
		if err != nil || ev.Kind != EventText {
			t.Fatalf("first event %v %v", ev, err)
		}
		break
	}
	if m.streams != 1 {
		t.Fatalf("streamed %d times, want 1", m.streams)
	}
}

func TestRetry_Validate(t *testing.T) {
	tests := []struct {
		name  string
		retry Retry
	}{
		{name: "no model", retry: Retry{}},
		{name: "negative tries", retry: Retry{Model: &flaky{}, Tries: -1}},
		{name: "negative wait", retry: Retry{Model: &flaky{}, Wait: -time.Second}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.retry.Validate(); err == nil {
				t.Fatal("want an error")
			}
			if _, err := tt.retry.Ask(context.Background(), ModelInput{}); err == nil {
				t.Fatal("Ask must fail early")
			}
			var got error
			for _, err := range tt.retry.Stream(context.Background(), ModelInput{}) {
				got = err
			}
			if got == nil {
				t.Fatal("Stream must fail early")
			}
		})
	}
}
