package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GunjanPatel359/ergon/ergon"
)

var (
	q1 = ergon.Message{Role: ergon.RoleUser, Text: "what is Go?"}
	a1 = ergon.Message{Role: ergon.RoleAssistant, Text: "A language.",
		Usage: ergon.Usage{Input: 10, Output: 3, CacheRead: 5, CacheWrite: 2}}
	q2 = ergon.Message{Role: ergon.RoleUser, Text: "who made it?"}
	a2 = ergon.Message{Role: ergon.RoleAssistant, Text: "Google.",
		Usage: ergon.Usage{Input: 25, Output: 4}}
)

func open(t *testing.T) (*Storage, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ergon.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func TestLoadOfAnUnknownSessionIsEmpty(t *testing.T) {
	s, _ := open(t)
	got, err := s.Load(context.Background(), "nobody", -1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != 0 || got.Messages != nil || got.Summary != (ergon.Summary{}) || got.Usage != (ergon.Usage{}) {
		t.Fatalf("got %+v, want the zero Loaded", got)
	}
}

func TestARoundComesBackAsItWent(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load(ctx, "chat-1", -1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != 0 || !slices.Equal(got.Messages, []ergon.Message{q1, a1}) {
		t.Fatalf("got %+v", got)
	}
	if got.Usage != a1.Usage {
		t.Fatalf("total %+v, want the answer's usage %+v", got.Usage, a1.Usage)
	}
}

func TestAppendAddsEveryRoundToTheTotal(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendRound(ctx, "chat-1", 2, []ergon.Message{q2, a2}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load(ctx, "chat-1", -1)
	if err != nil {
		t.Fatal(err)
	}
	if want := a1.Usage.Add(a2.Usage); got.Usage != want {
		t.Fatalf("total %+v, want %+v", got.Usage, want)
	}
	if len(got.Messages) != 4 {
		t.Fatalf("got %d messages, want 4", len(got.Messages))
	}
}

func TestARoundThatDoesNotFollowIsRefused(t *testing.T) {
	tests := []struct {
		name  string
		first int
	}{
		{name: "a gap", first: 4},
		{name: "writing over what is there", first: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := open(t)
			ctx := context.Background()
			if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
				t.Fatal(err)
			}
			err := s.AppendRound(ctx, "chat-1", tt.first, []ergon.Message{q2, a2})
			if err == nil || !strings.Contains(err.Error(), "the stored history ends at 2") {
				t.Fatalf("err = %v, want a refusal", err)
			}
			got, _ := s.Load(ctx, "chat-1", -1)
			if len(got.Messages) != 2 || got.Usage != a1.Usage {
				t.Fatal("the refused round must change nothing")
			}
		})
	}
}

func TestSaveSummaryKeepsOneRowAndTheTotal(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	first := ergon.Summary{Text: "one", Covers: 2, Usage: ergon.Usage{Input: 9}}
	second := ergon.Summary{Text: "two", Covers: 4, Usage: ergon.Usage{Input: 11, Output: 2}}
	total := ergon.Usage{Input: 120, Output: 30, CacheRead: 8, CacheWrite: 1}

	if err := s.SaveSummary(ctx, "chat-1", first, ergon.Usage{Input: 50}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSummary(ctx, "chat-1", second, total); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load(ctx, "chat-1", -1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != second {
		t.Fatalf("summary %+v, want the newer one %+v", got.Summary, second)
	}
	if got.Usage != total {
		t.Fatalf("total %+v, want %+v", got.Usage, total)
	}
}

// sixMessages stores three rounds for chat-1 and returns them.
func sixMessages(t *testing.T, s *Storage) []ergon.Message {
	t.Helper()
	msgs := []ergon.Message{q1, a1, q2, a2, q1, a2}
	for i := 0; i < len(msgs); i += 2 {
		if err := s.AppendRound(context.Background(), "chat-1", i, msgs[i:i+2]); err != nil {
			t.Fatal(err)
		}
	}
	return msgs
}

func TestLoadBringsOnlyWhatIsNeeded(t *testing.T) {
	covered := ergon.Summary{Text: "s", Covers: 4}
	tests := []struct {
		name      string
		summary   ergon.Summary // zero = none saved
		tail      int
		wantStart int
	}{
		{name: "everything", tail: -1, wantStart: 0},
		{name: "after the summary", summary: covered, tail: -1, wantStart: 4},
		{name: "the last tail messages", tail: 2, wantStart: 4},
		{name: "a tail longer than the history", tail: 100, wantStart: 0},
		{name: "a tail of nothing", tail: 0, wantStart: 6},
		{name: "the summary wins over a shorter tail", summary: covered, tail: 1, wantStart: 4},
		{name: "a longer tail wins over the summary", summary: covered, tail: 100, wantStart: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := open(t)
			ctx := context.Background()
			msgs := sixMessages(t, s)
			if tt.summary != (ergon.Summary{}) {
				if err := s.SaveSummary(ctx, "chat-1", tt.summary, ergon.Usage{}); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.Load(ctx, "chat-1", tt.tail)
			if err != nil {
				t.Fatal(err)
			}
			if got.Start != tt.wantStart {
				t.Fatalf("Start = %d, want %d", got.Start, tt.wantStart)
			}
			if !slices.Equal(got.Messages, msgs[tt.wantStart:]) {
				t.Fatalf("got %d messages, want the %d newest", len(got.Messages), 6-tt.wantStart)
			}
		})
	}
}

func TestSessionsDoNotMix(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendRound(ctx, "chat-2", 0, []ergon.Message{q2, a2}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load(ctx, "chat-2", -1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Messages, []ergon.Message{q2, a2}) || got.Usage != a2.Usage {
		t.Fatalf("got %+v, want only chat-2", got)
	}
}

func TestTheDataSurvivesReopening(t *testing.T) {
	s, path := open(t)
	ctx := context.Background()
	if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close() }()
	got, err := again.Load(ctx, "chat-1", -1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Messages, []ergon.Message{q1, a1}) {
		t.Fatalf("got %+v", got.Messages)
	}
}

func TestCreatedAtStaysWhileUpdatedAtMoves(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	times := []time.Time{time.Unix(1000, 0), time.Unix(2000, 0)}
	s.now = func() time.Time { t := times[0]; times = times[1:]; return t }

	if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendRound(ctx, "chat-1", 2, []ergon.Message{q2, a2}); err != nil {
		t.Fatal(err)
	}
	var created, updated int64
	err := s.db.QueryRow(`SELECT created_at, updated_at FROM sessions WHERE id = 'chat-1'`).
		Scan(&created, &updated)
	if err != nil {
		t.Fatal(err)
	}
	if created != 1000 || updated != 2000 {
		t.Fatalf("created %d updated %d, want 1000 and 2000", created, updated)
	}
}

func TestAClosedStorageRefusesEverything(t *testing.T) {
	s, _ := open(t)
	_ = s.Close()
	ctx := context.Background()
	if err := s.AppendRound(ctx, "chat-1", 0, []ergon.Message{q1, a1}); err == nil {
		t.Fatal("AppendRound must fail")
	}
	if err := s.SaveSummary(ctx, "chat-1", ergon.Summary{}, ergon.Usage{}); err == nil {
		t.Fatal("SaveSummary must fail")
	}
	if _, err := s.Load(ctx, "chat-1", -1); err == nil {
		t.Fatal("Load must fail")
	}
}

func TestOpenRefusesAPathItCannotCreate(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "missing", "ergon.db")); err == nil {
		t.Fatal("want an error for a folder that does not exist")
	}
}

func TestASabotagedDatabaseReportsTheError(t *testing.T) {
	boom := `CREATE TRIGGER boom BEFORE %s BEGIN SELECT RAISE(ABORT, 'boom'); END`
	round := func(s *Storage) error {
		return s.AppendRound(context.Background(), "chat-1", 2, []ergon.Message{q2, a2})
	}
	summary := func(s *Storage) error {
		return s.SaveSummary(context.Background(), "chat-1", ergon.Summary{Text: "s"}, ergon.Usage{})
	}
	load := func(s *Storage) error {
		_, err := s.Load(context.Background(), "chat-1", -1)
		return err
	}
	tests := []struct {
		name, sabotage string
		call           func(*Storage) error
	}{
		{"counting the history", `DROP TABLE messages`, round},
		{"writing a message", fmt.Sprintf(boom, `INSERT ON messages`), round},
		{"adding to the total", fmt.Sprintf(boom, `UPDATE ON sessions`), round},
		{"creating the session row", fmt.Sprintf(boom, `INSERT ON sessions`),
			func(s *Storage) error {
				return s.AppendRound(context.Background(), "new-chat", 0, []ergon.Message{q1, a1})
			}},
		{"writing the summary", `DROP TABLE summaries`, summary},
		{"writing the total", fmt.Sprintf(boom, `UPDATE ON sessions`), summary},
		{"reading the summary", `DROP TABLE summaries`, load},
		{"counting what to load", `DROP TABLE messages`, load},
		{"reading a message", `UPDATE messages SET input = 'not a number'`, load},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := open(t)
			if err := s.AppendRound(context.Background(), "chat-1", 0, []ergon.Message{q1, a1}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(tt.sabotage); err != nil {
				t.Fatal(err)
			}
			if err := tt.call(s); err == nil || !strings.Contains(err.Error(), "sqlite:") {
				t.Fatalf("err = %v, want one the storage reports", err)
			}
		})
	}
}
