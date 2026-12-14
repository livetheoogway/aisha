// Package history stores executed shell commands in SQLite.
package history

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // driver
)

// Entry is one executed command.
type Entry struct {
	Cmd     string    `json:"cmd"`
	Exit    int       `json:"exit"`
	Cwd     string    `json:"cwd,omitempty"`
	Session string    `json:"session,omitempty"`
	TS      time.Time `json:"ts"`
}

// Store is a history database.
type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS commands (
  id      INTEGER PRIMARY KEY,
  ts      INTEGER NOT NULL,
  session TEXT NOT NULL,
  cwd     TEXT NOT NULL,
  cmd     TEXT NOT NULL,
  exit    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS commands_session ON commands(session, id);`

// Open opens (creating if needed) the database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(1000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Add records an entry.
func (s *Store) Add(ctx context.Context, e Entry) error {
	if e.TS.IsZero() {
		e.TS = time.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO commands(ts, session, cwd, cmd, exit) VALUES (?, ?, ?, ?, ?)`,
		e.TS.Unix(), e.Session, e.Cwd, e.Cmd, e.Exit)
	return err
}

// Recent returns up to n latest entries for session, oldest first.
// Falls back to all sessions when session has none.
func (s *Store) Recent(ctx context.Context, session string, n int) ([]Entry, error) {
	out, err := s.query(ctx, `WHERE session = ?`, session, n)
	if err != nil || len(out) > 0 {
		return out, err
	}
	return s.query(ctx, `WHERE ? IS NOT NULL`, session, n)
}

func (s *Store) query(ctx context.Context, where, arg string, n int) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT ts, session, cwd, cmd, exit FROM commands `+where+` ORDER BY id DESC LIMIT ?`, arg, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var ts int64
		if err := rows.Scan(&ts, &e.Session, &e.Cwd, &e.Cmd, &e.Exit); err != nil {
			return nil, err
		}
		e.TS = time.Unix(ts, 0)
		out = append([]Entry{e}, out...)
	}
	return out, rows.Err()
}
