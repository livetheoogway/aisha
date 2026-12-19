// Package daemon serves asks and history records over a unix socket.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/livetheoogway/aisha/internal/backend"
	"github.com/livetheoogway/aisha/internal/collect"
	"github.com/livetheoogway/aisha/internal/config"
	"github.com/livetheoogway/aisha/internal/history"
	"github.com/livetheoogway/aisha/internal/ipc"
	"github.com/livetheoogway/aisha/internal/redact"
	"github.com/livetheoogway/aisha/internal/risk"
	"github.com/livetheoogway/aisha/internal/secret"
	"github.com/livetheoogway/aisha/internal/version"
)

// CollectBudget is the per-collector time budget.
const CollectBudget = 50 * time.Millisecond

// Debug reports whether AISHA_DEBUG is set. Debug output is always redacted.
func Debug() bool { return os.Getenv("AISHA_DEBUG") != "" }

// Server handles requests. It works with or without a socket.
type Server struct {
	Config  config.Config
	Backend backend.Backend // nil: built from Config on demand
	Store   *history.Store  // nil: history disabled
	Log     *log.Logger

	env collect.Env
	git collect.Git

	mu       sync.Mutex
	active   int
	lastSeen time.Time
}

// New opens the history store and returns a Server.
func New(cfg config.Config, logger *log.Logger) *Server {
	s := &Server{Config: cfg, Log: logger, lastSeen: time.Now()}
	if st, err := history.Open(filepath.Join(config.DataDir(), "history.jsonl")); err == nil {
		s.Store = st
	} else {
		logger.Printf("history disabled: %v", err)
	}
	return s
}

// Close releases resources.
func (s *Server) Close() {
	if s.Store != nil {
		_ = s.Store.Close()
	}
}

// Ask answers one request, emitting status then proposals or error.
func (s *Server) Ask(ctx context.Context, m ipc.Msg, emit func(ipc.Msg)) {
	be, err := s.backend()
	if err != nil {
		emit(ipc.Msg{Type: ipc.TypeError, ID: m.ID, Message: err.Error()})
		return
	}
	emit(ipc.Msg{Type: ipc.TypeStatus, ID: m.ID, Phase: "reading", Detail: "gathering context…"})
	in := collect.Input{Cwd: m.Cwd, Shell: m.Shell, OS: m.OS, Term: m.Term, Path: m.Path, Session: m.Session}
	cs := []collect.Collector{&s.env}
	if s.Store != nil && s.Config.Privacy.History {
		cs = append(cs, &collect.History{Store: s.Store, N: 10})
	}
	if s.Config.Privacy.GitMetadata {
		cs = append(cs, &s.git)
	}
	block := collect.Format(collect.Run(ctx, in, CollectBudget, cs...))

	emit(ipc.Msg{Type: ipc.TypeStatus, ID: m.ID, Phase: "thinking", Detail: "thinking…"})
	res, err := be.Complete(ctx, backend.Request{
		Query: m.Query, Shell: m.Shell, OS: m.OS, Cwd: m.Cwd, Buffer: m.Buffer, Context: block,
		Answers: m.Answers,
	})
	if err != nil {
		emit(ipc.Msg{Type: ipc.TypeError, ID: m.ID, Message: err.Error()})
		return
	}
	if Debug() {
		s.Log.Printf("debug: ask %q: %d proposals, question=%v, answers=%d", redact.String(m.Query), len(res.Proposals), res.Question != nil, len(m.Answers))
	}
	if len(res.Proposals) == 0 {
		if res.Question != nil && len(m.Answers) < backend.MaxQuestions {
			emit(ipc.Msg{Type: ipc.TypeQuestion, ID: m.ID, Question: res.Question})
			return
		}
		emit(ipc.Msg{Type: ipc.TypeError, ID: m.ID, Message: backend.ErrNoCommand.Error()})
		return
	}
	emit(ipc.Msg{Type: ipc.TypeProposals, ID: m.ID, Commands: Rate(res.Proposals)})
}

// Rate applies the risk classifier; it only ever raises the model's level.
func Rate(ps []backend.Proposal) []backend.Proposal {
	for i := range ps {
		v := risk.Assess(ps[i].Cmd, ps[i].Risk)
		ps[i].Risk, ps[i].RiskWhy = v.Level.String(), v.Reason
	}
	return ps
}

// Record stores an executed command.
func (s *Server) Record(m ipc.Msg) {
	if s.Store == nil || m.Cmd == "" {
		return
	}
	e := history.Entry{Cmd: m.Cmd, Exit: m.Exit, Cwd: m.Cwd, Session: m.Session}
	if m.TS > 0 {
		e.TS = time.Unix(m.TS, 0)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Store.Add(ctx, e); err != nil {
		s.Log.Printf("record: %v", err)
	}
}

func (s *Server) backend() (backend.Backend, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Backend != nil {
		return s.Backend, nil
	}
	key := secret.APIKey()
	if key == "" && s.Config.Fast.Provider == "openai" {
		return nil, errors.New("no API key: run `aisha setup` or set AISHA_API_KEY")
	}
	hc, err := backend.NewHTTPClient(s.Config.Fast.CAFile)
	if err != nil {
		return nil, err
	}
	o := &backend.OpenAI{BaseURL: s.Config.Fast.BaseURL, APIKey: key, Model: s.Config.Fast.Model, HTTP: hc}
	if Debug() {
		o.Debug = s.Log
	}
	s.Backend = o
	return s.Backend, nil
}

// Serve listens on the socket until ctx is done or the daemon idles out.
func (s *Server) Serve(ctx context.Context, path string) error {
	ln, err := Listen(path)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	go s.idleWatch(ctx, stop)
	s.Log.Printf("listening on %s (%s)", path, version.ID())
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go s.handle(ctx, c, stop)
	}
}

func (s *Server) idleWatch(ctx context.Context, stop context.CancelFunc) {
	idle := s.Config.Daemon.IdleTimeout.Duration
	if idle <= 0 {
		return
	}
	t := time.NewTicker(min(idle/4, time.Minute))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			done := s.active == 0 && time.Since(s.lastSeen) > idle
			s.mu.Unlock()
			if done {
				s.Log.Printf("idle for %s, exiting", idle)
				stop()
				return
			}
		}
	}
}

func (s *Server) touch(delta int) {
	s.mu.Lock()
	s.active += delta
	s.lastSeen = time.Now()
	s.mu.Unlock()
}

func (s *Server) handle(ctx context.Context, c net.Conn, stop context.CancelFunc) {
	s.touch(1)
	defer s.touch(-1)
	defer c.Close()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wmu sync.Mutex
	enc := ipc.NewEncoder(c)
	emit := func(m ipc.Msg) {
		wmu.Lock()
		defer wmu.Unlock()
		_ = enc.Send(m)
	}
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()

	dec := ipc.NewDecoder(c)
	for {
		m, err := dec.Next()
		if err != nil {
			return // EOF cancels any in-flight ask via deferred cancel
		}
		switch m.Type {
		case ipc.TypeRecord:
			s.Record(m)
		case ipc.TypePing:
			emit(ipc.Msg{Type: ipc.TypePong, Version: version.ID()})
		case ipc.TypeShutdown:
			emit(ipc.Msg{Type: ipc.TypePong, Version: version.ID()})
			stop()
			return
		case ipc.TypeCancel:
			cancel()
		case ipc.TypeAsk:
			if m.Version != "" && m.Version != version.ID() {
				emit(ipc.Msg{Type: ipc.TypeError, ID: m.ID, Message: ipc.ErrVersionMismatch})
				s.Log.Printf("client build %s differs, exiting", m.Version)
				stop()
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.Ask(ctx, m, emit)
			}()
		}
	}
}

// Listen binds the socket, replacing a stale one.
func Listen(path string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if c, err := net.DialTimeout("unix", path, 100*time.Millisecond); err == nil {
		c.Close()
		return nil, fmt.Errorf("already running on %s", path)
	}
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return ln, nil
}
