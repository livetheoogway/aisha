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
	"time"

	"github.com/livetheoogway/aisha/internal/backend"
	"github.com/livetheoogway/aisha/internal/client"
	"github.com/livetheoogway/aisha/internal/config"
	"github.com/livetheoogway/aisha/internal/ipc"
	"github.com/livetheoogway/aisha/internal/tty"
	"github.com/livetheoogway/aisha/internal/version"
	"github.com/livetheoogway/aisha/shell"
)

const (
	exitOK     = 0
	exitErr    = 1
	exitUsage  = 2
	exitCancel = 130

	askTimeout = 45 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return ask(nil) // interactive prompt
	}
	switch args[0] {
	case "ask":
		return ask(args[1:])
	case "init":
		return initShell(args[1:])
	case "daemon":
		return daemonCmd(args[1:])
	case "setup":
		return setup()
	case "record":
		return record(args[1:])
	case "version", "--version", "-v":
		fmt.Println(version.Version)
		return exitOK
	case "help", "--help", "-h":
		usage()
		return exitOK
	default:
		if strings.HasPrefix(args[0], "-") {
			usage()
			return exitUsage
		}
		return ask(args) // aisha <text>
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: aisha <command>

  setup                      configure provider, key and shell
  (no args)                  type a request interactively
  <text>, ask <text>         print a shell command for <text>
  ask --all <text>           print every proposal with risk and reason
  ask --yes <text>           skip the high-risk confirmation
  init <shell>               print shell integration (zsh, bash, fish)
  daemon [run|stop|status]   manage the background daemon
  version                    print version

env overrides: AISHA_API_KEY, AISHA_BASE_URL, AISHA_MODEL, AISHA_NO_ANIM, NO_COLOR
`)
}

func initShell(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: aisha init zsh|bash|fish")
		return exitUsage
	}
	s, err := shell.Script(args[0], config.Socket())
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
	all := fs.Bool("all", false, "print every proposal with risk and reason")
	yes := fs.Bool("yes", false, "insert high-risk commands without confirmation")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))

	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sigs
		cancel()
	}()

	ui := tty.Open(cancel)
	defer ui.Close()
	if query == "" {
		var err error
		query, err = ui.Input("ai ❯ ")
		if errors.Is(err, tty.ErrNoTTY) {
			ui.Close()
			fmt.Fprintln(os.Stderr, "usage: aisha ask <text>")
			return exitUsage
		}
		if err != nil {
			return exitCancel
		}
		ui.Resume("thinking…")
	}

	cwd, _ := os.Getwd()
	m := ipc.Msg{
		Query: query, Shell: *sh, OS: runtime.GOOS, Cwd: cwd, Buffer: *buf,
		Term: os.Getenv("TERM"), Path: os.Getenv("PATH"), Session: os.Getenv("AISHA_SESSION"),
	}
	var cmds []backend.Proposal
	for {
		rep, err := client.Ask(ctx, m, ui.Status)
		ui.Pause()
		if code, done := askFailed(ctx, ui, err); done {
			return code
		}
		if rep.Question == nil {
			cmds = rep.Commands
			break
		}
		ans, err := ui.Ask(rep.Question.Text, rep.Question.Options)
		if errors.Is(err, tty.ErrNoTTY) {
			ui.Close()
			ui.Errorf("needs clarification: %s", rep.Question.Text)
			return exitErr
		}
		if err != nil {
			return exitCancel
		}
		m.Answers = append(m.Answers, backend.Answer{Question: rep.Question.Text, Answer: ans})
		ui.Resume("thinking…")
	}
	if len(cmds) == 0 {
		ui.Close()
		ui.Errorf("no command proposed")
		return exitErr
	}
	if *all {
		ui.Close()
		for _, c := range cmds {
			fmt.Printf("%s\t[%s] %s\n", c.Cmd, c.Risk, c.Why)
		}
		return exitOK
	}

	pick := 0
	if len(cmds) > 1 && ui.Interactive() {
		rows := make([]tty.Row, len(cmds))
		for i, c := range cmds {
			rows[i] = tty.Row{Text: c.Cmd, Note: c.Why, Risk: c.Risk}
		}
		var err error
		if pick, err = ui.Pick(rows); err != nil {
			return exitCancel
		}
	}
	c := cmds[pick]
	if c.Risk == "high" && !*yes {
		ok, err := ui.Confirm(c.Cmd, c.RiskWhy)
		if errors.Is(err, tty.ErrNoTTY) {
			ui.Close()
			ui.Errorf("refusing high-risk command without confirmation (%s); pass --yes to allow", c.RiskWhy)
			return exitErr
		}
		if err != nil || !ok {
			return exitCancel
		}
	}
	ui.Close()
	fmt.Println(c.Cmd)
	return exitOK
}

// askFailed maps an ask error to an exit code.
func askFailed(ctx context.Context, ui *tty.UI, err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	ui.Close()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		ui.Errorf("timed out")
		return exitErr, true
	case ctx.Err() != nil:
		return exitCancel, true
	default:
		ui.Errorf("%v", err)
		return exitErr, true
	}
}

// record stores one executed command; used by the bash and fish hooks.
func record(args []string) int {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	exit := fs.Int("exit", 0, "exit status")
	cwd := fs.String("cwd", "", "working directory")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	cmd := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if cmd == "" {
		return exitOK
	}
	conn, err := client.Connect(true)
	if err != nil {
		return exitErr
	}
	defer conn.Close()
	err = ipc.NewEncoder(conn).Send(ipc.Msg{
		Type: ipc.TypeRecord, Cmd: cmd, Exit: *exit, Cwd: *cwd,
		Session: os.Getenv("AISHA_SESSION"), TS: time.Now().Unix(),
	})
	if err != nil {
		return exitErr
	}
	return exitOK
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
