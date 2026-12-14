// Command aisha turns free text into a shell command typed into the prompt.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/tushar-naik/aisha/internal/backend"
	"github.com/tushar-naik/aisha/internal/tty"
	"github.com/tushar-naik/aisha/shell"
)

var version = "dev"

const (
	exitOK     = 0
	exitErr    = 1
	exitUsage  = 2
	exitCancel = 130
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return exitUsage
	}
	switch args[0] {
	case "ask":
		return ask(args[1:])
	case "init":
		return initShell(args[1:])
	case "version", "--version", "-v":
		fmt.Println(version)
		return exitOK
	case "help", "--help", "-h":
		usage()
		return exitOK
	default:
		usage()
		return exitUsage
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: aisha <command>

  ask <text>    print a shell command for <text>
  init <shell>  print shell integration (zsh)
  version       print version

env:
  AISHA_API_KEY   API key (falls back to OPENAI_API_KEY)
  AISHA_BASE_URL  OpenAI-compatible endpoint (default https://api.openai.com/v1)
  AISHA_MODEL     model (default gpt-4.1-mini)
`)
}

func initShell(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: aisha init zsh")
		return exitUsage
	}
	s, err := shell.Script(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "aisha:", err)
		return exitUsage
	}
	fmt.Print(s)
	return exitOK
}

func ask(args []string) int {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	sh := fs.String("shell", shellName(), "target shell")
	buf := fs.String("buffer", "", "current prompt buffer")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		fmt.Fprintln(os.Stderr, "usage: aisha ask <text>")
		return exitUsage
	}

	be, err := newBackend()
	if err != nil {
		fmt.Fprintln(os.Stderr, "aisha:", err)
		return exitErr
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sigs
		cancel()
	}()

	ui := tty.Open(cancel)
	defer ui.Close()

	cwd, _ := os.Getwd()
	res, err := be.Complete(ctx, backend.Request{
		Query: query, Shell: *sh, OS: runtime.GOOS, Cwd: cwd, Buffer: *buf,
	})
	ui.Close()
	if ctx.Err() != nil {
		return exitCancel
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New("timed out")
		}
		ui.Errorf("%v", err)
		return exitErr
	}
	fmt.Println(res.Proposals[0].Cmd)
	return exitOK
}

func newBackend() (backend.Backend, error) {
	key := firstEnv("AISHA_API_KEY", "OPENAI_API_KEY")
	base := firstEnv("AISHA_BASE_URL")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	model := firstEnv("AISHA_MODEL")
	if model == "" {
		model = "gpt-4.1-mini"
	}
	if key == "" && strings.Contains(base, "api.openai.com") {
		return nil, errors.New("set AISHA_API_KEY (or OPENAI_API_KEY)")
	}
	return &backend.OpenAI{BaseURL: base, APIKey: key, Model: model}, nil
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func shellName() string {
	s := os.Getenv("SHELL")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	if s == "" {
		return "sh"
	}
	return s
}
