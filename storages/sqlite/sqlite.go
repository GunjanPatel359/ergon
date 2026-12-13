// Package sqlite keeps sessions in one SQLite file.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/GunjanPatel359/ergon/ergon"
	_ "modernc.org/sqlite" // pure Go driver, no CGO
)

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
	id          TEXT PRIMARY KEY,
	input       INTEGER NOT NULL DEFAULT 0,
	output      INTEGER NOT NULL DEFAULT 0,
	cache_read  INTEGER NOT NULL DEFAULT 0,
	cache_write INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS messages (
	session_id  TEXT NOT NULL REFERENCES sessions(id),
	idx         INTEGER NOT NULL,
	role        TEXT NOT NULL,
	text        TEXT NOT NULL,
	input       INTEGER NOT NULL,
	output      INTEGER NOT NULL,
	cache_read  INTEGER NOT NULL,
	cache_write INTEGER NOT NULL,
	PRIMARY KEY (session_id, idx)
);
CREATE TABLE IF NOT EXISTS summaries (
	session_id  TEXT PRIMARY KEY REFERENCES sessions(id),
	text        TEXT NOT NULL,
	covers      INTEGER NOT NULL,
	input       INTEGER NOT NULL,
	output      INTEGER NOT NULL,
	cache_read  INTEGER NOT NULL,
	cache_write INTEGER NOT NULL
);`

// Storage keeps every session in one SQLite file.
type Storage struct {
	db  *sql.DB
	now func() time.Time
}

var _ ergon.Storage = (*Storage)(nil)

// Open opens or creates the database file and its tables.
func Open(path string) (*Storage, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)")
	if err != nil {
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: creating the tables: %w", err)
	}
	return &Storage{db: db, now: time.Now}, nil
}

// Close closes the database file.
func (s *Storage) Close() error {
	return s.db.Close()
}

// AppendRound writes the round and adds its cost to the session total.
func (s *Storage) AppendRound(ctx context.Context, session string, first int, msgs []ergon.Message) error {
	return s.write(ctx, session, func(tx *sql.Tx, now int64) error {
		var count int
		err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(idx)+1, 0) FROM messages WHERE session_id = ?`, session).Scan(&count)
		if err != nil {
			return err
		}
		if first != count {
			return fmt.Errorf("the round starts at %d but the stored history ends at %d", first, count)
		}
		var cost ergon.Usage
		for i, m := range msgs {
			_, err := tx.ExecContext(ctx,
				`INSERT INTO messages (session_id, idx, role, text, input, output, cache_read, cache_write)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				session, first+i, string(m.Role), m.Text,
				m.Usage.Input, m.Usage.Output, m.Usage.CacheRead, m.Usage.CacheWrite)
			if err != nil {
				return err
			}
			cost = cost.Add(m.Usage)
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE sessions SET input = input + ?, output = output + ?,
			 cache_read = cache_read + ?, cache_write = cache_write + ?, updated_at = ?
			 WHERE id = ?`,
			cost.Input, cost.Output, cost.CacheRead, cost.CacheWrite, now, session)
		return err
	})
}

// SaveSummary writes the one summary row and the running usage total.
func (s *Storage) SaveSummary(ctx context.Context, session string, sum ergon.Summary, total ergon.Usage) error {
	return s.write(ctx, session, func(tx *sql.Tx, now int64) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO summaries (session_id, text, covers, input, output, cache_read, cache_write)
			 VALUES (?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (session_id) DO UPDATE SET text = excluded.text, covers = excluded.covers,
			 input = excluded.input, output = excluded.output,
			 cache_read = excluded.cache_read, cache_write = excluded.cache_write`,
			session, sum.Text, sum.Covers,
			sum.Usage.Input, sum.Usage.Output, sum.Usage.CacheRead, sum.Usage.CacheWrite)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE sessions SET input = ?, output = ?, cache_read = ?, cache_write = ?, updated_at = ?
			 WHERE id = ?`,
			total.Input, total.Output, total.CacheRead, total.CacheWrite, now, session)
		return err
	})
}

// Load brings the summary, the usage total, and the newest messages.
// An unknown session comes back as the zero Loaded, without error.
func (s *Storage) Load(ctx context.Context, session string, tail int) (ergon.Loaded, error) {
	var l ergon.Loaded
	err := s.db.QueryRowContext(ctx,
		`SELECT input, output, cache_read, cache_write FROM sessions WHERE id = ?`, session).
		Scan(&l.Usage.Input, &l.Usage.Output, &l.Usage.CacheRead, &l.Usage.CacheWrite)
	if errors.Is(err, sql.ErrNoRows) {
		return ergon.Loaded{}, nil
	}
	if err != nil {
		return ergon.Loaded{}, fmt.Errorf("sqlite: %w", err)
	}

	haveSummary := true
	err = s.db.QueryRowContext(ctx,
		`SELECT text, covers, input, output, cache_read, cache_write FROM summaries WHERE session_id = ?`, session).
		Scan(&l.Summary.Text, &l.Summary.Covers,
			&l.Summary.Usage.Input, &l.Summary.Usage.Output,
			&l.Summary.Usage.CacheRead, &l.Summary.Usage.CacheWrite)
	if errors.Is(err, sql.ErrNoRows) {
		haveSummary = false
	} else if err != nil {
		return ergon.Loaded{}, fmt.Errorf("sqlite: %w", err)
	}

	var count int
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(idx)+1, 0) FROM messages WHERE session_id = ?`, session).Scan(&count)
	if err != nil {
		return ergon.Loaded{}, fmt.Errorf("sqlite: %w", err)
	}
	l.Start = start(haveSummary, l.Summary.Covers, count, tail)

	rows, err := s.db.QueryContext(ctx,
		`SELECT role, text, input, output, cache_read, cache_write
		 FROM messages WHERE session_id = ? AND idx >= ? ORDER BY idx`, session, l.Start)
	if err != nil {
		return ergon.Loaded{}, fmt.Errorf("sqlite: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m ergon.Message
		err := rows.Scan(&m.Role, &m.Text,
			&m.Usage.Input, &m.Usage.Output, &m.Usage.CacheRead, &m.Usage.CacheWrite)
		if err != nil {
			return ergon.Loaded{}, fmt.Errorf("sqlite: %w", err)
		}
		l.Messages = append(l.Messages, m)
	}
	if err := rows.Err(); err != nil {
		return ergon.Loaded{}, fmt.Errorf("sqlite: %w", err)
	}
	return l, nil
}

// start picks the first message to load. A superset is always safe, so
// when both a summary and a tail bound it, the earlier one wins.
func start(haveSummary bool, covers, count, tail int) int {
	switch {
	case haveSummary && tail >= 0:
		return min(covers, max(0, count-tail))
	case haveSummary:
		return covers
	case tail >= 0:
		return max(0, count-tail)
	}
	return 0
}

// write runs fn in a transaction, creating the session row first.
func (s *Storage) write(ctx context.Context, session string, fn func(tx *sql.Tx, now int64) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // harmless after Commit
	now := s.now().Unix()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO sessions (id, created_at, updated_at) VALUES (?, ?, ?) ON CONFLICT (id) DO NOTHING`,
		session, now, now)
	if err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	if err := fn(tx, now); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	return nil
}
