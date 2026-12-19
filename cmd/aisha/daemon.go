package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/livetheoogway/aisha/internal/client"
	"github.com/livetheoogway/aisha/internal/config"
	"github.com/livetheoogway/aisha/internal/daemon"
	"github.com/livetheoogway/aisha/internal/ipc"
)

func daemonCmd(args []string) int {
	sub := "run"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "run":
		return daemonRun()
	case "stop":
		if _, err := client.Request(ipc.Msg{Type: ipc.TypeShutdown}); err != nil {
			fmt.Println("not running")
			return exitOK
		}
		fmt.Println("stopped")
		return exitOK
	case "status":
		r, err := client.Request(ipc.Msg{Type: ipc.TypePing})
		if err != nil {
			fmt.Println("not running")
			return exitErr
		}
		fmt.Printf("running (%s) on %s\n", r.Version, config.Socket())
		return exitOK
	default:
		fmt.Fprintln(os.Stderr, "usage: aisha daemon [run|stop|status]")
		return exitUsage
	}
}

func daemonRun() int {
	logger := log.New(os.Stderr, "aisha: ", log.LstdFlags)
	cfg, err := config.Load()
	if err != nil {
		logger.Print(err)
		return exitErr
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if daemon.Debug() {
		logger.Print("debug logging on (redacted)")
	}
	s := daemon.New(cfg, logger)
	defer s.Close()
	if err := s.Serve(ctx, config.Socket()); err != nil {
		logger.Print(err)
		return exitErr
	}
	return exitOK
}
