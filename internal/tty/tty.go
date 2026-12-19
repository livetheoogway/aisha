// Package tty draws on /dev/tty so stdout stays clean for the command.
//
// It is intentionally dependency-free (no TUI framework) to keep client
// start-up under the 10 ms budget.
package tty

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// ErrCanceled is returned when the user presses Esc or Ctrl+C in a prompt.
var ErrCanceled = errors.New("canceled")

// ErrNoTTY is returned by prompts when there is no terminal to ask on.
var ErrNoTTY = errors.New("no terminal")

const (
	purple      = "#a855f7"
	hideCursor  = "\x1b[?25l"
	showCursor  = "\x1b[?25h"
	clearLine   = "\r\x1b[2K"
	clearDown   = "\x1b[J"
	resetCursor = "\x1b]112\a"

	sgrReset  = "\x1b[0m"
	sgrPurple = "\x1b[38;2;168;85;247m"
	sgrSel    = "\x1b[48;2;168;85;247;97m"
	sgrCyan   = "\x1b[1;36m"
	sgrRed    = "\x1b[1;31m"
	sgrYellow = "\x1b[33m"
	sgrDim    = "\x1b[2m"
)

var frames = []string{"◐", "◓", "◑", "◒"}

// UI owns the terminal for the life of one request.
type UI struct {
	f      *os.File
	w      io.Writer
	state  *term.State
	color  bool
	anim   bool
	cancel context.CancelFunc
	keys   chan string

	mu     sync.Mutex
	status string
	stop   chan struct{} // nil when the spinner is paused
	done   chan struct{}
	once   sync.Once
}

// Open takes over /dev/tty and starts the spinner. Returns a non-interactive
// UI if there is no terminal. cancel is called on Esc or Ctrl+C while busy.
func Open(cancel context.CancelFunc) *UI {
	u := &UI{w: io.Discard, cancel: cancel}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return u
	}
	u.f, u.w = f, f
	u.color = os.Getenv("NO_COLOR") == ""
	u.anim = u.color && os.Getenv("AISHA_NO_ANIM") == ""
	if st, err := term.MakeRaw(int(f.Fd())); err == nil {
		u.state = st
		u.keys = make(chan string, 8)
		go u.readKeys()
	}
	if u.color {
		fmt.Fprintf(u.w, "\x1b]12;%s\a", purple)
	}
	fmt.Fprint(u.w, hideCursor)
	u.Resume("thinking…")
	return u
}

// Interactive reports whether prompts can be shown.
func (u *UI) Interactive() bool { return u.keys != nil }

// Status updates the spinner text.
func (u *UI) Status(s string) {
	u.mu.Lock()
	u.status = s
	u.mu.Unlock()
}

// Resume (re)starts the spinner with the given status.
func (u *UI) Resume(status string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status = status
	if u.f == nil || u.stop != nil {
		return
	}
	u.stop, u.done = make(chan struct{}), make(chan struct{})
	go u.spin(u.stop, u.done)
}

// Pause stops the spinner and clears its line.
func (u *UI) Pause() {
	u.mu.Lock()
	stop, done := u.stop, u.done
	u.stop = nil
	u.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	<-done
	fmt.Fprint(u.w, clearLine)
}

// Close restores the terminal. Safe to call more than once.
func (u *UI) Close() {
	u.once.Do(func() {
		u.Pause()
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

// Errorf prints an error line; call after Close.
func (u *UI) Errorf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if u.color {
		msg = sgrRed + msg + sgrReset
	}
	fmt.Fprintln(os.Stderr, "aisha: "+msg)
}

func (u *UI) spin(stop, done chan struct{}) {
	defer close(done)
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
		fmt.Fprint(u.w, clearLine+u.paint(sgrPurple, frame+" "+s))
		select {
		case <-stop:
			return
		case <-t.C:
		case k := <-u.keys:
			if isCancel(k) {
				u.cancel()
			}
		}
	}
}

func (u *UI) readKeys() {
	buf := make([]byte, 64)
	for {
		n, err := u.f.Read(buf)
		if err != nil {
			close(u.keys)
			return
		}
		u.keys <- string(buf[:n])
	}
}

func (u *UI) paint(sgr, s string) string {
	if !u.color || sgr == "" {
		return s
	}
	return sgr + s + sgrReset
}

// key names
const (
	keyUp     = "up"
	keyDown   = "down"
	keyEnter  = "enter"
	keyCancel = "cancel"
	keyBack   = "back"
)

func isCancel(k string) bool { return k == "\x1b" || strings.ContainsRune(k, 0x03) }

// decode maps a raw read to a key name, or returns the text itself.
func decode(k string) string {
	switch {
	case isCancel(k):
		return keyCancel
	case k == "\x1b[A", k == "\x1bOA", k == "\x10":
		return keyUp
	case k == "\x1b[B", k == "\x1bOB", k == "\x0e":
		return keyDown
	case k == "\r", k == "\n", k == "\r\n":
		return keyEnter
	case k == "\x7f", k == "\x08":
		return keyBack
	case strings.HasPrefix(k, "\x1b"):
		return "" // other escape sequences are ignored
	}
	return k
}

// screen redraws a block of lines below the cursor.
type screen struct {
	u     *UI
	lines int
}

func (s *screen) draw(lines []string) {
	s.clear()
	width := 0
	if w, _, err := term.GetSize(int(s.u.f.Fd())); err == nil {
		width = w
	}
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString("\r" + fit(l, width))
	}
	fmt.Fprint(s.u.w, b.String())
	s.lines = len(lines)
}

func (s *screen) clear() {
	if s.lines > 1 {
		fmt.Fprintf(s.u.w, "\x1b[%dA", s.lines-1)
	}
	fmt.Fprint(s.u.w, "\r"+clearDown)
	s.lines = 0
}

// fit truncates to the terminal width, ignoring SGR sequences, so lines
// never wrap (wrapping would break the redraw arithmetic).
func fit(s string, width int) string {
	if width <= 1 {
		return s
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := strings.IndexByte(s[i:], 'm')
			if j < 0 {
				break
			}
			b.WriteString(s[i : i+j+1])
			i += j + 1
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if n == width-1 {
			b.WriteString("…" + sgrResetIfAny(s))
			return b.String()
		}
		b.WriteRune(r)
		n++
		i += sz
	}
	return b.String()
}

func sgrResetIfAny(s string) string {
	if strings.Contains(s, "\x1b[") {
		return sgrReset
	}
	return ""
}

// Row is one picker entry.
type Row struct {
	Text string
	Note string
	Risk string // "none", "low" or "high"
}

// Pick shows a list and returns the chosen index. Up/Down (or Ctrl+P/N,
// j/k), digits 1-9, Enter to choose, Esc to cancel.
func (u *UI) Pick(rows []Row) (int, error) {
	if !u.Interactive() {
		return 0, ErrNoTTY
	}
	u.Pause()
	sc := &screen{u: u}
	defer sc.clear()
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r.Text))
	}
	sel := 0
	render := func() {
		lines := make([]string, len(rows)+1)
		for i, r := range rows {
			lines[i] = u.row(i == sel, fmt.Sprintf("%-*s", width, r.Text), r.Note, r.Risk)
		}
		lines[len(rows)] = u.paint(sgrDim, "  ↑/↓ move · enter insert · esc cancel")
		sc.draw(lines)
	}
	for {
		render()
		k, ok := <-u.keys
		if !ok {
			return 0, ErrCanceled
		}
		switch d := decode(k); d {
		case keyCancel:
			return 0, ErrCanceled
		case keyUp, "k":
			sel = (sel - 1 + len(rows)) % len(rows)
		case keyDown, "j", "\t":
			sel = (sel + 1) % len(rows)
		case keyEnter:
			return sel, nil
		default:
			if len(d) == 1 && d[0] >= '1' && int(d[0]-'1') < len(rows) {
				return int(d[0] - '1'), nil
			}
		}
	}
}

func (u *UI) row(selected bool, text, note, risk string) string {
	badge := ""
	switch risk {
	case "high":
		badge = "  " + u.paint(sgrRed, u.glyph("⚠ high", "[HIGH]"))
	case "low":
		badge = "  " + u.paint(sgrYellow, "low")
	}
	if note != "" {
		note = "  " + u.paint(sgrDim, note)
	}
	if selected {
		if u.color {
			return u.paint(sgrPurple, "❯ ") + sgrSel + " " + text + " " + sgrReset + note + badge
		}
		return "> " + text + note + badge
	}
	return "   " + text + " " + note + badge
}

func (u *UI) glyph(fancy, plain string) string {
	if u.color {
		return fancy
	}
	return plain
}

const typeOwn = "type your own…"

// Ask shows a clarifying question with options plus a free-text entry and
// returns the answer.
func (u *UI) Ask(question string, options []string) (string, error) {
	if !u.Interactive() {
		return "", ErrNoTTY
	}
	u.Pause()
	sc := &screen{u: u}
	defer sc.clear()
	items := append(append([]string{}, options...), typeOwn)
	sel := 0
	typing := len(options) == 0
	var text []rune
	render := func() {
		lines := []string{u.paint(sgrCyan, "? "+question)}
		for i, it := range items {
			if i == len(items)-1 {
				prefix := u.glyph("› ", "> ")
				if typing {
					cur := u.paint(sgrPurple, "█")
					lines = append(lines, "  "+u.paint(sgrPurple, prefix)+string(text)+cur)
					continue
				}
				it = prefix + it
			}
			lines = append(lines, u.row(i == sel && !typing, it, "", ""))
		}
		sc.draw(lines)
	}
	for {
		render()
		k, ok := <-u.keys
		if !ok {
			return "", ErrCanceled
		}
		d := decode(k)
		if d == keyCancel {
			if typing && len(options) > 0 {
				typing, text = false, nil
				continue
			}
			return "", ErrCanceled
		}
		if typing {
			switch d {
			case keyEnter:
				if a := strings.TrimSpace(string(text)); a != "" {
					return a, nil
				}
			case keyBack:
				if len(text) > 0 {
					text = text[:len(text)-1]
				}
			case keyUp:
				if len(options) > 0 {
					typing, sel = false, len(options)-1
				}
			case keyDown, "":
			default:
				for _, r := range d {
					if r >= 0x20 {
						text = append(text, r)
					}
				}
			}
			continue
		}
		switch d {
		case keyUp, "k":
			sel = (sel - 1 + len(items)) % len(items)
		case keyDown, "j", "\t":
			sel = (sel + 1) % len(items)
		case keyEnter:
			if sel == len(items)-1 {
				typing = true
				continue
			}
			return items[sel], nil
		default:
			if len(d) == 1 && d[0] >= '1' && int(d[0]-'1') < len(options) {
				return options[d[0]-'1'], nil
			}
			if len(d) > 0 && d[0] >= 0x20 && d != "j" && d != "k" {
				typing, text = true, []rune(d) // start typing directly
			}
		}
	}
}

// Input reads a free-text request. Enter submits; pasted newlines become
// spaces. Ctrl+U clears, Ctrl+W deletes a word, Esc cancels.
func (u *UI) Input(prompt string) (string, error) {
	if !u.Interactive() {
		return "", ErrNoTTY
	}
	u.Pause()
	sc := &screen{u: u}
	defer sc.clear()
	var text []rune
	width := 0
	if w, _, err := term.GetSize(int(u.f.Fd())); err == nil {
		width = w
	}
	for {
		// Show the tail so long input never wraps.
		shown := text
		room := width - utf8.RuneCountInString(prompt) - 3
		if width > 0 && room > 0 && len(shown) > room {
			shown = append([]rune("…"), shown[len(shown)-room+1:]...)
		}
		sc.draw([]string{u.paint(sgrPurple, prompt) + string(shown) + u.paint(sgrPurple, "█")})
		k, ok := <-u.keys
		if !ok {
			return "", ErrCanceled
		}
		if d := decode(k); d == keyCancel {
			return "", ErrCanceled
		} else if d == "" {
			continue // arrows and other escape sequences
		}
		submit := false
		rs := []rune(k)
		for i, r := range rs {
			switch {
			case r == 0x7f || r == 0x08:
				if len(text) > 0 {
					text = text[:len(text)-1]
				}
			case r == 0x15: // Ctrl+U
				text = nil
			case r == 0x17: // Ctrl+W
				t := strings.TrimRight(string(text), " ")
				text = []rune(t[:strings.LastIndexByte(t, ' ')+1])
			case r == '\r' || r == '\n':
				if i == len(rs)-1 {
					submit = true // trailing Enter submits; pasted newlines become spaces
				} else {
					text = append(text, ' ')
				}
			case r == '\t':
				text = append(text, ' ')
			case r >= 0x20:
				text = append(text, r)
			}
		}
		if submit {
			if q := strings.TrimSpace(string(text)); q != "" {
				return q, nil
			}
		}
	}
}

// Confirm asks before inserting a high-risk command. Only 'y' accepts.
func (u *UI) Confirm(cmd, reason string) (bool, error) {
	if !u.Interactive() {
		return false, ErrNoTTY
	}
	u.Pause()
	sc := &screen{u: u}
	defer sc.clear()
	lines := []string{
		"  " + u.paint(sgrRed, u.glyph("⚠ HIGH RISK", "!! HIGH RISK")) + "  " + cmd,
	}
	if reason != "" {
		lines = append(lines, "    "+u.paint(sgrDim, reason))
	}
	lines = append(lines, "  Insert anyway? (it will not run) [y/N] ")
	sc.draw(lines)
	k, ok := <-u.keys
	if !ok {
		return false, ErrCanceled
	}
	return k == "y" || k == "Y", nil
}
