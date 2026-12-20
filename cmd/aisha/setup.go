package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/livetheoogway/aisha/internal/client"
	"github.com/livetheoogway/aisha/internal/config"
	"github.com/livetheoogway/aisha/internal/daemon"
	"github.com/livetheoogway/aisha/internal/ipc"
	"github.com/livetheoogway/aisha/internal/secret"
)

type wizard struct {
	in  *bufio.Reader
	out io.Writer
}

func (w wizard) ask(prompt, def string) string {
	if def != "" {
		fmt.Fprintf(w.out, "%s [%s]: ", prompt, def)
	} else {
		fmt.Fprintf(w.out, "%s: ", prompt)
	}
	line, _ := w.in.ReadString('\n')
	if line = strings.TrimSpace(line); line == "" {
		return def
	}
	return line
}

func (w wizard) yes(prompt string) bool {
	return !strings.HasPrefix(strings.ToLower(w.ask(prompt+" (Y/n)", "")), "n")
}

func (w wizard) secret(prompt string) string {
	fmt.Fprintf(w.out, "%s: ", prompt)
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, _ := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(w.out)
		return strings.TrimSpace(string(b))
	}
	line, _ := w.in.ReadString('\n')
	return strings.TrimSpace(line)
}

func setup() int {
	w := wizard{in: bufio.NewReader(os.Stdin), out: os.Stdout}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "aisha: bad config, starting fresh:", err)
		cfg = config.Default()
	}
	fmt.Fprintln(w.out, "AIShA setup\n\nProvider:\n  1) OpenAI\n  2) Ollama (local, no key)\n  3) Other OpenAI-compatible (OpenRouter, Groq, LM Studio, ...)")
	def := map[string]string{"openai": "1", "ollama": "2", "openai-compatible": "3"}[cfg.Fast.Provider]
	switch w.ask("Choose", def) {
	case "2":
		cfg.Fast = keep(cfg.Fast, config.Providers["ollama"])
	case "3":
		cfg.Fast.Provider = "openai-compatible"
		cfg.Fast.BaseURL = w.ask("Base URL (…/v1)", cfg.Fast.BaseURL)
	default:
		cfg.Fast = keep(cfg.Fast, config.Providers["openai"])
	}
	cfg.Fast.Model = w.ask("Model", cfg.Fast.Model)

	if cfg.Fast.Provider != "ollama" {
		prompt := "API key"
		if secret.APIKey() != "" {
			prompt += " (Enter to keep current)"
		}
		if key := w.secret(prompt); key != "" {
			where, err := secret.Store(key)
			if err != nil {
				fmt.Fprintln(os.Stderr, "aisha: storing key:", err)
				return exitErr
			}
			fmt.Fprintln(w.out, "Key saved to", where)
		}
	}
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "aisha:", err)
		return exitErr
	}
	fmt.Fprintln(w.out, "Config saved to", config.File())
	_, _ = client.Request(ipc.Msg{Type: ipc.TypeShutdown}) // pick up new config

	fmt.Fprint(w.out, "Testing… ")
	if cmd, err := testAsk(cfg); err != nil {
		fmt.Fprintln(w.out, "failed:", err)
	} else {
		fmt.Fprintln(w.out, "ok →", cmd)
	}

	sh := shellName()
	rc, line, ok := shellSetup(sh)
	if !ok {
		fmt.Fprintf(w.out, "Shell %q is not supported (zsh, bash, fish).\n", sh)
	} else if b, _ := os.ReadFile(rc); strings.Contains(string(b), "aisha init "+sh) {
		fmt.Fprintln(w.out, "Shell already set up in", rc)
	} else if w.yes("Add AIShA to " + rc + "?") {
		if err := os.MkdirAll(filepath.Dir(rc), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "aisha:", err)
			return exitErr
		}
		if err := appendLine(rc, "\n"+line+"\n"); err != nil {
			fmt.Fprintln(os.Stderr, "aisha:", err)
			return exitErr
		}
		fmt.Fprintln(w.out, "Added. Run: exec", sh)
	} else {
		fmt.Fprintf(w.out, "Add this to %s yourself:\n  %s\n", rc, line)
	}
	fmt.Fprintln(w.out, "\nDone. Try: ai list files by size")
	return exitOK
}

// keep switches provider defaults but keeps user values when unchanged.
func keep(cur, def config.Fast) config.Fast {
	if cur.Provider == def.Provider {
		return cur
	}
	return def
}

func testAsk(cfg config.Config) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := daemon.New(cfg, log.New(io.Discard, "", 0))
	defer s.Close()
	cwd, _ := os.Getwd()
	var cmd string
	var err error
	s.Ask(ctx, ipc.Msg{Query: "list files", Shell: shellName(), OS: runtime.GOOS, Cwd: cwd}, func(m ipc.Msg) {
		switch m.Type {
		case ipc.TypeError:
			err = errors.New(m.Message)
		case ipc.TypeProposals:
			cmd = m.Commands[0].Cmd
		}
	})
	return cmd, err
}

// shellSetup returns the rc file and init line for a shell.
func shellSetup(sh string) (rc, line string, ok bool) {
	home, _ := os.UserHomeDir()
	switch sh {
	case "zsh":
		dir := os.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		return filepath.Join(dir, ".zshrc"), `eval "$(aisha init zsh)"`, true
	case "bash":
		rc := filepath.Join(home, ".bashrc")
		if runtime.GOOS == "darwin" {
			rc = filepath.Join(home, ".bash_profile") // macOS terminals start login shells
		}
		return rc, `eval "$(aisha init bash)"`, true
	case "fish":
		return filepath.Join(filepath.Dir(config.Dir()), "fish", "conf.d", "aisha.fish"), "aisha init fish | source", true
	}
	return "", "", false
}

func appendLine(path, s string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(s)
	return err
}
