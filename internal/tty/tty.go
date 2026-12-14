// Package tty draws on /dev/tty so stdout stays clean for the command.
package tty

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"golang.org/x/term"
)

const (
	purple      = "#a855f7"
	hideCursor  = "\x1b[?25l"
	showCursor  = "\x1b[?25h"
	clearLine   = "\r\x1b[2K"
	resetCursor = "\x1b]112\a"
)

var frames = []string{"◐", "◓", "◑", "◒"}

// UI owns the terminal while a request is in flight.
type UI struct {
	f      *os.File
	w      io.Writer
	state  *term.State
	color  bool
	anim   bool
	status string
	mu     sync.Mutex
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

// Open takes over /dev/tty. Returns a no-op UI if there is no terminal.
// cancel is called on Esc or Ctrl+C.
func Open(cancel context.CancelFunc) *UI {
	u := &UI{w: io.Discard, stop: make(chan struct{}), done: make(chan struct{})}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		close(u.done)
		return u
	}
	u.f, u.w = f, f
	u.color = os.Getenv("NO_COLOR") == ""
	u.anim = u.color && os.Getenv("AISHA_NO_ANIM") == ""
	if st, err := term.MakeRaw(int(f.Fd())); err == nil {
		u.state = st
		go u.readKeys(cancel)
	}
	if u.color {
		fmt.Fprintf(u.w, "\x1b]12;%s\a", purple)
	}
	fmt.Fprint(u.w, hideCursor)
	u.status = "thinking…"
	go u.spin()
	return u
}

// Status updates the spinner text.
func (u *UI) Status(s string) {
	u.mu.Lock()
	u.status = s
	u.mu.Unlock()
}

// Close restores the terminal. Safe to call more than once.
func (u *UI) Close() {
	u.once.Do(func() {
		close(u.stop)
		<-u.done
		if u.f == nil {
			return
		}
		fmt.Fprint(u.w, clearLine+showCursor)
		if u.color {
			fmt.Fprint(u.w, resetCursor)
		}
		if u.state != nil {
			_ = term.Restore(int(u.f.Fd()), u.state)
		}
		_ = u.f.Close()
	})
}

// Errorf prints an error line after the UI is closed.
func (u *UI) Errorf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if u.color {
		msg = "\x1b[31m" + msg + "\x1b[0m"
	}
	fmt.Fprintln(os.Stderr, "aisha: "+msg)
}

func (u *UI) spin() {
	defer close(u.done)
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for i := 0; ; i++ {
		u.mu.Lock()
		s := u.status
		u.mu.Unlock()
		frame := frames[i%len(frames)]
		if !u.anim {
			frame = "*"
		}
		if u.color {
			fmt.Fprintf(u.w, "%s\x1b[38;2;168;85;247m%s %s\x1b[0m", clearLine, frame, s)
		} else {
			fmt.Fprintf(u.w, "%s%s %s", clearLine, frame, s)
		}
		select {
		case <-u.stop:
			return
		case <-t.C:
		}
	}
}

func (u *UI) readKeys(cancel context.CancelFunc) {
	buf := make([]byte, 16)
	for {
		n, err := u.f.Read(buf)
		if err != nil {
			return
		}
		for _, b := range buf[:n] {
			if b == 0x1b || b == 0x03 {
				cancel()
				return
			}
		}
	}
}
