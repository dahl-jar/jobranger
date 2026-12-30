package main

import (
	"context"
	"os"
	"os/signal"
	"os/user"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/commands"
)

var version = "0.1.0"

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGPIPE)
	status := commands.Run(context.Background(), os.Args[1:], commands.Environment{
		Lookup: lookup, Stdout: os.Stdout, Stderr: os.Stderr, Now: time.Now, Version: version,
	})
	signal.Stop(signals)
	os.Exit(status)
}

func lookup(name string) (string, bool) {
	value, ok := os.LookupEnv(name)
	if name != "HOME" || value != "" {
		return value, ok
	}
	account, err := user.Current()
	if err != nil {
		return "", false
	}
	return account.HomeDir, true
}
