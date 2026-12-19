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

	"github.com/tushar-naik/aisha/internal/client"
	"github.com/tushar-naik/aisha/internal/config"
	"github.com/tushar-naik/aisha/internal/ipc"
	"github.com/tushar-naik/aisha/internal/tty"
	"github.com/tushar-naik/aisha/internal/version"
	"github.com/tushar-naik/aisha/shell"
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
		usage()
		return exitUsage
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
  <text>, ask <text>         print a shell command for <text>
  ask --all <text>           print every proposal with risk and reason
  init <shell>               print shell integration (zsh)
  daemon [run|stop|status]   manage the background daemon
  version                    print version

env overrides: AISHA_API_KEY, AISHA_BASE_URL, AISHA_MODEL, AISHA_NO_ANIM, NO_COLOR
`)
}

func initShell(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: aisha init zsh")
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
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		fmt.Fprintln(os.Stderr, "usage: aisha ask <text>")
		return exitUsage
	}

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

	cwd, _ := os.Getwd()
	cmds, err := client.Ask(ctx, ipc.Msg{
		Query: query, Shell: *sh, OS: runtime.GOOS, Cwd: cwd, Buffer: *buf,
		Term: os.Getenv("TERM"), Path: os.Getenv("PATH"), Session: os.Getenv("AISHA_SESSION"),
	}, ui.Status)
	ui.Close()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		ui.Errorf("timed out")
		return exitErr
	case ctx.Err() != nil:
		return exitCancel
	case err != nil:
		ui.Errorf("%v", err)
		return exitErr
	case len(cmds) == 0:
		ui.Errorf("no command proposed")
		return exitErr
	}
	if *all {
		for _, c := range cmds {
			fmt.Printf("%s\t[%s] %s\n", c.Cmd, c.Risk, c.Why)
		}
		return exitOK
	}
	fmt.Println(cmds[0].Cmd)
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
