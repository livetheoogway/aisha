package client

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/livetheoogway/aisha/internal/backend"
	"github.com/livetheoogway/aisha/internal/config"
	"github.com/livetheoogway/aisha/internal/daemon"
	"github.com/livetheoogway/aisha/internal/ipc"
)

type fakeBackend struct {
	delay time.Duration
	got   chan backend.Request
}

func (f *fakeBackend) Complete(ctx context.Context, req backend.Request) (*backend.Result, error) {
	if f.got != nil {
		f.got <- req
	}
	select {
	case <-time.After(f.delay):
		return &backend.Result{Proposals: []backend.Proposal{{Cmd: "git diff develop...HEAD"}}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func startDaemon(t *testing.T, be backend.Backend) (*daemon.Server, context.CancelFunc, chan error) {
	t.Helper()
	dir := t.TempDir()
	for _, e := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(e, dir)
	}
	t.Setenv("AISHA_SOCKET", filepath.Join(dir, "s.sock"))
	t.Setenv("AISHA_NO_DAEMON", "")
	s := daemon.New(config.Default(), log.New(io.Discard, "", 0))
	s.Backend = be
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, config.Socket()) }()
	for i := 0; i < 200; i++ {
		if c, err := net.Dial("unix", config.Socket()); err == nil {
			c.Close()
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(func() {
		cancel()
		<-done
		s.Close()
	})
	return s, cancel, done
}

func TestAskViaDaemon(t *testing.T) {
	be := &fakeBackend{got: make(chan backend.Request, 1)}
	s, _, _ := startDaemon(t, be)

	rec, _ := Connect(false)
	_ = ipc.NewEncoder(rec).Send(ipc.Msg{Type: ipc.TypeRecord, Cmd: "export X_TOKEN=abc", Session: "s1"})
	rec.Close()
	for i := 0; i < 100; i++ {
		if es, _ := s.Store.Recent(context.Background(), "s1", 1); len(es) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	var statuses []string
	rep, err := Ask(context.Background(), ipc.Msg{Query: "diff", Session: "s1", Cwd: t.TempDir()},
		func(s string) { statuses = append(statuses, s) })
	if err != nil || len(rep.Commands) != 1 || rep.Commands[0].Cmd != "git diff develop...HEAD" {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
	if rep.Commands[0].Risk != "none" {
		t.Errorf("risk not rated: %+v", rep.Commands[0])
	}
	if len(statuses) < 2 {
		t.Errorf("statuses %v", statuses)
	}
	req := <-be.got
	if want := "[0] export X_TOKEN=‹redacted›"; !contains(req.Context, want) {
		t.Errorf("context missing %q:\n%s", want, req.Context)
	}
}

// scripted replies in order; used for Q&A and risk tests.
type scriptBackend struct {
	replies []*backend.Result
	got     []backend.Request
}

func (s *scriptBackend) Complete(_ context.Context, req backend.Request) (*backend.Result, error) {
	s.got = append(s.got, req)
	r := s.replies[0]
	if len(s.replies) > 1 {
		s.replies = s.replies[1:]
	}
	return r, nil
}

func TestAskQuestionThenAnswer(t *testing.T) {
	q := &backend.Question{Text: "Which diff?", Options: []string{"committed", "working tree"}}
	be := &scriptBackend{replies: []*backend.Result{
		{Question: q},
		{Proposals: []backend.Proposal{{Cmd: "git push --force", Risk: "none"}}},
	}}
	startDaemon(t, be)
	m := ipc.Msg{Query: "diff", Cwd: t.TempDir()}
	rep, err := Ask(context.Background(), m, func(string) {})
	if err != nil || rep.Question == nil || rep.Question.Text != "Which diff?" || len(rep.Commands) != 0 {
		t.Fatalf("want question, got %+v %v", rep, err)
	}
	m.Answers = []backend.Answer{{Question: q.Text, Answer: "committed"}}
	rep, err = Ask(context.Background(), m, func(string) {})
	if err != nil || len(rep.Commands) != 1 {
		t.Fatalf("want proposals, got %+v %v", rep, err)
	}
	if rep.Commands[0].Risk != "high" || rep.Commands[0].RiskWhy == "" {
		t.Errorf("classifier should raise risk: %+v", rep.Commands[0])
	}
	if got := be.got[1].Answers; len(got) != 1 || got[0].Answer != "committed" {
		t.Errorf("answers not forwarded: %+v", got)
	}
}

func TestQuestionLimit(t *testing.T) {
	be := &scriptBackend{replies: []*backend.Result{{Question: &backend.Question{Text: "again?"}}}}
	startDaemon(t, be)
	m := ipc.Msg{Query: "x", Cwd: t.TempDir(), Answers: []backend.Answer{{Question: "a", Answer: "b"}, {Question: "c", Answer: "d"}}}
	if _, err := Ask(context.Background(), m, func(string) {}); err == nil || err.Error() != backend.ErrNoCommand.Error() {
		t.Fatalf("want no-command error after %d questions, got %v", backend.MaxQuestions, err)
	}
}

func TestAskCancel(t *testing.T) {
	startDaemon(t, &fakeBackend{delay: 10 * time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Ask(ctx, ipc.Msg{Query: "x"}, func(string) {})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("err=%v after %s", err, time.Since(start))
	}
}

func TestVersionMismatchStopsDaemon(t *testing.T) {
	_, _, done := startDaemon(t, &fakeBackend{})
	c, err := Connect(false)
	if err != nil {
		t.Fatal(err)
	}
	_ = ipc.NewEncoder(c).Send(ipc.Msg{Type: ipc.TypeAsk, Version: "old"})
	r, _ := ipc.NewDecoder(c).Next()
	c.Close()
	if r.Message != ipc.ErrVersionMismatch {
		t.Fatalf("got %+v", r)
	}
	select {
	case err := <-done:
		done <- err // let cleanup drain
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not exit")
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func BenchmarkPingRoundTrip(b *testing.B) {
	dir := b.TempDir()
	for _, e := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		b.Setenv(e, dir)
	}
	b.Setenv("AISHA_SOCKET", filepath.Join(dir, "s.sock"))
	s := daemon.New(config.Default(), log.New(io.Discard, "", 0))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, config.Socket()) }()
	defer func() { cancel(); <-done }()
	for i := 0; i < 200; i++ {
		if _, err := Request(ipc.Msg{Type: ipc.TypePing}); err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Request(ipc.Msg{Type: ipc.TypePing}); err != nil {
			b.Fatal(err)
		}
	}
}
