// Package history stores executed shell commands in an append-only
// NDJSON log, indexed in memory by the daemon.
package history

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxEntries bounds the log; older entries are compacted away.
const MaxEntries = 50000

// Entry is one executed command.
type Entry struct {
	Cmd     string    `json:"cmd"`
	Exit    int       `json:"exit"`
	Cwd     string    `json:"cwd,omitempty"`
	Session string    `json:"session,omitempty"`
	TS      time.Time `json:"ts"`
}

// Store is a history log.
type Store struct {
	mu      sync.Mutex
	path    string
	f       *os.File
	entries []Entry
}

// Open loads (creating if needed) the log at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: path}
	if b, err := os.ReadFile(path); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.Cmd != "" {
				s.entries = append(s.entries, e)
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if len(s.entries) > MaxEntries {
		if err := s.compact(); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	s.f = f
	return s, nil
}

// Close closes the log.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Close()
}

// Add appends an entry.
func (s *Store) Add(_ context.Context, e Entry) error {
	if e.TS.IsZero() {
		e.TS = time.Now()
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.f.Write(append(b, '\n')); err != nil {
		return err
	}
	s.entries = append(s.entries, e)
	if len(s.entries) > MaxEntries*2 {
		_ = s.f.Close()
		if err := s.compact(); err != nil {
			return err
		}
		s.f, err = os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}
	return err
}

// Recent returns up to n latest entries for session, oldest first.
// Falls back to all sessions when session has none.
func (s *Store) Recent(_ context.Context, session string, n int) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.last(n, func(e Entry) bool { return e.Session == session })
	if len(out) == 0 {
		out = s.last(n, func(Entry) bool { return true })
	}
	return out, nil
}

func (s *Store) last(n int, keep func(Entry) bool) []Entry {
	var out []Entry
	for i := len(s.entries) - 1; i >= 0 && len(out) < n; i-- {
		if keep(s.entries[i]) {
			out = append(out, s.entries[i])
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// compact rewrites the log with the newest MaxEntries entries.
func (s *Store) compact() error {
	s.entries = append([]Entry(nil), s.entries[len(s.entries)-min(len(s.entries), MaxEntries):]...)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, e := range s.entries {
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
