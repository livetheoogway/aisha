package shell_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// The fake model proposes a command whose output differs from its text, so
// seeing "AISHA_0K" proves the command was placed in the line and run.
const (
	proposal = `echo AISHA_OK | tr O 0`
	ran      = "AISHA_0K"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "aisha-bin")
	if err != nil {
		panic(err)
	}
	bin = dir
	build := exec.Command("go", "build", "-o", filepath.Join(dir, "aisha"), "../cmd/aisha")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type term struct {
	t    *testing.T
	f    *os.File
	home string
	path string
	mu   sync.Mutex
	out  bytes.Buffer
}

func (tm *term) send(s string) {
	tm.t.Helper()
	if _, err := tm.f.WriteString(s); err != nil {
		tm.t.Fatal(err)
	}
}

// expect waits until want appears after offset from; returns the new offset.
func (tm *term) expect(want string, from int) int {
	tm.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tm.mu.Lock()
		b := tm.out.Bytes()
		if i := bytes.Index(b[min(from, len(b)):], []byte(want)); i >= 0 {
			n := from + i + len(want)
			tm.mu.Unlock()
			return n
		}
		tm.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.t.Fatalf("timed out waiting for %q; screen tail:\n%q", want, tail(tm.out.String(), 800))
	return 0
}

func (tm *term) len() int {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.out.Len()
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

func start(t *testing.T, shell string) *term {
	t.Helper()
	path, err := exec.LookPath(shell)
	if shell == "bash" {
		// The integration needs bash 4+; prefer Homebrew's bash on macOS.
		for _, p := range []string{"/opt/homebrew/bin/bash", "/usr/local/bin/bash"} {
			if _, e := os.Stat(p); e == nil {
				path, err = p, nil
				break
			}
		}
	}
	if err != nil {
		t.Skipf("%s not installed", shell)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"proposals\":[{\"cmd\":\"` + proposal + `\",\"risk\":\"none\"}]}"}}]}`))
	}))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	// Unix socket paths are length-limited, so use a short unique dir.
	sockDir, err := os.MkdirTemp("", "ait")
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(sockDir, "s.sock")
	env := append(os.Environ(),
		"HOME="+home, "XDG_CONFIG_HOME="+home+"/.config", "XDG_DATA_HOME="+home+"/.data",
		"XDG_CACHE_HOME="+home+"/.cache", "AISHA_SOCKET="+sock,
		"AISHA_BASE_URL="+srv.URL, "AISHA_API_KEY=k", "AISHA_NO_KEYCHAIN=1",
		"AISHA_NO_DAEMON=1", "AISHA_NO_ANIM=1", "NO_COLOR=1", "AISHA_SESSION=",
		"PATH="+bin+":"+os.Getenv("PATH"), "TERM=xterm-256color", "ZDOTDIR="+home,
	)
	var cmd *exec.Cmd
	switch shell {
	case "zsh":
		rc := "PS1='$ '\neval \"$(aisha init zsh)\"\n"
		if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte(rc), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd = exec.Command(path, "-d", "-i") // -d: skip /etc rc files (Ubuntu runs compinit)
	case "bash":
		rc := filepath.Join(home, "rc")
		if err := os.WriteFile(rc, []byte("PS1='$ '\neval \"$(aisha init bash)\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd = exec.Command(path, "--noprofile", "--rcfile", rc, "-i")
	case "fish":
		cmd = exec.Command(path, "--no-config", "-i", "-C",
			"function fish_prompt; echo -n '$ '; end; aisha init fish | source")
	}
	cmd.Env = env
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 160})
	if err != nil {
		t.Fatal(err)
	}
	tm := &term{t: t, f: f, home: home, path: path}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				tm.mu.Lock()
				tm.out.Write(buf[:n])
				// fish 4 queries the terminal; answer so it doesn't stall.
				if bytes.Contains(buf[:n], []byte("\x1b[c")) || bytes.Contains(buf[:n], []byte("\x1b[0c")) {
					_, _ = f.WriteString("\x1b[?62;22c")
				}
				tm.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = exec.Command(filepath.Join(bin, "aisha"), "daemon", "stop").Run()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		f.Close()
		os.RemoveAll(sockDir)
	})
	tm.expect("$ ", 0)
	return tm
}

func TestShells(t *testing.T) {
	for _, sh := range []string{"zsh", "bash", "fish"} {
		t.Run(sh, func(t *testing.T) {
			t.Run("ai", func(t *testing.T) {
				tm := start(t, sh)
				at := tm.len()
				tm.send("ai print ok\r")
				at = tm.expect(proposal, at)
				if sh == "bash" {
					tm.expect("↑ to edit", at)
					time.Sleep(100 * time.Millisecond)
					tm.send("\x1b[A") // recall from history
					at = tm.expect(proposal, tm.len())
				}
				time.Sleep(100 * time.Millisecond)
				tm.send("\r")
				tm.expect(ran, at)
			})
			t.Run("hotkey", func(t *testing.T) {
				tm := start(t, sh)
				if sh == "bash" {
					v, _ := exec.Command(tm.path, "-c", "echo ${BASH_VERSINFO[0]}").Output()
					if strings.TrimSpace(string(v)) < "4" {
						t.Skip("hotkey needs bash 4+")
					}
				}
				tm.send("print ok")
				at := tm.expect("print ok", 0)
				tm.send("\x00") // Ctrl+Space
				at = tm.expect(proposal, at)
				time.Sleep(100 * time.Millisecond)
				tm.send("\r")
				tm.expect(ran, at)
			})
			t.Run("history", func(t *testing.T) {
				tm := start(t, sh)
				tm.send("echo recorded_cmd_1\r")
				tm.expect("recorded_cmd_1\r\n", 0)
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					b, _ := os.ReadFile(filepath.Join(tm.home, ".data", "aisha", "history.jsonl"))
					if strings.Contains(string(b), "echo recorded_cmd_1") {
						return
					}
					time.Sleep(50 * time.Millisecond)
				}
				t.Fatal("command not recorded")
			})
		})
	}
}
