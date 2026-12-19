// Package client talks to the daemon, starting it on demand.
package client

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/livetheoogway/aisha/internal/backend"
	"github.com/livetheoogway/aisha/internal/config"
	"github.com/livetheoogway/aisha/internal/daemon"
	"github.com/livetheoogway/aisha/internal/ipc"
	"github.com/livetheoogway/aisha/internal/version"
)

const startWait = time.Second

// Reply is the outcome of one ask: proposals, or a clarifying question.
type Reply struct {
	Commands []backend.Proposal
	Question *backend.Question
}

// Ask sends a request and returns proposals or a question. status receives
// progress text. Falls back to in-process handling if the daemon cannot start.
func Ask(ctx context.Context, m ipc.Msg, status func(string)) (Reply, error) {
	m.Type, m.ID, m.Version = ipc.TypeAsk, "r1", version.ID()
	if os.Getenv("AISHA_NO_DAEMON") != "" {
		return askLocal(ctx, m, status)
	}
	for attempt := 0; attempt < 2; attempt++ {
		conn, err := Connect(true)
		if err != nil {
			return askLocal(ctx, m, status)
		}
		cmds, err := roundTrip(ctx, conn, m, status)
		if err != nil && err.Error() == ipc.ErrVersionMismatch {
			waitGone(config.Socket())
			continue
		}
		return cmds, err
	}
	return askLocal(ctx, m, status)
}

func roundTrip(ctx context.Context, conn net.Conn, m ipc.Msg, status func(string)) (Reply, error) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := ipc.NewEncoder(conn).Send(m); err != nil {
		return Reply{}, err
	}
	dec := ipc.NewDecoder(conn)
	for {
		r, err := dec.Next()
		if err != nil {
			if ctx.Err() != nil {
				return Reply{}, ctx.Err()
			}
			if errors.Is(err, io.EOF) {
				return Reply{}, errors.New("daemon closed connection")
			}
			return Reply{}, err
		}
		switch r.Type {
		case ipc.TypeStatus:
			status(r.Detail)
		case ipc.TypeError:
			return Reply{}, errors.New(r.Message)
		case ipc.TypeProposals:
			return Reply{Commands: r.Commands}, nil
		case ipc.TypeQuestion:
			return Reply{Question: r.Question}, nil
		}
	}
}

func askLocal(ctx context.Context, m ipc.Msg, status func(string)) (Reply, error) {
	cfg, err := config.Load()
	if err != nil {
		return Reply{}, err
	}
	s := daemon.New(cfg, log.New(io.Discard, "", 0))
	defer s.Close()
	var out Reply
	var outErr error
	s.Ask(ctx, m, func(r ipc.Msg) {
		switch r.Type {
		case ipc.TypeStatus:
			status(r.Detail)
		case ipc.TypeError:
			outErr = errors.New(r.Message)
		case ipc.TypeProposals:
			out.Commands = r.Commands
		case ipc.TypeQuestion:
			out.Question = r.Question
		}
	})
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	return out, outErr
}

// Connect dials the daemon, optionally starting it.
func Connect(start bool) (net.Conn, error) {
	path := config.Socket()
	if c, err := net.Dial("unix", path); err == nil || !start {
		return c, err
	}
	if err := spawn(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(startWait)
	for time.Now().Before(deadline) {
		if c, err := net.Dial("unix", path); err == nil {
			return c, nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil, errors.New("daemon did not start")
}

// Request sends one message and returns the first reply.
func Request(m ipc.Msg) (ipc.Msg, error) {
	c, err := Connect(false)
	if err != nil {
		return ipc.Msg{}, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if err := ipc.NewEncoder(c).Send(m); err != nil {
		return ipc.Msg{}, err
	}
	return ipc.NewDecoder(c).Next()
}

func spawn() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(config.CacheDir(), 0o700); err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(config.CacheDir(), "daemon.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(exe, "daemon")
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func waitGone(path string) {
	deadline := time.Now().Add(startWait)
	for time.Now().Before(deadline) {
		c, err := net.Dial("unix", path)
		if err != nil {
			return
		}
		c.Close()
		time.Sleep(10 * time.Millisecond)
	}
}
